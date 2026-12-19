// Package auth implements local-token AuthProvider using salted PBKDF2 password
// verification and HS256 JWT tokens with zero external dependencies.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	icrypto "github.com/homeops-dev/homeops/internal/crypto"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

const (
	jwtSecretKey          = "auth.jwt_signing_key"
	passwordIterations    = 100_000
	defaultSessionTTLHour = 24 * 7
)

var (
	// ErrInvalidCredentials is returned when login credentials fail verification.
	ErrInvalidCredentials = spi.ErrInvalidCredentials
	// ErrInvalidToken is returned when a bearer or pairing token is invalid or expired.
	ErrInvalidToken = errors.New("invalid or expired token")
)

type pairingEntry struct {
	Scope     string
	ExpiresAt time.Time
}

type jwtClaims struct {
	Sub   string   `json:"sub"`
	Role  string   `json:"role"`
	Scope []string `json:"scopes"`
	Exp   int64    `json:"exp"`
	Iat   int64    `json:"iat"`
}

// LocalTokenProvider implements spi.AuthProvider using local admin credentials and HS256 JWTs.
type LocalTokenProvider struct {
	mu         sync.Mutex
	store      store.Store
	secrets    spi.SecretStore
	pairing    map[string]pairingEntry
	sessionTTL time.Duration
}

// NewLocalTokenProvider creates a local-token AuthProvider backed by store and secrets.
func NewLocalTokenProvider(st store.Store, sec spi.SecretStore) *LocalTokenProvider {
	return &LocalTokenProvider{
		store:      st,
		secrets:    sec,
		pairing:    make(map[string]pairingEntry),
		sessionTTL: defaultSessionTTLHour * time.Hour,
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *LocalTokenProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "local_token",
		Category:     spi.CategoryAuth,
		DisplayName:  "Local Admin & Device Tokens",
		Version:      "0.1.0",
		Description:  "Built-in password login and device-scoped HS256 JWT authentication.",
		Capabilities: []string{"jwt", "device_pairing"},
		ConfigSchema: json.RawMessage(`{"type":"object","properties":{"sessionTtlHours":{"type":"integer","title":"Session TTL (Hours)","default":168}}}`),
	}
}

// Configure updates runtime auth settings such as sessionTtlHours.
func (p *LocalTokenProvider) Configure(_ context.Context, settings map[string]any, _ spi.SecretReader) error {
	if settings == nil {
		return nil
	}
	var hours int
	switch v := settings["sessionTtlHours"].(type) {
	case int:
		hours = v
	case int64:
		hours = int(v)
	case float64:
		hours = int(v)
	case string:
		_, _ = fmt.Sscan(strings.TrimSpace(v), &hours)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if hours >= 1 {
		if hours > 8760 {
			hours = 8760
		}
		p.sessionTTL = time.Duration(hours) * time.Hour
	} else {
		p.sessionTTL = defaultSessionTTLHour * time.Hour
	}
	return nil
}

func (p *LocalTokenProvider) currentSessionTTL() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sessionTTL <= 0 {
		return defaultSessionTTLHour * time.Hour
	}
	return p.sessionTTL
}

// HealthCheck reports provider readiness.
func (p *LocalTokenProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	st, err := p.store.GetAuthState(ctx)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	if st.AdminHashB64 == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "admin password not initialized", CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "local auth ready", CheckedAt: time.Now()}, nil
}

// SetAdminPassword hashes and persists the admin password and ensures a JWT signing key exists.
func (p *LocalTokenProvider) SetAdminPassword(ctx context.Context, password string) error {
	if password == "" {
		return fmt.Errorf("password cannot be empty")
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}
	hash := icrypto.PBKDF2SHA256([]byte(password), salt, passwordIterations, 32)

	authState, err := p.store.GetAuthState(ctx)
	if err != nil {
		return err
	}
	authState.AdminSaltB64 = base64.StdEncoding.EncodeToString(salt)
	authState.AdminHashB64 = base64.StdEncoding.EncodeToString(hash)
	if err := p.store.SaveAuthState(ctx, authState); err != nil {
		return err
	}

	_, err = p.ensureSigningKey(ctx)
	return err
}

