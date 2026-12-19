package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/orchestrator"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

type stubRuntime struct {
	restarted bool
}

func (s *stubRuntime) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "fake", Category: spi.CategoryRuntime, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubRuntime) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubRuntime) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubRuntime) Pull(context.Context, spi.StackSpec) error    { return nil }
func (s *stubRuntime) Up(context.Context, spi.StackSpec) error      { return nil }
func (s *stubRuntime) Down(context.Context, string) error           { return nil }
func (s *stubRuntime) Restart(context.Context, string) error        { s.restarted = true; return nil }
func (s *stubRuntime) Status(context.Context, string) (spi.AppStatus, error) {
	return spi.AppStatus{State: "running"}, nil
}
func (s *stubRuntime) Stats(context.Context, string) (spi.AppStats, error) { return spi.AppStats{}, nil }
func (s *stubRuntime) Exec(context.Context, string, string, []string) ([]byte, error) {
	return nil, nil
}
func (s *stubRuntime) StreamLogs(context.Context, string, spi.LogOptions) (<-chan spi.LogLine, error) {
	ch := make(chan spi.LogLine, 1)
	ch <- spi.LogLine{Service: "server", Line: "FATAL: database connection refused", Timestamp: time.Now()}
	close(ch)
	return ch, nil
}

type stubAI struct {
	gotMessages []spi.ChatMessage
}

func (s *stubAI) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "ollama", Category: spi.CategoryAI, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubAI) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubAI) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubAI) Chat(_ context.Context, msgs []spi.ChatMessage) (spi.ChatMessage, error) {
	s.gotMessages = msgs
	return spi.ChatMessage{Role: "assistant", Content: "Immich cannot reach Postgres; confirm a restart."}, nil
}

func TestAssistantReadOnlyInspectionAndConfirmationGate(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:        "immich",
		Name:      "Immich",
		Status:    "failed",
		LastError: "exit code 1",
	})

	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	cat, _ := catalog.NewBuiltinCatalog()
	rt := &stubRuntime{}
	mgr := orchestrator.NewManager(platform.New(), st, vault, cat, rt, events.NewBus())
	aiStub := &stubAI{}

	asst := New(Deps{
		Platform:     platform.New(),
		Store:        st,
		Runtime:      func() spi.RuntimeProvider { return rt },
		Orchestrator: mgr,
		AI:           func() spi.AIProvider { return aiStub },
	})

	resp, err := asst.Chat(ctx, ChatRequest{
		AppID:    "immich",
		Messages: []spi.ChatMessage{{Role: "user", Content: "Why is Immich unhealthy?"}},
	})
	if err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
	if resp.ProviderID != "ollama" || !strings.Contains(resp.Reply, "Postgres") {
		t.Fatalf("unexpected Chat() response: %+v", resp)
	}
	if len(resp.Inspections) < 3 || len(resp.ProposedActions) != 1 || resp.ProposedActions[0].Action != "restart" {
		t.Fatalf("expected read-only inspections and restart proposal, got %+v", resp)
	}
	// Ensure AI prompt received log evidence and Chat() never mutated runtime.
	if rt.restarted {
		t.Fatalf("Chat() must never execute mutating actions without confirmation")
	}
	if !strings.Contains(aiStub.gotMessages[0].Content, "database connection refused") {
		t.Fatalf("expected captured logs in AI system prompt, got %q", aiStub.gotMessages[0].Content)
	}

	// Unconfirmed execution must be rejected.
	if _, err := asst.ExecuteConfirmedAction(ctx, ExecuteRequest{AppID: "immich", Action: "restart", Confirmed: false}); err == nil {
		t.Fatalf("expected error when confirmed=false")
	}
	// Confirmed execution runs cleanly.
	if _, err := asst.ExecuteConfirmedAction(ctx, ExecuteRequest{AppID: "immich", Action: "restart", Confirmed: true}); err != nil {
		t.Fatalf("ExecuteConfirmedAction() error: %v", err)
	}
	if !rt.restarted {
		t.Fatalf("expected confirmed restart to invoke runtime.Restart")
	}
}

