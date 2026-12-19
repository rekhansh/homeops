// Package assistant implements read-only log/health inspection tools and safe confirmation-gated
// diagnostics powered by any configured AIProvider.
package assistant

import (
	"context"
	"fmt"
	"strings"

	"github.com/homeops-dev/homeops/internal/core/orchestrator"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// ToolInspection records a read-only inspection executed before calling the AI model.
type ToolInspection struct {
	Tool    string `json:"tool"`
	Target  string `json:"target,omitempty"`
	Summary string `json:"summary"`
}

// ProposedAction represents a mutating action suggested by diagnostics that requires explicit user confirmation.
type ProposedAction struct {
	ID      string `json:"id"`
	AppID   string `json:"appId"`
	Action  string `json:"action"` // start | stop | restart | rollback
	Reason  string `json:"reason"`
	Confirm string `json:"confirmLabel"`
}

// ChatRequest is sent by the UI AI diagnostics drawer.
type ChatRequest struct {
	AppID      string            `json:"appId,omitempty"`
	ProviderID string            `json:"providerId,omitempty"`
	Skills     []string          `json:"skills,omitempty"`
	Messages   []spi.ChatMessage `json:"messages"`
}

// ChatResponse returns the assistant reply, read-only tool trace, and confirmation-gated proposals.
type ChatResponse struct {
	Reply           string           `json:"reply"`
	ProviderID      string           `json:"providerId"`
	SkillsUsed      []string         `json:"skillsUsed,omitempty"`
	Inspections     []ToolInspection `json:"inspections,omitempty"`
	ProposedActions []ProposedAction `json:"proposedActions,omitempty"`
}

// ExecuteRequest executes a user-confirmed proposed action.
type ExecuteRequest struct {
	AppID     string `json:"appId"`
	Action    string `json:"action"`
	Confirmed bool   `json:"confirmed"`
}

// Deps bundles control-plane dependencies for the diagnostics assistant.
type Deps struct {
	Platform     *platform.Adapter
	Store        store.Store
	Runtime      func() spi.RuntimeProvider
	Orchestrator *orchestrator.Manager
	AI           func() spi.AIProvider
	AIByID       func(ctx context.Context, id string) (spi.AIProvider, error)
}

// Assistant gathers read-only homelab diagnostics and enforces confirmation before mutations.
type Assistant struct {
	deps   Deps
	skills []registeredSkill
}

// New creates a diagnostics Assistant.
func New(deps Deps) *Assistant {
	return &Assistant{
		deps:   deps,
		skills: defaultSkills(),
	}
}

// ListSkills returns the registered granular AI diagnostic skills.
func (a *Assistant) ListSkills() []SkillSpec {
	out := make([]SkillSpec, 0, len(a.skills))
	for _, s := range a.skills {
		out = append(out, s.Spec)
	}
	return out
}

// Chat runs read-only inspection skills, queries the active AIProvider (or returns a deterministic
// diagnostic report if no AIProvider is configured), and returns proposed actions for user confirmation.
func (a *Assistant) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	if len(req.Messages) == 0 {
		return ChatResponse{}, fmt.Errorf("at least one message is required")
	}

	lastPrompt := strings.ToLower(req.Messages[len(req.Messages)-1].Content)
	inspections, contextText, proposals, skillsUsed, err := a.collectWithSkills(ctx, req.AppID, lastPrompt, req.Skills)
	if err != nil {
		return ChatResponse{}, err
	}

	var aiProv spi.AIProvider
	requestedProvider := strings.TrimSpace(req.ProviderID)
	if requestedProvider != "local_inspector" {
		if requestedProvider != "" {
			if a.deps.AI != nil {
				if active := a.deps.AI(); active != nil && active.Meta().ID == requestedProvider {
					aiProv = active
				}
			}
			if aiProv == nil && a.deps.AIByID != nil {
				resolved, err := a.deps.AIByID(ctx, requestedProvider)
				if err != nil {
					return ChatResponse{}, fmt.Errorf("AI provider %q unavailable: %w", requestedProvider, err)
				}
				aiProv = resolved
			}
			if aiProv == nil {
				return ChatResponse{}, fmt.Errorf("AI provider %q is not available", requestedProvider)
			}
		} else if a.deps.AI != nil {
			aiProv = a.deps.AI()
		}
	}

	if aiProv == nil {
		return ChatResponse{
			Reply:           buildOfflineDiagnosticReply(contextText, proposals),
			ProviderID:      "local_inspector",
			SkillsUsed:      skillsUsed,
			Inspections:     inspections,
			ProposedActions: proposals,
		}, nil
	}

	systemPrompt := "You are the HomeOps homelab diagnostics assistant. " +
		"Only state facts observed in the read-only inspection context below. " +
		"If a service is failing, explain the likely root cause from its logs/status and suggest whether a restart, start, or rollback is appropriate. " +
		"Never claim you already restarted or modified a service.\n\n" +
		"Read-only Inspection Context:\n" + contextText

	msgs := make([]spi.ChatMessage, 0, len(req.Messages)+1)
	msgs = append(msgs, spi.ChatMessage{Role: "system", Content: systemPrompt})
	msgs = append(msgs, req.Messages...)

	replyMsg, err := aiProv.Chat(ctx, msgs)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("%s chat failed: %w", aiProv.Meta().ID, err)
	}
	return ChatResponse{
		Reply:           replyMsg.Content,
		ProviderID:      aiProv.Meta().ID,
		SkillsUsed:      skillsUsed,
		Inspections:     inspections,
		ProposedActions: proposals,
	}, nil
}

