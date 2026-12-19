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
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLocalCAIssueReuseIPSANAndMissingStatus(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	ca := NewLocalCAProvider(dir)

	if st, err := ca.CertStatus(ctx, "missing.home.arpa"); err != nil || st.Valid {
		t.Fatalf("expected Valid=false for missing cert, got (%+v, %v)", st, err)
	}

	if err := ca.EnsureCert(ctx, []string{"vault.home.arpa", "100.64.0.10"}, nil); err != nil {
		t.Fatalf("EnsureCert() error: %v", err)
	}
	st, err := ca.CertStatus(ctx, "vault.home.arpa")
	if err != nil || !st.Valid || st.Issuer != "homeops Local Root CA" {
		t.Fatalf("unexpected CertStatus: (%+v, %v)", st, err)
	}

	info1, _ := os.Stat(filepath.Join(dir, "vault.home.arpa.crt"))
	if err := ca.EnsureCert(ctx, []string{"vault.home.arpa"}, nil); err != nil {
		t.Fatalf("EnsureCert(reuse) error: %v", err)
	}
	info2, _ := os.Stat(filepath.Join(dir, "vault.home.arpa.crt"))
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("expected existing valid cert to be reused without re-signing")
	}

	rootPEM, err := ca.ExportTrustRoot(ctx)
	if err != nil || !strings.Contains(string(rootPEM), "BEGIN CERTIFICATE") {
		t.Fatalf("unexpected ExportTrustRoot: (%d bytes, %v)", len(rootPEM), err)
	}
}

type fakeSolver struct {
	presented map[string]string
	cleaned   bool
}

func (f *fakeSolver) PresentTXT(_ context.Context, domain, value string) error {
	f.presented[domain] = value
	return nil
}

func (f *fakeSolver) CleanTXT(context.Context, string, string) error {
	f.cleaned = true
	return nil
}

func TestACMEDNS01OrderFlowAndGuards(t *testing.T) {
	ctx := context.Background()

	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "vault.example.com"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(90 * 24 * time.Hour),
	}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	base := "https://acme.local"
	var failChall bool
	acme := NewACMEDNS01Provider(t.TempDir())
	acme.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			w.Header().Set("Replay-Nonce", "nonce-123")
			switch r.URL.Path {
			case "/directory":
				_ = json.NewEncoder(w).Encode(map[string]string{
					"newNonce":   base + "/new-nonce",
					"newAccount": base + "/new-account",
					"newOrder":   base + "/new-order",
				})
			case "/new-nonce":
				w.WriteHeader(http.StatusOK)
			case "/new-account":
				w.Header().Set("Location", base+"/acct/1")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"status":"valid"}`))
			case "/new-order":
				w.Header().Set("Location", base+"/order/1")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"authorizations": []string{base + "/authz/1"},
					"finalize":       base + "/finalize/1",
				})
			case "/authz/1":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"identifier": map[string]string{"type": "dns", "value": "vault.example.com"},
					"challenges": []map[string]string{{
						"type":  "dns-01",
						"url":   base + "/chall/1",
						"token": "tok-xyz",
					}},
				})
			case "/chall/1":
				if failChall {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"detail":"challenge failed"}`))
					return w.Result(), nil
				}
				_, _ = w.Write([]byte(`{"status":"valid"}`))
			case "/finalize/1":
				_ = json.NewEncoder(w).Encode(map[string]string{"certificate": base + "/cert/1"})
			case "/cert/1":
				w.Header().Set("Content-Type", "application/pem-certificate-chain")
				_, _ = w.Write(certPEM)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
			return w.Result(), nil
		}),
	}
	_ = acme.Configure(ctx, map[string]any{"email": "admin@example.com", "directoryUrl": base + "/directory"}, nil)

	if err := acme.EnsureCert(ctx, []string{"vault.example.com"}, nil); err == nil {
		t.Fatalf("expected error when DNSChallengeSolver is nil")
	}

	// Challenge error must still invoke CleanTXT.
	failChall = true
	badSolver := &fakeSolver{presented: make(map[string]string)}
	if err := acme.EnsureCert(ctx, []string{"vault.example.com"}, badSolver); err == nil || !badSolver.cleaned {
		t.Fatalf("expected error and CleanTXT cleanup on failed challenge")
	}
	failChall = false

	solver := &fakeSolver{presented: make(map[string]string)}
	if err := acme.EnsureCert(ctx, []string{"vault.example.com"}, solver); err != nil {
		t.Fatalf("EnsureCert() error: %v", err)
	}
	if solver.presented["vault.example.com"] == "" || !solver.cleaned {
		t.Fatalf("expected DNS-01 TXT presented & cleaned: %+v", solver)
	}
	st, err := acme.CertStatus(ctx, "vault.example.com")
	if err != nil || !st.Valid {
		t.Fatalf("expected valid cert status, got (%+v, %v)", st, err)
	}
}