// Authenticate verifies password credentials and issues an HS256 JWT.
func (p *LocalTokenProvider) Authenticate(ctx context.Context, credentials map[string]string) (string, error) {
	password := credentials["password"]
	if password == "" {
		return "", ErrInvalidCredentials
	}
	authState, err := p.store.GetAuthState(ctx)
	if err != nil {
		return "", err
	}
	if authState.AdminHashB64 == "" || authState.AdminSaltB64 == "" {
		return "", ErrInvalidCredentials
	}
	salt, err := base64.StdEncoding.DecodeString(authState.AdminSaltB64)
	if err != nil {
		return "", ErrInvalidCredentials
	}
	expectedHash, err := base64.StdEncoding.DecodeString(authState.AdminHashB64)
	if err != nil {
		return "", ErrInvalidCredentials
	}
	actualHash := icrypto.PBKDF2SHA256([]byte(password), salt, passwordIterations, len(expectedHash))
	if subtle.ConstantTimeCompare(actualHash, expectedHash) != 1 {
		return "", ErrInvalidCredentials
	}

	if _, err := p.secrets.ListKeys(ctx); err != nil {
		if unlockErr := p.secrets.Unlock(ctx, password); unlockErr != nil {
			return "", fmt.Errorf("unlock vault: %w", unlockErr)
		}
	}

	return p.issueJWT(ctx, "admin", "admin", []string{"*"}, p.currentSessionTTL())
}

// RefreshToken issues a fresh JWT with extended expiry for an already verified principal.
func (p *LocalTokenProvider) RefreshToken(ctx context.Context, principal spi.Principal) (string, error) {
	sub := strings.TrimSpace(principal.Subject)
	if sub == "" {
		sub = "admin"
	}
	role := strings.TrimSpace(principal.Role)
	if role == "" {
		role = "admin"
	}
	scopes := principal.Scopes
	if len(scopes) == 0 {
		scopes = []string{"*"}
	}
	ttl := p.currentSessionTTL()
	if strings.HasPrefix(sub, "dev_") {
		ttl = 365 * 24 * time.Hour
	}
	return p.issueJWT(ctx, sub, role, scopes, ttl)
}

// CreatePairingToken generates a short-lived one-time pairing token.
func (p *LocalTokenProvider) CreatePairingToken(_ context.Context, scope string, ttl time.Duration) (string, error) {
	if scope == "" {
		scope = "operator"
	}
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	buf := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)

	p.mu.Lock()
	p.pairing[tok] = pairingEntry{Scope: scope, ExpiresAt: time.Now().Add(ttl)}
	p.mu.Unlock()
	return tok, nil
}

// ExchangePairingToken consumes a valid pairing token and issues a long-lived device token.
func (p *LocalTokenProvider) ExchangePairingToken(ctx context.Context, token, deviceName string) (string, error) {
	jwtTok, _, err := p.ExchangePairingTokenWithMeta(ctx, token, deviceName, "")
	return jwtTok, err
}

// ExchangePairingTokenWithMeta consumes a valid pairing token, records device metadata, and issues a device JWT.
func (p *LocalTokenProvider) ExchangePairingTokenWithMeta(
	ctx context.Context,
	token, deviceName, platform string,
) (string, spi.PairedDevice, error) {
	p.mu.Lock()
	entry, ok := p.pairing[token]
	if ok {
		delete(p.pairing, token)
	}
	p.mu.Unlock()

	if !ok || time.Now().After(entry.ExpiresAt) {
		return "", spi.PairedDevice{}, ErrInvalidToken
	}
	if strings.TrimSpace(deviceName) == "" {
		deviceName = "paired-device"
	}

	idBytes := make([]byte, 8)
	_, _ = io.ReadFull(rand.Reader, idBytes)
	deviceID := "dev_" + base64.RawURLEncoding.EncodeToString(idBytes)

	now := time.Now().UTC()
	rec := store.DeviceRecord{
		ID:         deviceID,
		Name:       strings.TrimSpace(deviceName),
		Scope:      entry.Scope,
		Platform:   strings.TrimSpace(platform),
		CreatedAt:  now,
		LastSeenAt: now,
	}

	authState, err := p.store.GetAuthState(ctx)
	if err != nil {
		return "", spi.PairedDevice{}, err
	}
	authState.Devices = append(authState.Devices, rec)
	if err := p.store.SaveAuthState(ctx, authState); err != nil {
		return "", spi.PairedDevice{}, err
	}

	jwtTok, err := p.issueJWT(ctx, deviceID, entry.Scope, []string{entry.Scope}, 365*24*time.Hour)
	if err != nil {
		return "", spi.PairedDevice{}, err
	}
	return jwtTok, deviceToSPI(rec), nil
}

