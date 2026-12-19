package notifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNtfyAndDiscordProviders(t *testing.T) {
	ctx := context.Background()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(t.TempDir(), "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	_ = vault.Set(ctx, "providers.notifier.ntfy.accessToken", "tk_123")
	_ = vault.Set(ctx, "providers.notifier.discord.webhookUrl", "https://discord.com/api/webhooks/1/abc")

	var ntfyTitle, ntfyAuth, ntfyPriorityHdr, discordBody string
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(r.URL.Host, "ntfy.local") {
				ntfyTitle = r.Header.Get("Title")
				ntfyAuth = r.Header.Get("Authorization")
				ntfyPriorityHdr = r.Header.Get("Priority")
				rec.WriteHeader(http.StatusOK)
			} else {
				discordBody = string(b)
				rec.WriteHeader(http.StatusNoContent)
			}
			return rec.Result(), nil
		}),
	}

	ntfy := NewNtfyProvider()
	ntfy.httpClient = client
	_ = ntfy.Configure(ctx, map[string]any{"serverUrl": "https://ntfy.local", "topic": "homelab"}, vault)
	if h, _ := ntfy.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy ntfy, got %+v", h)
	}
	if err := ntfy.Send(ctx, spi.Notification{
		Severity:  "critical",
		Title:     "Vaultwarden Down",
		Body:      "Health check failed",
		ActionURL: "https://lab.ts.net",
	}); err != nil {
		t.Fatalf("ntfy.Send() error: %v", err)
	}
	if ntfyTitle != "Vaultwarden Down" || ntfyAuth != "Bearer tk_123" || ntfyPriorityHdr != "5" {
		t.Fatalf("unexpected ntfy headers: title=%q auth=%q priority=%q", ntfyTitle, ntfyAuth, ntfyPriorityHdr)
	}

	discord := NewDiscordProvider()
	discord.httpClient = client
	_ = discord.Configure(ctx, map[string]any{"username": "LabBot"}, vault)
	if h, _ := discord.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy discord, got %+v", h)
	}
	if err := discord.Send(ctx, spi.Notification{
		Severity: "warning",
		Title:    "Backup Warning",
		Body:     "Slow S3 upload",
	}); err != nil {
		t.Fatalf("discord.Send() error: %v", err)
	}
	if !strings.Contains(discordBody, "LabBot") || !strings.Contains(discordBody, "Backup Warning") {
		t.Fatalf("unexpected discord payload: %s", discordBody)
	}
}
