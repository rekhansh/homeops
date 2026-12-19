package dns

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func handlerClient(h http.HandlerFunc) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			h(rec, r)
			return rec.Result(), nil
		}),
	}
}

func TestCloudflareFullCRUDAndACME(t *testing.T) {
	ctx := context.Background()
	var sawPost, sawPut, sawDelete bool
	existingMode := false

	cf := NewCloudflareProvider()
	if h, _ := cf.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health before Configure, got %+v", h)
	}

	cf.client = handlerClient(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cf-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/user/tokens/verify":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/client/v4/zones") && !strings.Contains(r.URL.Path, "dns_records"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  []map[string]string{{"id": "z1", "name": "example.com"}},
			})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/dns_records"):
			if existingMode {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success": true,
					"result":  []map[string]string{{"id": "rec1"}},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{}})
			}
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/dns_records"):
			sawPost = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]string{"id": "rec1"}})
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/dns_records/rec1"):
			sawPut = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]string{"id": "rec1"}})
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/dns_records/rec1"):
			sawDelete = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	if err := cf.Configure(ctx, map[string]any{"baseUrl": "https://api.cloudflare.com/client/v4", "apiToken": "cf-tok"}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}
	if h, _ := cf.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy after Configure, got %+v", h)
	}

	// Create new record (POST).
	if err := cf.UpsertRecord(ctx, "example.com", spi.DNSRecord{Type: "A", Name: "vault", Value: "100.64.0.10"}); err != nil {
		t.Fatalf("UpsertRecord(POST) error: %v", err)
	}
	// Update existing record (PUT) + ACME TXT present & clean (DELETE).
	existingMode = true
	if err := cf.PresentTXT(ctx, "vault.example.com", "challenge-val"); err != nil {
		t.Fatalf("PresentTXT() error: %v", err)
	}
	if err := cf.CleanTXT(ctx, "vault.example.com", "challenge-val"); err != nil {
		t.Fatalf("CleanTXT() error: %v", err)
	}
	if !sawPost || !sawPut || !sawDelete {
		t.Fatalf("expected POST (%v), PUT (%v), and DELETE (%v)", sawPost, sawPut, sawDelete)
	}
}

func TestRoute53SigV4CRUDAndACME(t *testing.T) {
	ctx := context.Background()
	var sawUpsert, sawDelete bool

	r53 := NewRoute53Provider()
	if h, _ := r53.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health before Configure, got %+v", h)
	}

	r53.client = handlerClient(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/2013-04-01/hostedzone":
			_, _ = w.Write([]byte(`<ListHostedZonesResponse><HostedZones><HostedZone><Id>/hostedzone/Z123</Id><Name>example.com.</Name></HostedZone></HostedZones></ListHostedZonesResponse>`))
		case r.Method == http.MethodPost && r.URL.Path == "/2013-04-01/hostedzone/Z123/rrset":
			b, _ := io.ReadAll(r.Body)
			bodyStr := string(b)
			if strings.Contains(bodyStr, "UPSERT") {
				sawUpsert = true
			}
			if strings.Contains(bodyStr, "DELETE") {
				sawDelete = true
			}
			_, _ = w.Write([]byte(`<ChangeResourceRecordSetsResponse></ChangeResourceRecordSetsResponse>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	if err := r53.Configure(ctx, map[string]any{
		"endpoint":        "https://route53.amazonaws.com",
		"accessKeyId":     "AKIAIOSFODNN7EXAMPLE",
		"secretAccessKey": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}
	if h, _ := r53.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy Route53, got %+v", h)
	}

	if err := r53.UpsertRecord(ctx, "example.com", spi.DNSRecord{Type: "A", Name: "vault", Value: "100.64.0.10"}); err != nil {
		t.Fatalf("UpsertRecord() error: %v", err)
	}
	if err := r53.PresentTXT(ctx, "vault.example.com", "val123"); err != nil {
		t.Fatalf("PresentTXT() error: %v", err)
	}
	if err := r53.CleanTXT(ctx, "vault.example.com", "val123"); err != nil {
		t.Fatalf("CleanTXT() error: %v", err)
	}
	if err := r53.DeleteRecord(ctx, "example.com", "A:vault:100.64.0.10"); err != nil {
		t.Fatalf("DeleteRecord() error: %v", err)
	}
	if !sawUpsert || !sawDelete {
		t.Fatalf("expected both UPSERT (%v) and DELETE (%v) batches", sawUpsert, sawDelete)
	}
}

func TestCloudflareDeleteRecordByHostname(t *testing.T) {
	ctx := context.Background()
	var sawLookup, sawDelete bool

	cf := NewCloudflareProvider()
	cf.client = handlerClient(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/user/tokens/verify":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/client/v4/zones") && !strings.Contains(r.URL.Path, "dns_records"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  []map[string]string{{"id": "z1", "name": "example.com"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/zones/z1/dns_records":
			if got := r.URL.Query().Get("name"); got != "status.homeops.example.com" {
				t.Fatalf("expected lookup name status.homeops.example.com, got %q", got)
			}
			sawLookup = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  []map[string]string{{"id": "rec-old"}},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/client/v4/zones/z1/dns_records/rec-old":
			sawDelete = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	if err := cf.Configure(ctx, map[string]any{"baseUrl": "https://api.cloudflare.com/client/v4", "apiToken": "cf-tok"}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}
	if err := cf.DeleteRecord(ctx, "example.com", "status.homeops.example.com"); err != nil {
		t.Fatalf("DeleteRecord(hostname) error: %v", err)
	}
	if !sawLookup || !sawDelete {
		t.Fatalf("expected lookup (%v) and delete (%v)", sawLookup, sawDelete)
	}
}