// ExecuteConfirmedAction runs a mutating lifecycle action only when Confirmed is explicitly true.
func (a *Assistant) ExecuteConfirmedAction(ctx context.Context, req ExecuteRequest) (store.AppRecord, error) {
	if !req.Confirmed {
		return store.AppRecord{}, fmt.Errorf("explicit user confirmation (confirmed=true) is required before executing %q", req.Action)
	}
	if a.deps.Orchestrator == nil {
		return store.AppRecord{}, fmt.Errorf("orchestrator not configured")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "start", "stop", "restart", "rollback":
		return a.deps.Orchestrator.Action(ctx, strings.TrimSpace(req.AppID), action)
	default:
		return store.AppRecord{}, fmt.Errorf("unsupported confirmed action %q", req.Action)
	}
}

func (a *Assistant) collectWithSkills(
	ctx context.Context,
	explicitAppID string,
	promptLower string,
	requestedSkills []string,
) ([]ToolInspection, string, []ProposedAction, []string, error) {
	var apps []store.AppRecord
	var targetApps []store.AppRecord
	if a.deps.Store != nil {
		if listed, err := a.deps.Store.ListApps(ctx); err == nil {
			apps = listed
			for _, app := range apps {
				idLower := strings.ToLower(app.ID)
				nameLower := strings.ToLower(app.Name)
				matchesExplicit := explicitAppID != "" && strings.EqualFold(app.ID, explicitAppID)
				matchesPrompt := strings.Contains(promptLower, idLower) || (nameLower != "" && strings.Contains(promptLower, nameLower))
				isUnhealthy := app.LastError != "" || strings.EqualFold(app.Status, "failed") || strings.EqualFold(app.Status, "error") || strings.EqualFold(app.Status, "stopped")
				if matchesExplicit || matchesPrompt || isUnhealthy {
					targetApps = append(targetApps, app)
				}
			}
		}
	}

	selected, err := a.selectSkills(requestedSkills, promptLower, explicitAppID, len(targetApps) > 0)
	if err != nil {
		return nil, "", nil, nil, err
	}

	in := skillInput{
		ExplicitAppID: explicitAppID,
		PromptLower:   promptLower,
		Apps:          apps,
		TargetApps:    targetApps,
	}

	var inspections []ToolInspection
	var proposals []ProposedAction
	var skillsUsed []string
	var sb strings.Builder

	for _, sk := range selected {
		res := sk.Run(ctx, a, in)
		skillsUsed = append(skillsUsed, sk.Spec.ID)
		inspections = append(inspections, res.Inspections...)
		proposals = append(proposals, res.ProposedActions...)
		if res.ContextText != "" {
			sb.WriteString(res.ContextText)
		}
	}

	return inspections, sb.String(), proposals, skillsUsed, nil
}

func (a *Assistant) selectSkills(requested []string, promptLower, explicitAppID string, hasTargetApps bool) ([]registeredSkill, error) {
	byID := make(map[string]registeredSkill, len(a.skills))
	for _, s := range a.skills {
		byID[s.Spec.ID] = s
	}

	if len(requested) > 0 {
		var out []registeredSkill
		seen := make(map[string]bool)
		for _, id := range requested {
			clean := strings.TrimSpace(id)
			if clean == "" || seen[clean] {
				continue
			}
			sk, ok := byID[clean]
			if !ok {
				return nil, fmt.Errorf("unknown AI skill %q", clean)
			}
			seen[clean] = true
			out = append(out, sk)
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	fullAudit := strings.Contains(promptLower, "full audit") || strings.Contains(promptLower, "everything") || strings.Contains(promptLower, "all")
	var out []registeredSkill
	for _, sk := range a.skills {
		switch sk.Spec.ID {
		case "host_health", "app_status":
			out = append(out, sk)
		case "app_logs":
			if fullAudit || explicitAppID != "" || hasTargetApps || matchesAnyKeyword(promptLower, sk.Keywords) {
				out = append(out, sk)
			}
		default:
			if fullAudit || matchesAnyKeyword(promptLower, sk.Keywords) {
				out = append(out, sk)
			}
		}
	}
	return out, nil
}

func matchesAnyKeyword(promptLower string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(promptLower, kw) {
			return true
		}
	}
	return false
}

func formatErrSuffix(errStr string) string {
	if strings.TrimSpace(errStr) == "" {
		return ""
	}
	return ": " + strings.TrimSpace(errStr)
}

func buildOfflineDiagnosticReply(contextText string, proposals []ProposedAction) string {
	var b strings.Builder
	b.WriteString("No external AIProvider (Ollama, OpenAI, Gemini, or Anthropic) is currently enabled, so here is the read-only diagnostic summary from your node:\n\n")
	b.WriteString(contextText)
	if len(proposals) > 0 {
		b.WriteString("\nSuggested actions (awaiting your confirmation below):")
		for _, p := range proposals {
			b.WriteString(fmt.Sprintf("\n• %s: %s", p.Confirm, p.Reason))
		}
	}
	return b.String()
}