func TestAssistantProviderSelection(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	cat, _ := catalog.NewBuiltinCatalog()
	rt := &stubRuntime{}
	mgr := orchestrator.NewManager(platform.New(), st, vault, cat, rt, events.NewBus())
	defaultAI := &stubAI{}

	asst := New(Deps{
		Platform:     platform.New(),
		Store:        st,
		Runtime:      func() spi.RuntimeProvider { return rt },
		Orchestrator: mgr,
		AI:           func() spi.AIProvider { return defaultAI },
		AIByID: func(_ context.Context, id string) (spi.AIProvider, error) {
			if id == "gemini" {
				return &stubAIWithID{id: "gemini"}, nil
			}
			return nil, fmt.Errorf("unknown provider %s", id)
		},
	})

	// Explicit local_inspector bypasses configured AI provider.
	localResp, err := asst.Chat(ctx, ChatRequest{
		ProviderID: "local_inspector",
		Messages:   []spi.ChatMessage{{Role: "user", Content: "check status"}},
	})
	if err != nil {
		t.Fatalf("local_inspector Chat() error: %v", err)
	}
	if localResp.ProviderID != "local_inspector" {
		t.Fatalf("expected local_inspector, got %q", localResp.ProviderID)
	}

	// Explicit providerId resolves via AIByID.
	geminiResp, err := asst.Chat(ctx, ChatRequest{
		ProviderID: "gemini",
		Messages:   []spi.ChatMessage{{Role: "user", Content: "check status"}},
	})
	if err != nil {
		t.Fatalf("gemini Chat() error: %v", err)
	}
	if geminiResp.ProviderID != "gemini" {
		t.Fatalf("expected gemini, got %q", geminiResp.ProviderID)
	}
}

type stubAIWithID struct {
	id string
}

func (s *stubAIWithID) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: s.id, Category: spi.CategoryAI, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubAIWithID) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubAIWithID) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubAIWithID) Chat(_ context.Context, _ []spi.ChatMessage) (spi.ChatMessage, error) {
	return spi.ChatMessage{Role: "assistant", Content: "reply from " + s.id}, nil
}

func TestAssistantGranularAndCombinedSkills(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	defer func() { _ = st.Close() }()

	unsupported := false
	_ = st.SaveNodeConfig(ctx, store.NodeConfig{
		NodeName: "skill-node",
		Routing: store.RoutingDefaults{
			DefaultAccessMode: "public",
			DNSProviderID:     "cloudflare",
			IngressID:         "cloudflared",
			DefaultBaseDomain: "homeops.example.com",
		},
	})
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:                  "uptime-kuma",
		Name:                "Uptime Kuma",
		AccessMode:          "public",
		PathPrefix:          "/status",
		SupportsPathRouting: &unsupported,
		Status:              "running",
	})

	asst := New(Deps{
		Platform: platform.New(),
		Store:    st,
	})
	if len(asst.ListSkills()) < 6 {
		t.Fatalf("expected at least 6 granular skills, got %d", len(asst.ListSkills()))
	}

	// Explicit skill combination.
	resp, err := asst.Chat(ctx, ChatRequest{
		ProviderID: "local_inspector",
		Skills:     []string{"routing_audit", "provider_health"},
		Messages:   []spi.ChatMessage{{Role: "user", Content: "check why status returns 404"}},
	})
	if err != nil {
		t.Fatalf("combined skills Chat() error: %v", err)
	}
	if len(resp.SkillsUsed) != 2 || resp.SkillsUsed[0] != "routing_audit" || resp.SkillsUsed[1] != "provider_health" {
		t.Fatalf("expected [routing_audit provider_health], got %+v", resp.SkillsUsed)
	}
	if !strings.Contains(resp.Reply, "supportsPathRouting=false") {
		t.Fatalf("expected routing_audit finding in reply, got %q", resp.Reply)
	}

	// Unknown skill must error cleanly.
	if _, err := asst.Chat(ctx, ChatRequest{
		ProviderID: "local_inspector",
		Skills:     []string{"nonexistent_skill"},
		Messages:   []spi.ChatMessage{{Role: "user", Content: "hi"}},
	}); err == nil {
		t.Fatalf("expected error for unknown skill")
	}
}