// ListDevices returns all registered paired devices.
func (p *LocalTokenProvider) ListDevices(ctx context.Context) ([]spi.PairedDevice, error) {
	authState, err := p.store.GetAuthState(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]spi.PairedDevice, len(authState.Devices))
	for i, dev := range authState.Devices {
		out[i] = deviceToSPI(dev)
	}
	return out, nil
}

func deviceToSPI(dev store.DeviceRecord) spi.PairedDevice {
	return spi.PairedDevice{
		ID:         dev.ID,
		Name:       dev.Name,
		Scope:      dev.Scope,
		Platform:   dev.Platform,
		CreatedAt:  dev.CreatedAt,
		LastSeenAt: dev.LastSeenAt,
	}
}

// RevokeDevice removes a paired device record so its JWT is immediately rejected.
func (p *LocalTokenProvider) RevokeDevice(ctx context.Context, deviceID string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return fmt.Errorf("%w: %w", spi.ErrDeviceNotFound, store.ErrNotFound)
	}
	authState, err := p.store.GetAuthState(ctx)
	if err != nil {
		return err
	}
	filtered := make([]store.DeviceRecord, 0, len(authState.Devices))
	found := false
	for _, dev := range authState.Devices {
		if dev.ID == deviceID {
			found = true
			continue
		}
		filtered = append(filtered, dev)
	}
	if !found {
		return fmt.Errorf("%w: %w", spi.ErrDeviceNotFound, store.ErrNotFound)
	}
	authState.Devices = filtered
	return p.store.SaveAuthState(ctx, authState)
}

// VerifyRequest validates an HS256 JWT and returns the authenticated Principal.
func (p *LocalTokenProvider) VerifyRequest(ctx context.Context, token string) (spi.Principal, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return spi.Principal{}, ErrInvalidToken
	}

	signingKey, err := p.secrets.Get(ctx, jwtSecretKey)
	if err != nil || signingKey == "" {
		return spi.Principal{}, ErrInvalidToken
	}

	unsigned := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return spi.Principal{}, ErrInvalidToken
	}
	expected := signHS256([]byte(unsigned), []byte(signingKey))
	if !hmac.Equal(sig, expected) {
		return spi.Principal{}, ErrInvalidToken
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return spi.Principal{}, ErrInvalidToken
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return spi.Principal{}, ErrInvalidToken
	}
	if claims.Exp <= time.Now().Unix() {
		return spi.Principal{}, ErrInvalidToken
	}

	if strings.HasPrefix(claims.Sub, "dev_") {
		authState, err := p.store.GetAuthState(ctx)
		if err != nil {
			return spi.Principal{}, ErrInvalidToken
		}
		active := false
		for _, dev := range authState.Devices {
			if dev.ID == claims.Sub {
				active = true
				break
			}
		}
		if !active {
			return spi.Principal{}, ErrInvalidToken
		}
	}

	return spi.Principal{
		Subject: claims.Sub,
		Role:    claims.Role,
		Scopes:  claims.Scope,
	}, nil
}

func (p *LocalTokenProvider) issueJWT(ctx context.Context, sub, role string, scopes []string, ttl time.Duration) (string, error) {
	signingKey, err := p.ensureSigningKey(ctx)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	headerJSON, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claimsJSON, _ := json.Marshal(jwtClaims{
		Sub:   sub,
		Role:  role,
		Scope: scopes,
		Iat:   now.Unix(),
		Exp:   now.Add(ttl).Unix(),
	})

	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)
	sig := signHS256([]byte(unsigned), []byte(signingKey))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (p *LocalTokenProvider) ensureSigningKey(ctx context.Context) (string, error) {
	if existing, err := p.secrets.Get(ctx, jwtSecretKey); err == nil && existing != "" {
		return existing, nil
	}
	raw := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return "", err
	}
	encoded := base64.RawStdEncoding.EncodeToString(raw)
	if err := p.secrets.Set(ctx, jwtSecretKey, encoded); err != nil {
		return "", err
	}
	return encoded, nil
}

func signHS256(data, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}
