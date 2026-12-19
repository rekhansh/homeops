package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type roundTripFn func(*http.Request) (*http.Response, error)

func (f roundTripFn) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAllFourAIProviders(t *testing.T) {
	ctx := context.Background()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(t.TempDir(), "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	_ = vault.Set(ctx, "providers.ai.openai_compatible.apiKey", "sk-openai")
	_ = vault.Set(ctx, "providers.ai.gemini.apiKey", "gm-key")
	_ = vault.Set(ctx, "providers.ai.anthropic.apiKey", "ant-key")

	client := &http.Client{
		Transport: roundTripFn(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			switch {
			case strings.HasSuffix(r.URL.Path, "/api/tags"):
				_, _ = rec.WriteString(`{"models":[{"name":"llama3.2"}]}`)
			case strings.HasSuffix(r.URL.Path, "/api/chat"):
				_, _ = rec.WriteString(`{"message":{"role":"assistant","content":"ollama-ok"}}`)
			case strings.HasSuffix(r.URL.Path, "/chat/completions"):
				_, _ = rec.WriteString(`{"choices":[{"message":{"role":"assistant","content":"openai-ok"}}]}`)
			case strings.Contains(r.URL.Path, ":generateContent"):
				_, _ = rec.WriteString(`{"candidates":[{"content":{"parts":[{"text":"gemini-ok"}]}}]}`)
			case strings.HasSuffix(r.URL.Path, "/messages"):
				_, _ = rec.WriteString(`{"content":[{"text":"anthropic-ok"}]}`)
			}
			return rec.Result(), nil
		}),
	}

	msgs := []spi.ChatMessage{
		{Role: "system", Content: "You are HomeOps diagnostics."},
		{Role: "user", Content: "Why is Immich unhealthy?"},
	}

	ol := NewOllamaProvider()
	ol.httpClient = client
	_ = ol.Configure(ctx, map[string]any{"model": "llama3.2"}, vault)
	if h, _ := ol.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("ollama health = %+v", h)
	}
	if res, err := ol.Chat(ctx, msgs); err != nil || res.Content != "ollama-ok" {
		t.Fatalf("ollama chat = (%+v, %v)", res, err)
	}

	oa := NewOpenAICompatibleProvider()
	oa.httpClient = client
	_ = oa.Configure(ctx, map[string]any{"baseUrl": "https://api.openai.com/v1", "model": "gpt-4o-mini"}, vault)
	if h, _ := oa.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("openai health = %+v", h)
	}
	if res, err := oa.Chat(ctx, msgs); err != nil || res.Content != "openai-ok" {
		t.Fatalf("openai chat = (%+v, %v)", res, err)
	}

	gm := NewGeminiProvider()
	gm.httpClient = client
	_ = gm.Configure(ctx, map[string]any{"model": "gemini-2.5-flash"}, vault)
	if h, _ := gm.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("gemini health = %+v", h)
	}
	if res, err := gm.Chat(ctx, msgs); err != nil || res.Content != "gemini-ok" {
		t.Fatalf("gemini chat = (%+v, %v)", res, err)
	}

	an := NewAnthropicProvider()
	an.httpClient = client
	_ = an.Configure(ctx, map[string]any{"model": "claude-3-5-sonnet-latest"}, vault)
	if h, _ := an.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("anthropic health = %+v", h)
	}
	if res, err := an.Chat(ctx, msgs); err != nil || res.Content != "anthropic-ok" {
		t.Fatalf("anthropic chat = (%+v, %v)", res, err)
	}
}
