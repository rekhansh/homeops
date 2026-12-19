// Package catalog implements CatalogSource providers and docker-compose.yml import.
package catalog

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

//go:embed embedded/*/*
var embeddedApps embed.FS

type appManifest struct {
	ID               string                   `json:"id"`
	Name             string                   `json:"name"`
	Version          string                   `json:"version"`
	Tagline          string                   `json:"tagline"`
	Category         string                   `json:"category"`
	Architectures    []string                 `json:"architectures"`
	DefaultPort         int                      `json:"defaultPort"`
	DefaultSubdomain    string                   `json:"defaultSubdomain"`
	SupportsPathRouting *bool                    `json:"supportsPathRouting,omitempty"`
	Requirements     *spi.AppRequirementsSpec `json:"requirements,omitempty"`
	BackupHooks      []spi.BackupHookSpec     `json:"backupHooks,omitempty"`
	ConfigSchema     map[string]any           `json:"configSchema"`
}

// BuiltinCatalog serves embedded starter applications.
type BuiltinCatalog struct {
	apps map[string]spi.CatalogAppDetail
}

// NewBuiltinCatalog loads all embedded app manifests.
func NewBuiltinCatalog() (*BuiltinCatalog, error) {
	c := &BuiltinCatalog{apps: make(map[string]spi.CatalogAppDetail)}
	if err := c.loadEmbedded(); err != nil {
		return nil, err
	}
	return c, nil
}

// Meta returns provider metadata.
func (c *BuiltinCatalog) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "builtin",
		Category:     spi.CategoryCatalog,
		DisplayName:  "Built-in App Catalog",
		Version:      "0.1.0",
		Description:  "Curated multi-arch self-hosted app templates bundled with homeops.",
		Capabilities: []string{"multi_arch", "compose_templates"},
		ConfigSchema: json.RawMessage(`{"type":"object"}`),
	}
}

// Configure applies optional catalog configuration.
func (c *BuiltinCatalog) Configure(context.Context, map[string]any, spi.SecretReader) error {
	return nil
}

// HealthCheck verifies embedded manifests loaded.
func (c *BuiltinCatalog) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   fmt.Sprintf("%d built-in apps available", len(c.apps)),
		CheckedAt: time.Now(),
	}, nil
}

// Sync refreshes built-in catalog definitions.
func (c *BuiltinCatalog) Sync(context.Context) error {
	return c.loadEmbedded()
}

// ListApps returns catalog summaries with hostArch compatibility flags.
// Windows and macOS hosts run Linux containers via Docker Desktop/OrbStack/WSL2,
// so "windows/<arch>" and "darwin/<arch>" map to "linux/<arch>".
func (c *BuiltinCatalog) ListApps(_ context.Context, hostArch string) ([]spi.CatalogAppSummary, error) {
	targetArch := normalizeContainerArch(hostArch)
	out := make([]spi.CatalogAppSummary, 0, len(c.apps))
	for _, a := range c.apps {
		compat := len(a.Architectures) == 0 || targetArch == "" || slices.Contains(a.Architectures, targetArch)
		summary := a.CatalogAppSummary
		summary.Compatible = compat
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func normalizeContainerArch(hostArch string) string {
	hostArch = strings.TrimSpace(hostArch)
	if after, ok := strings.CutPrefix(hostArch, "windows/"); ok {
		return "linux/" + after
	}
	if after, ok := strings.CutPrefix(hostArch, "darwin/"); ok {
		return "linux/" + after
	}
	return hostArch
}

// ParseComposeYAML parses user-supplied Docker Compose YAML into a deployable draft.
func (c *BuiltinCatalog) ParseComposeYAML(appID, rawYAML string) (spi.CatalogAppDetail, error) {
	return ParseComposeYAML(appID, rawYAML)
}

// GetApp returns full manifest and Compose template for appID.
func (c *BuiltinCatalog) GetApp(_ context.Context, appID, _ string) (spi.CatalogAppDetail, error) {
	app, ok := c.apps[strings.TrimSpace(appID)]
	if !ok {
		return spi.CatalogAppDetail{}, fmt.Errorf("catalog app %q not found", appID)
	}
	return app, nil
}

func (c *BuiltinCatalog) loadEmbedded() error {
	entries, err := fs.ReadDir(embeddedApps, "embedded")
	if err != nil {
		return fmt.Errorf("read embedded catalog: %w", err)
	}

	loaded := make(map[string]spi.CatalogAppDetail)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := path.Join("embedded", entry.Name())
		manifestBytes, err := fs.ReadFile(embeddedApps, path.Join(dir, "manifest.json"))
		if err != nil {
			return fmt.Errorf("read manifest for %s: %w", entry.Name(), err)
		}
		composeBytes, err := fs.ReadFile(embeddedApps, path.Join(dir, "compose.template.yaml"))
		if err != nil {
			return fmt.Errorf("read compose template for %s: %w", entry.Name(), err)
		}

		var m appManifest
		if err := json.Unmarshal(manifestBytes, &m); err != nil {
			return fmt.Errorf("parse manifest for %s: %w", entry.Name(), err)
		}
		loaded[m.ID] = spi.CatalogAppDetail{
			CatalogAppSummary: spi.CatalogAppSummary{
				ID:               m.ID,
				Name:             m.Name,
				Version:          m.Version,
				Tagline:          m.Tagline,
				Category:         m.Category,
				Architectures:    m.Architectures,
				Compatible:       true,
				DefaultPort:         m.DefaultPort,
				DefaultSubdomain:    m.DefaultSubdomain,
				SupportsPathRouting: m.SupportsPathRouting,
				Requirements:     m.Requirements,
				BackupHooks:      m.BackupHooks,
				ConfigSchema:     m.ConfigSchema,
			},
			ComposeTemplate: string(composeBytes),
		}
	}
	c.apps = loaded
	return nil
}
