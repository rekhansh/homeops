package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// SkillSpec describes a granular, composable read-only diagnostic skill.
type SkillSpec struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

type skillInput struct {
	ExplicitAppID string
	PromptLower   string
	Apps          []store.AppRecord
	TargetApps    []store.AppRecord
}

type skillResult struct {
	Inspections     []ToolInspection
	ContextText     string
	ProposedActions []ProposedAction
}

type registeredSkill struct {
	Spec     SkillSpec
	Keywords []string
	Run      func(ctx context.Context, a *Assistant, in skillInput) skillResult
}

func defaultSkills() []registeredSkill {
	return []registeredSkill{
		{
			Spec: SkillSpec{
				ID:          "host_health",
				Name:        "Host Health",
				Category:    "system",
				Description: "Inspect host OS, architecture, GPU vendors, and container runtime readiness.",
			},
			Keywords: []string{"host", "os", "ram", "cpu", "gpu", "docker", "podman", "runtime", "preflight"},
			Run:      runHostHealthSkill,
		},
		{
			Spec: SkillSpec{
				ID:          "app_status",
				Name:        "App Status",
				Category:    "apps",
				Description: "List installed stacks, access modes, URLs, and recorded errors.",
			},
			Keywords: []string{"app", "stack", "status", "running", "stopped", "error", "fail"},
			Run:      runAppStatusSkill,
		},
		{
			Spec: SkillSpec{
				ID:          "app_logs",
				Name:        "App Logs & Recovery",
				Category:    "apps",
				Description: "Capture recent container logs for target/unhealthy apps and suggest safe recovery actions.",
			},
			Keywords: []string{"log", "crash", "exit", "error", "fail", "restart", "rollback", "start", "stop", "down"},
			Run:      runAppLogsSkill,
		},
		{
			Spec: SkillSpec{
				ID:          "routing_audit",
				Name:        "Routing & SSL Audit",
				Category:    "networking",
				Description: "Audit node routing defaults, Cloudflare Universal SSL subdomain depth, and path-routing compatibility.",
			},
			Keywords: []string{"route", "routing", "dns", "ssl", "tls", "https", "http", "domain", "subdomain", "path", "url", "404", "tunnel", "cloudflare", "caddy", "tailscale", "public", "access"},
			Run:      runRoutingAuditSkill,
		},
		{
			Spec: SkillSpec{
				ID:          "provider_health",
				Name:        "Providers Audit",
				Category:    "providers",
				Description: "Inspect configured and enabled DNS, Ingress, Remote Access, Cert, Backup, and AI providers.",
			},
			Keywords: []string{"provider", "integration", "cloudflare", "caddy", "tailscale", "tunnel", "traefik", "acme", "oidc", "restic"},
			Run:      runProviderHealthSkill,
		},
		{
			Spec: SkillSpec{
				ID:          "backup_audit",
				Name:        "Backup Readiness",
				Category:    "backups",
				Description: "Inspect configured backup targets and recent app snapshots.",
			},
			Keywords: []string{"backup", "snapshot", "restore", "restic", "recovery"},
			Run:      runBackupAuditSkill,
		},
	}
}

func runHostHealthSkill(_ context.Context, a *Assistant, _ skillInput) skillResult {
	if a.deps.Platform == nil {
		return skillResult{}
	}
	pf := a.deps.Platform.Preflight()
	return skillResult{
		Inspections: []ToolInspection{{
			Tool:    "get_host_preflight",
			Summary: fmt.Sprintf("%s/%s runtimeReady=%v", pf.OS, pf.Arch, pf.RuntimeReady),
		}},
		ContextText: fmt.Sprintf("- Host: %s/%s (runtimeReady=%v, gpu=%v)\n", pf.OS, pf.Arch, pf.RuntimeReady, pf.GPUVendors),
	}
}

func runAppStatusSkill(_ context.Context, _ *Assistant, in skillInput) skillResult {
	var sb strings.Builder
	for _, app := range in.Apps {
		sb.WriteString(fmt.Sprintf("- App %s (%s): status=%s accessMode=%s url=%s", app.ID, app.Name, app.Status, app.AccessMode, app.URL))
		if app.LastError != "" {
			sb.WriteString(fmt.Sprintf(" lastError=%q", app.LastError))
		}
		sb.WriteString("\n")
	}
	return skillResult{
		Inspections: []ToolInspection{{
			Tool:    "list_apps",
			Summary: fmt.Sprintf("%d installed stack(s)", len(in.Apps)),
		}},
		ContextText: sb.String(),
	}
}

