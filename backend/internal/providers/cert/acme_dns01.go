package cert

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

const defaultACMEDirectory = "https://acme-v02.api.letsencrypt.org/directory"

// ACMEDNS01Provider implements spi.CertProvider using pure-Go ACME v2 with DNS-01 challenges.
type ACMEDNS01Provider struct {
	mu           sync.Mutex
	certsDir     string
	directoryURL string
	email        string
	client       *http.Client
	acctKey      *ecdsa.PrivateKey
	acctURL      string
}

// NewACMEDNS01Provider creates an ACME DNS-01 CertProvider.
func NewACMEDNS01Provider(certsDir string) *ACMEDNS01Provider {
	return &ACMEDNS01Provider{
		certsDir:     certsDir,
		directoryURL: defaultACMEDirectory,
		client:       &http.Client{Timeout: 30 * time.Second},
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *ACMEDNS01Provider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "acme_dns01",
		Category:     spi.CategoryCert,
		DisplayName:  "ACME DNS-01 (Let's Encrypt)",
		Version:      "0.1.0",
		Description:  "Issues publicly trusted TLS certs via ACME DNS-01 without opening HTTP/HTTPS ports.",
		Capabilities: []string{"public_tls", "wildcard_tls", "dns01"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"required": ["email"],
			"properties": {
				"email": { "type": "string", "title": "ACME Account Email" },
				"directoryUrl": { "type": "string", "title": "ACME Directory URL", "default": "https://acme-v02.api.letsencrypt.org/directory" }
			}
		}`),
	}
}

// Configure updates ACME email and directory URL.
func (p *ACMEDNS01Provider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if em, ok := cfg["email"].(string); ok {
		p.email = strings.TrimSpace(em)
	}
	if dir, ok := cfg["directoryUrl"].(string); ok && strings.TrimSpace(dir) != "" {
		p.directoryURL = strings.TrimSpace(dir)
	}
	if cdir, ok := cfg["certsDir"].(string); ok && strings.TrimSpace(cdir) != "" {
		p.certsDir = strings.TrimSpace(cdir)
	}
	return nil
}

// HealthCheck fetches the ACME directory to confirm reachability.
func (p *ACMEDNS01Provider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	if _, err := p.fetchDirectory(ctx); err != nil {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "ACME directory reachable", CheckedAt: time.Now()}, nil
}

type acmeDirectory struct {
	NewNonce   string `json:"newNonce"`
	NewAccount string `json:"newAccount"`
	NewOrder   string `json:"newOrder"`
}

// EnsureCert completes an ACME DNS-01 order for domains using solver and writes PEM files.
func (p *ACMEDNS01Provider) EnsureCert(ctx context.Context, domains []string, solver spi.DNSChallengeSolver) error {
	if len(domains) == 0 || domains[0] == "" {
		return fmt.Errorf("at least one domain is required")
	}
	if solver == nil {
		return fmt.Errorf("DNSChallengeSolver is required for ACME DNS-01")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	primary := strings.TrimPrefix(domains[0], "*.")
	certPath := filepath.Join(p.certsDir, primary+".crt")
	keyPath := filepath.Join(p.certsDir, primary+".key")
	if st, err := readCertStatus(certPath, domains[0]); err == nil && st.Valid && time.Until(st.ExpiresAt) > 30*24*time.Hour {
		return nil
	}

	if err := os.MkdirAll(p.certsDir, 0o755); err != nil {
		return err
	}
	if err := p.ensureAccountKeyLocked(); err != nil {
		return err
	}

	dir, err := p.fetchDirectory(ctx)
	if err != nil {
		return err
	}
	nonce, err := p.fetchNonce(ctx, dir.NewNonce)
	if err != nil {
		return err
	}

	if p.acctURL == "" {
		acctBody := map[string]any{"termsOfServiceAgreed": true}
		if p.email != "" {
			acctBody["contact"] = []string{"mailto:" + p.email}
		}
		respHeaders, _, nextNonce, err := p.postJWS(ctx, dir.NewAccount, nonce, acctBody, false)
		if err != nil {
			return fmt.Errorf("acme newAccount: %w", err)
		}
		nonce = nextNonce
		p.acctURL = respHeaders.Get("Location")
	}

	identifiers := make([]map[string]string, 0, len(domains))
	for _, d := range domains {
		identifiers = append(identifiers, map[string]string{"type": "dns", "value": d})
	}
	orderHdr, orderRaw, nonce, err := p.postJWS(ctx, dir.NewOrder, nonce, map[string]any{"identifiers": identifiers}, true)
	if err != nil {
		return fmt.Errorf("acme newOrder: %w", err)
	}
	var order struct {
		Authorizations []string `json:"authorizations"`
		Finalize       string   `json:"finalize"`
		Certificate    string   `json:"certificate"`
	}
	if err := json.Unmarshal(orderRaw, &order); err != nil {
		return err
	}
	orderURL := orderHdr.Get("Location")

	thumb, err := jwkThumbprint(&p.acctKey.PublicKey)
	if err != nil {
		return err
	}

	for _, authzURL := range order.Authorizations {
		_, authzRaw, nextNonce, err := p.postJWS(ctx, authzURL, nonce, nil, true)
		if err != nil {
			return err
		}
		nonce = nextNonce
		var authz struct {
			Identifier struct {
				Value string `json:"value"`
			} `json:"identifier"`
			Challenges []struct {
				Type  string `json:"type"`
				URL   string `json:"url"`
				Token string `json:"token"`
			} `json:"challenges"`
		}
		if err := json.Unmarshal(authzRaw, &authz); err != nil {
			return err
		}

		var dnsURL, dnsToken string
		for _, ch := range authz.Challenges {
			if ch.Type == "dns-01" {
				dnsURL, dnsToken = ch.URL, ch.Token
				break
			}
		}
		if dnsURL == "" {
			return fmt.Errorf("no dns-01 challenge offered for %s", authz.Identifier.Value)
		}

		txtDigest := sha256.Sum256([]byte(dnsToken + "." + thumb))
		txtValue := base64.RawURLEncoding.EncodeToString(txtDigest[:])
		if err := solver.PresentTXT(ctx, authz.Identifier.Value, txtValue); err != nil {
			return fmt.Errorf("present dns-01 TXT: %w", err)
		}
		defer func(dom, val string) {
			_ = solver.CleanTXT(ctx, dom, val)
		}(authz.Identifier.Value, txtValue)

		_, _, nonce, err = p.postJWS(ctx, dnsURL, nonce, map[string]any{}, true)
		if err != nil {
			return fmt.Errorf("trigger dns-01 challenge: %w", err)
		}
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: domains[0]},
		DNSNames: domains,
	}, leafKey)
	if err != nil {
		return err
	}

	_, finRaw, nonce, err := p.postJWS(ctx, order.Finalize, nonce, map[string]string{
		"csr": base64.RawURLEncoding.EncodeToString(csrDER),
	}, true)
	if err != nil {
		return fmt.Errorf("acme finalize: %w", err)
	}
	var finOrder struct {
		Certificate string `json:"certificate"`
	}
	_ = json.Unmarshal(finRaw, &finOrder)
	certURL := finOrder.Certificate
	if certURL == "" && orderURL != "" {
		_, pollRaw, nextNonce, err := p.postJWS(ctx, orderURL, nonce, nil, true)
		if err == nil {
			nonce = nextNonce
			_ = json.Unmarshal(pollRaw, &finOrder)
			certURL = finOrder.Certificate
		}
	}
	if certURL == "" {
		return fmt.Errorf("acme order finalized without certificate URL")
	}

	_, certPEM, _, err := p.postJWS(ctx, certURL, nonce, nil, true)
	if err != nil {
		return fmt.Errorf("download certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, keyPEM, 0o600)
}

// CertStatus inspects the stored certificate for domain.
func (p *ACMEDNS01Provider) CertStatus(_ context.Context, domain string) (spi.CertStatus, error) {
	p.mu.Lock()
	dir := p.certsDir
	p.mu.Unlock()
	clean := strings.TrimPrefix(domain, "*.")
	return readCertStatus(filepath.Join(dir, clean+".crt"), domain)
}

// ExportTrustRoot is unsupported for public ACME CAs (trusted by OS stores).
func (p *ACMEDNS01Provider) ExportTrustRoot(context.Context) ([]byte, error) {
	return nil, fmt.Errorf("public ACME certificates use standard OS trust roots")
}

func (p *ACMEDNS01Provider) ensureAccountKeyLocked() error {
	if p.acctKey != nil {
		return nil
	}
	keyPath := filepath.Join(p.certsDir, "acme-account.key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		if blk, _ := pem.Decode(raw); blk != nil {
			if k, err := x509.ParseECPrivateKey(blk.Bytes); err == nil {
				p.acctKey = k
				return nil
			}
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return err
	}
	p.acctKey = k
	return nil
}

func (p *ACMEDNS01Provider) fetchDirectory(ctx context.Context) (acmeDirectory, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.directoryURL, nil)
	if err != nil {
		return acmeDirectory{}, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return acmeDirectory{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return acmeDirectory{}, fmt.Errorf("acme directory HTTP %d", resp.StatusCode)
	}
	var dir acmeDirectory
	if err := json.NewDecoder(resp.Body).Decode(&dir); err != nil {
		return acmeDirectory{}, err
	}
	return dir, nil
}

func (p *ACMEDNS01Provider) fetchNonce(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	return resp.Header.Get("Replay-Nonce"), nil
}

func (p *ACMEDNS01Provider) postJWS(ctx context.Context, targetURL, nonce string, payload any, useKID bool) (http.Header, []byte, string, error) {
	header := map[string]any{
		"alg":   "ES256",
		"nonce": nonce,
		"url":   targetURL,
	}
	if useKID && p.acctURL != "" {
		header["kid"] = p.acctURL
	} else {
		header["jwk"] = ecJWK(&p.acctKey.PublicKey)
	}

	protBytes, _ := json.Marshal(header)
	protB64 := base64.RawURLEncoding.EncodeToString(protBytes)

	var payB64 string
	if payload != nil {
		payBytes, _ := json.Marshal(payload)
		payB64 = base64.RawURLEncoding.EncodeToString(payBytes)
	}

	digest := sha256.Sum256([]byte(protB64 + "." + payB64))
	r, s, err := ecdsa.Sign(rand.Reader, p.acctKey, digest[:])
	if err != nil {
		return nil, nil, nonce, err
	}
	sig := encodeES256Sig(r, s)

	jwsBody, _ := json.Marshal(map[string]string{
		"protected": protB64,
		"payload":   payB64,
		"signature": base64.RawURLEncoding.EncodeToString(sig),
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(jwsBody))
	if err != nil {
		return nil, nil, nonce, err
	}
	req.Header.Set("Content-Type", "application/jose+json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, nil, nonce, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	nextNonce := resp.Header.Get("Replay-Nonce")
	if resp.StatusCode >= 400 {
		return resp.Header, raw, nextNonce, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return resp.Header, raw, nextNonce, nil
}

func ecJWK(pub *ecdsa.PublicKey) map[string]string {
	x := pad32(pub.X)
	y := pad32(pub.Y)
	return map[string]string{
		"crv": "P-256",
		"kty": "EC",
		"x":   base64.RawURLEncoding.EncodeToString(x),
		"y":   base64.RawURLEncoding.EncodeToString(y),
	}
}

func jwkThumbprint(pub *ecdsa.PublicKey) (string, error) {
	jwk := ecJWK(pub)
	// Canonical lexicographical order: crv, kty, x, y
	canon := fmt.Sprintf(`{"crv":%q,"kty":%q,"x":%q,"y":%q}`, jwk["crv"], jwk["kty"], jwk["x"], jwk["y"])
	sum := sha256.Sum256([]byte(canon))
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

func encodeES256Sig(r, s *big.Int) []byte {
	out := make([]byte, 64)
	copy(out[:32], pad32(r))
	copy(out[32:], pad32(s))
	return out
}

func pad32(n *big.Int) []byte {
	b := n.Bytes()
	if len(b) >= 32 {
		return b[len(b)-32:]
	}
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}
