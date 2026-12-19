// Package cert implements TLS CertProvider backends (Local CA and ACME DNS-01).
package cert

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// LocalCAProvider implements spi.CertProvider by managing a local ECDSA P-256 Root CA
// for offline / LAN-only HTTPS certificates.
type LocalCAProvider struct {
	mu       sync.Mutex
	certsDir string
}

// NewLocalCAProvider creates a LocalCA CertProvider storing certs under certsDir.
func NewLocalCAProvider(certsDir string) *LocalCAProvider {
	return &LocalCAProvider{certsDir: certsDir}
}

// Meta returns provider metadata and JSON Schema.
func (p *LocalCAProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "local_ca",
		Category:     spi.CategoryCert,
		DisplayName:  "Local Internal CA",
		Version:      "0.1.0",
		Description:  "Issues ECDSA TLS certificates signed by a local Root CA for LAN/offline domains.",
		Capabilities: []string{"lan_tls", "trust_root_export"},
		ConfigSchema: json.RawMessage(`{"type":"object","properties":{"certsDir":{"type":"string","title":"Certificates Directory"}}}`),
	}
}

// Configure updates LocalCA directory settings.
func (p *LocalCAProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if dir, ok := cfg["certsDir"].(string); ok && dir != "" {
		p.certsDir = dir
	}
	return nil
}

// HealthCheck ensures the Root CA is initialized or can be initialized.
func (p *LocalCAProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, _, err := p.ensureRootCALocked(); err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "local Root CA ready", CheckedAt: time.Now()}, nil
}

// EnsureCert issues a leaf TLS certificate covering domains if missing or expiring soon.
func (p *LocalCAProvider) EnsureCert(_ context.Context, domains []string, _ spi.DNSChallengeSolver) error {
	if len(domains) == 0 || domains[0] == "" {
		return fmt.Errorf("at least one domain is required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	primary := domains[0]
	certPath := filepath.Join(p.certsDir, primary+".crt")
	keyPath := filepath.Join(p.certsDir, primary+".key")

	if status, err := readCertStatus(certPath, primary); err == nil && status.Valid && time.Until(status.ExpiresAt) > 30*24*time.Hour {
		return nil
	}

	caCert, caKey, err := p.ensureRootCALocked()
	if err != nil {
		return err
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate leaf key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: primary, Organization: []string{"homeops local"}},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(397 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, d := range domains {
		if ip := net.ParseIP(d); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, d)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("sign leaf cert: %w", err)
	}
	return writeCertKeyPair(certPath, keyPath, der, leafKey)
}

// CertStatus inspects the issued certificate for domain.
func (p *LocalCAProvider) CertStatus(_ context.Context, domain string) (spi.CertStatus, error) {
	p.mu.Lock()
	dir := p.certsDir
	p.mu.Unlock()
	return readCertStatus(filepath.Join(dir, domain+".crt"), domain)
}

// ExportTrustRoot returns the PEM-encoded Root CA certificate for client device installation.
func (p *LocalCAProvider) ExportTrustRoot(_ context.Context) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, _, err := p.ensureRootCALocked(); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(p.certsDir, "rootCA.crt"))
}

func (p *LocalCAProvider) ensureRootCALocked() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	if err := os.MkdirAll(p.certsDir, 0o755); err != nil {
		return nil, nil, err
	}
	caCertPath := filepath.Join(p.certsDir, "rootCA.crt")
	caKeyPath := filepath.Join(p.certsDir, "rootCA.key")

	certPEM, err1 := os.ReadFile(caCertPath)
	keyPEM, err2 := os.ReadFile(caKeyPath)
	if err1 == nil && err2 == nil {
		cBlock, _ := pem.Decode(certPEM)
		kBlock, _ := pem.Decode(keyPEM)
		if cBlock != nil && kBlock != nil {
			cert, errC := x509.ParseCertificate(cBlock.Bytes)
			key, errK := x509.ParseECPrivateKey(kBlock.Bytes)
			if errC == nil && errK == nil {
				return cert, key, nil
			}
		}
	}

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()
	caTmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "homeops Local Root CA", Organization: []string{"homeops"}},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	der, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}
	if err := writeCertKeyPair(caCertPath, caKeyPath, der, caKey); err != nil {
		return nil, nil, err
	}
	parsed, err := x509.ParseCertificate(der)
	return parsed, caKey, err
}

func writeCertKeyPair(certPath, keyPath string, der []byte, key *ecdsa.PrivateKey) error {
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, keyPEM, 0o600)
}

func readCertStatus(certPath, domain string) (spi.CertStatus, error) {
	raw, err := os.ReadFile(certPath)
	if errors.Is(err, os.ErrNotExist) {
		return spi.CertStatus{Domain: domain, Valid: false}, nil
	}
	if err != nil {
		return spi.CertStatus{}, err
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return spi.CertStatus{Domain: domain, Valid: false}, nil
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return spi.CertStatus{Domain: domain, Valid: false}, nil
	}
	now := time.Now().UTC()
	return spi.CertStatus{
		Domain:    domain,
		Issuer:    cert.Issuer.CommonName,
		ExpiresAt: cert.NotAfter,
		Valid:     now.After(cert.NotBefore) && now.Before(cert.NotAfter),
	}, nil
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}
