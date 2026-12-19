// Package secretstore implements SecretStore providers for encrypting credentials at rest.
package secretstore

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	icrypto "github.com/homeops-dev/homeops/internal/crypto"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

const pbkdf2Iterations = 100_000

var (
	// ErrLocked is returned when accessing secrets before Unlock is called.
	ErrLocked = errors.New("secret store is locked")
	// ErrNotFound is returned when a secret key does not exist.
	ErrNotFound = errors.New("secret key not found")
)

type vaultEnvelope struct {
	Version    int    `json:"version"`
	SaltB64    string `json:"salt"`
	NonceB64   string `json:"nonce"`
	CipherB64  string `json:"ciphertext"`
}

// EncryptedFileStore stores secrets in a portable AES-256-GCM encrypted JSON file.
type EncryptedFileStore struct {
	mu         sync.RWMutex
	filePath   string
	passphrase string
	unlocked   bool
	secrets    map[string]string
}

// NewEncryptedFileStore returns an encrypted-file SecretStore bound to path.
func NewEncryptedFileStore(filePath string) *EncryptedFileStore {
	return &EncryptedFileStore{
		filePath: filePath,
		secrets:  make(map[string]string),
	}
}

// Meta returns the provider metadata and JSON Schema for EncryptedFileStore.
func (s *EncryptedFileStore) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "encrypted_file",
		Category:     spi.CategorySecretStore,
		DisplayName:  "Encrypted Vault File (AES-256-GCM)",
		Version:      "0.1.0",
		Description:  "Portable AES-256-GCM secret vault stored in the node state directory.",
		Capabilities: []string{"portable", "zero_external_deps"},
		ConfigSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","title":"Vault Path"}}}`),
	}
}

// Configure updates the vault file path if provided.
func (s *EncryptedFileStore) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := cfg["path"].(string); ok && p != "" {
		s.filePath = p
	}
	return nil
}

// HealthCheck reports whether the vault is unlocked and accessible.
func (s *EncryptedFileStore) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.unlocked {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "vault is locked",
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   "vault unlocked",
		CheckedAt: time.Now(),
	}, nil
}

// Unlock loads and decrypts an existing vault, or initializes a new one.
func (s *EncryptedFileStore) Unlock(_ context.Context, passphrase string) error {
	if passphrase == "" {
		return fmt.Errorf("passphrase cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if errors.Is(err, os.ErrNotExist) {
		s.passphrase = passphrase
		s.secrets = make(map[string]string)
		s.unlocked = true
		return s.persistLocked()
	}
	if err != nil {
		return fmt.Errorf("read vault file: %w", err)
	}

	var env vaultEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("parse vault envelope: %w", err)
	}
	salt, err := base64.StdEncoding.DecodeString(env.SaltB64)
	if err != nil {
		return fmt.Errorf("decode salt: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
	if err != nil {
		return fmt.Errorf("decode nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.CipherB64)
	if err != nil {
		return fmt.Errorf("decode ciphertext: %w", err)
	}

	key := icrypto.PBKDF2SHA256([]byte(passphrase), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("init gcm: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return fmt.Errorf("decrypt vault (invalid passphrase or corrupted vault): %w", err)
	}

	data := make(map[string]string)
	if len(plain) > 0 {
		if err := json.Unmarshal(plain, &data); err != nil {
			return fmt.Errorf("decode vault secrets: %w", err)
		}
	}

	s.passphrase = passphrase
	s.secrets = data
	s.unlocked = true
	return nil
}

// Get returns the decrypted secret value for key.
func (s *EncryptedFileStore) Get(_ context.Context, key string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.unlocked {
		return "", ErrLocked
	}
	val, ok := s.secrets[key]
	if !ok {
		return "", ErrNotFound
	}
	return val, nil
}

// Set encrypts and persists a secret value for key.
func (s *EncryptedFileStore) Set(_ context.Context, key, plaintext string) error {
	if key == "" {
		return fmt.Errorf("secret key cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.unlocked {
		return ErrLocked
	}
	s.secrets[key] = plaintext
	return s.persistLocked()
}

// Delete removes key from the vault.
func (s *EncryptedFileStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.unlocked {
		return ErrLocked
	}
	delete(s.secrets, key)
	return s.persistLocked()
}

// ListKeys returns all stored secret key names in sorted order.
func (s *EncryptedFileStore) ListKeys(_ context.Context) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.unlocked {
		return nil, ErrLocked
	}
	keys := make([]string, 0, len(s.secrets))
	for k := range s.secrets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

func (s *EncryptedFileStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o700); err != nil {
		return fmt.Errorf("create vault dir: %w", err)
	}

	plain, err := json.Marshal(s.secrets)
	if err != nil {
		return fmt.Errorf("marshal secrets: %w", err)
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}
	key := icrypto.PBKDF2SHA256([]byte(s.passphrase), salt, pbkdf2Iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("init gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}

	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	env := vaultEnvelope{
		Version:   1,
		SaltB64:   base64.StdEncoding.EncodeToString(salt),
		NonceB64:  base64.StdEncoding.EncodeToString(nonce),
		CipherB64: base64.StdEncoding.EncodeToString(ciphertext),
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}

	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o600); err != nil {
		return fmt.Errorf("write temp vault: %w", err)
	}
	if err := os.Rename(tmp, s.filePath); err != nil {
		return fmt.Errorf("rename vault: %w", err)
	}
	return nil
}