func runAppLogsSkill(ctx context.Context, a *Assistant, in skillInput) skillResult {
	var inspections []ToolInspection
	var proposals []ProposedAction
	var sb strings.Builder

	var rt spi.RuntimeProvider
	if a.deps.Runtime != nil {
		rt = a.deps.Runtime()
	}

	for _, app := range in.TargetApps {
		inspections = append(inspections, ToolInspection{
			Tool:    "inspect_app",
			Target:  app.ID,
			Summary: fmt.Sprintf("status=%s", app.Status),
		})
		if rt != nil {
			logCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			ch, lerr := rt.StreamLogs(logCtx, app.ID, spi.LogOptions{Tail: 30, Follow: false})
			if lerr == nil {
				var lines []string
				for line := range ch {
					lines = append(lines, line.Line)
					if len(lines) >= 25 {
						break
					}
				}
				inspections = append(inspections, ToolInspection{
					Tool:    "read_app_logs",
					Target:  app.ID,
					Summary: fmt.Sprintf("captured %d recent log line(s)", len(lines)),
				})
				if len(lines) > 0 {
					sb.WriteString(fmt.Sprintf("\nRecent logs for %s:\n%s\n", app.ID, strings.Join(lines, "\n")))
				}
			}
			cancel()
		}

		st := strings.ToLower(app.Status)
		if st == "failed" || st == "error" || app.LastError != "" {
			proposals = append(proposals, ProposedAction{
				ID:      "restart-" + app.ID,
				AppID:   app.ID,
				Action:  "restart",
				Reason:  fmt.Sprintf("%s reported %s%s", app.ID, app.Status, formatErrSuffix(app.LastError)),
				Confirm: "Restart " + app.ID,
			})
			if app.PreviousCompose != "" {
				proposals = append(proposals, ProposedAction{
					ID:      "rollback-" + app.ID,
					AppID:   app.ID,
					Action:  "rollback",
					Reason:  fmt.Sprintf("Roll back %s to previous working Compose revision", app.ID),
					Confirm: "Rollback " + app.ID,
				})
			}
		} else if st == "stopped" {
			proposals = append(proposals, ProposedAction{
				ID:      "start-" + app.ID,
				AppID:   app.ID,
				Action:  "start",
				Reason:  fmt.Sprintf("%s is currently stopped", app.ID),
				Confirm: "Start " + app.ID,
			})
		}
	}

	return skillResult{
		Inspections:     inspections,
		ContextText:     sb.String(),
		ProposedActions: proposals,
	}
}

func runRoutingAuditSkill(ctx context.Context, a *Assistant, in skillInput) skillResult {
	if a.deps.Store == nil {
		return skillResult{}
	}
	cfg, err := a.deps.Store.GetNodeConfig(ctx)
	if err != nil {
		return skillResult{}
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("- Routing defaults: accessMode=%s dns=%s ingress=%s baseDomain=%q publicIp=%q\n",
		cfg.Routing.DefaultAccessMode, cfg.Routing.DNSProviderID, cfg.Routing.IngressID, cfg.Routing.DefaultBaseDomain, cfg.Routing.PublicIP))

	issues := 0
	for _, app := range in.Apps {
		if app.PathPrefix != "" && app.SupportsPathRouting != nil && !*app.SupportsPathRouting {
			issues++
			sb.WriteString(fmt.Sprintf("  ! %s uses pathPrefix=%q but marks supportsPathRouting=false (use subdomain routing)\n", app.ID, app.PathPrefix))
		}
		if app.AccessMode == "public" {
			dom := strings.TrimSpace(app.BaseDomain)
			if dom == "" {
				dom = strings.TrimSpace(cfg.Routing.DefaultBaseDomain)
			}
			dnsID := app.DNSProviderID
			if dnsID == "" {
				dnsID = cfg.Routing.DNSProviderID
			}
			ingID := app.IngressProviderID
			if ingID == "" {
				ingID = cfg.Routing.IngressID
			}
			if (dnsID == "cloudflare" || ingID == "cloudflared") && app.PathPrefix == "" && len(strings.Split(dom, ".")) >= 3 {
				issues++
				sb.WriteString(fmt.Sprintf("  ! %s (%s.%s) is a 2nd-level subdomain on Cloudflare; Free Universal SSL only covers 1-level subdomains\n", app.ID, app.Subdomain, dom))
			}
			if ingID != "cloudflared" && cfg.Routing.PublicIP == "" {
				issues++
				sb.WriteString(fmt.Sprintf("  ! %s is public without cloudflared and node publicIp is empty\n", app.ID))
			}
		}
	}

	return skillResult{
		Inspections: []ToolInspection{{
			Tool:    "audit_routing",
			Summary: fmt.Sprintf("defaultMode=%s issues=%d", cfg.Routing.DefaultAccessMode, issues),
		}},
		ContextText: sb.String(),
	}
}

func runProviderHealthSkill(ctx context.Context, a *Assistant, _ skillInput) skillResult {
	if a.deps.Store == nil {
		return skillResult{}
	}
	provs, err := a.deps.Store.ListProviderConfigs(ctx)
	if err != nil {
		return skillResult{}
	}
	enabled := 0
	var sb strings.Builder
	for _, p := range provs {
		if p.Enabled {
			enabled++
		}
		sb.WriteString(fmt.Sprintf("- Provider %s (%s): enabled=%v\n", p.ID, p.Category, p.Enabled))
	}
	if len(provs) == 0 {
		sb.WriteString("- Providers: none configured in store yet\n")
	}
	return skillResult{
		Inspections: []ToolInspection{{
			Tool:    "audit_providers",
			Summary: fmt.Sprintf("%d/%d enabled", enabled, len(provs)),
		}},
		ContextText: sb.String(),
	}
}

func runBackupAuditSkill(ctx context.Context, a *Assistant, _ skillInput) skillResult {
	if a.deps.Store == nil {
		return skillResult{}
	}
	targets, _ := a.deps.Store.ListBackupTargets(ctx)
	snaps, _ := a.deps.Store.ListBackupSnapshots(ctx, "")
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("- Backups: %d target(s), %d snapshot(s)\n", len(targets), len(snaps)))
	for _, t := range targets {
		sb.WriteString(fmt.Sprintf("  * target %s (%s): enabled=%v\n", t.Name, t.Kind, t.Enabled))
	}
	return skillResult{
		Inspections: []ToolInspection{{
			Tool:    "audit_backups",
			Summary: fmt.Sprintf("%d target(s), %d snapshot(s)", len(targets), len(snaps)),
		}},
		ContextText: sb.String(),
	}
}
