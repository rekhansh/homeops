package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// GitRunner abstracts git CLI calls for testing external catalog sync.
type GitRunner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

type osGitRunner struct{}

func (osGitRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "git", args...).CombinedOutput()
}

// CompositeCatalog combines BuiltinCatalog with user-added external Git catalogs.
type CompositeCatalog struct {
	mu          sync.RWMutex
	builtin     *BuiltinCatalog
	store       store.Store
	catalogsDir string
	git         GitRunner
	external    map[string]spi.CatalogAppDetail
}

// NewCompositeCatalog wraps builtin and loads any previously synced external Git catalogs on disk.
func NewCompositeCatalog(builtin *BuiltinCatalog, st store.Store, catalogsDir string) *CompositeCatalog {
	c := &CompositeCatalog{
		builtin:     builtin,
		store:       st,
		catalogsDir: catalogsDir,
		git:         osGitRunner{},
		external:    make(map[string]spi.CatalogAppDetail),
	}
	_ = c.reloadExternalFromDisk(context.Background())
	return c
}

func (c *CompositeCatalog) Meta() spi.ProviderMeta {
	return c.builtin.Meta()
}

func (c *CompositeCatalog) Configure(ctx context.Context, cfg map[string]any, sec spi.SecretReader) error {
	return c.builtin.Configure(ctx, cfg, sec)
}

func (c *CompositeCatalog) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	c.mu.RLock()
	extCount := len(c.external)
	c.mu.RUnlock()
	base, err := c.builtin.HealthCheck(ctx)
	if err != nil {
		return base, err
	}
	if extCount > 0 {
		base.Message = fmt.Sprintf("%s + %d external Git app(s)", base.Message, extCount)
	}
	return base, nil
}

func (c *CompositeCatalog) ParseComposeYAML(appID, rawYAML string) (spi.CatalogAppDetail, error) {
	return c.builtin.ParseComposeYAML(appID, rawYAML)
}

// Sync refreshes built-in apps and reloads external Git catalogs from disk.
func (c *CompositeCatalog) Sync(ctx context.Context) error {
	if err := c.builtin.Sync(ctx); err != nil {
		return err
	}
	return c.reloadExternalFromDisk(ctx)
}

// ListApps merges built-in and external catalog entries with hostArch compatibility flags.
func (c *CompositeCatalog) ListApps(ctx context.Context, hostArch string) ([]spi.CatalogAppSummary, error) {
	base, err := c.builtin.ListApps(ctx, hostArch)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(base))
	for _, a := range base {
		seen[a.ID] = true
	}

	targetArch := normalizeContainerArch(hostArch)
	c.mu.RLock()
	for _, ext := range c.external {
		if seen[ext.ID] {
			continue
		}
		summary := ext.CatalogAppSummary
		summary.Compatible = len(summary.Architectures) == 0 || targetArch == "" || slices.Contains(summary.Architectures, targetArch)
		base = append(base, summary)
	}
	c.mu.RUnlock()

	sort.Slice(base, func(i, j int) bool { return base[i].ID < base[j].ID })
	return base, nil
}

// GetApp resolves an app from built-in or external Git catalogs.
func (c *CompositeCatalog) GetApp(ctx context.Context, appID, version string) (spi.CatalogAppDetail, error) {
	if detail, err := c.builtin.GetApp(ctx, appID, version); err == nil {
		return detail, nil
	}
	c.mu.RLock()
	detail, ok := c.external[strings.TrimSpace(appID)]
	c.mu.RUnlock()
	if ok {
		return detail, nil
	}
	return spi.CatalogAppDetail{}, fmt.Errorf("catalog app %q not found", appID)
}

// AddAndSyncSource saves an external Git catalog source, clones/pulls it, and indexes its apps.
func (c *CompositeCatalog) AddAndSyncSource(ctx context.Context, src store.ExternalCatalogSource) (store.ExternalCatalogSource, error) {
	src.ID = strings.TrimSpace(src.ID)
	src.Name = strings.TrimSpace(src.Name)
	src.URL = strings.TrimSpace(src.URL)
	src.Branch = strings.TrimSpace(src.Branch)
	if src.URL == "" {
		return store.ExternalCatalogSource{}, fmt.Errorf("git repository url is required")
	}
	if src.ID == "" {
		src.ID = slugifyCatalogID(src.Name)
		if src.ID == "" {
			src.ID = slugifyCatalogID(filepath.Base(strings.TrimSuffix(src.URL, ".git")))
		}
	}
	if src.Name == "" {
		src.Name = src.ID
	}
	if src.Branch == "" {
		src.Branch = "main"
	}
	src.Enabled = true

	if err := c.store.SaveCatalogSource(ctx, src); err != nil {
		return store.ExternalCatalogSource{}, err
	}
	return c.SyncSource(ctx, src.ID)
}

// SyncSource clones or pulls a persisted external Git catalog and reloads its apps.
func (c *CompositeCatalog) SyncSource(ctx context.Context, sourceID string) (store.ExternalCatalogSource, error) {
	sources, err := c.store.ListCatalogSources(ctx)
	if err != nil {
		return store.ExternalCatalogSource{}, err
	}
	var target *store.ExternalCatalogSource
	for i := range sources {
		if sources[i].ID == sourceID {
			target = &sources[i]
			break
		}
	}
	if target == nil {
		return store.ExternalCatalogSource{}, store.ErrNotFound
	}

	destDir := filepath.Join(c.catalogsDir, target.ID)
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return *target, err
	}

	var gitOut []byte
	var gitErr error
	if _, statErr := os.Stat(filepath.Join(destDir, ".git")); statErr == nil {
		gitOut, gitErr = c.git.Run(ctx, "-C", destDir, "pull", "--ff-only")
	} else {
		args := []string{"clone", "--depth", "1"}
		if target.Branch != "" {
			args = append(args, "--branch", target.Branch)
		}
		args = append(args, target.URL, destDir)
		gitOut, gitErr = c.git.Run(ctx, args...)
	}

	if gitErr != nil {
		target.LastError = strings.TrimSpace(string(gitOut))
		if target.LastError == "" {
			target.LastError = gitErr.Error()
		}
		target.LastSyncedAt = time.Now().UTC()
		_ = c.store.SaveCatalogSource(ctx, *target)
		return *target, fmt.Errorf("sync git catalog %s: %s", target.ID, target.LastError)
	}

	apps, loadErr := scanExternalCatalogDir(destDir)
	if loadErr != nil {
		target.LastError = loadErr.Error()
		target.LastSyncedAt = time.Now().UTC()
		_ = c.store.SaveCatalogSource(ctx, *target)
		return *target, loadErr
	}

	target.AppCount = len(apps)
	target.LastError = ""
	target.LastSyncedAt = time.Now().UTC()
	if err := c.store.SaveCatalogSource(ctx, *target); err != nil {
		return *target, err
	}
	_ = c.reloadExternalFromDisk(ctx)
	return *target, nil
}

// DeleteSource removes an external Git catalog source and its cloned directory.
func (c *CompositeCatalog) DeleteSource(ctx context.Context, sourceID string) error {
	if err := c.store.DeleteCatalogSource(ctx, sourceID); err != nil {
		return err
	}
	_ = os.RemoveAll(filepath.Join(c.catalogsDir, sourceID))
	return c.reloadExternalFromDisk(ctx)
}

func (c *CompositeCatalog) reloadExternalFromDisk(ctx context.Context) error {
	if c.store == nil {
		return nil
	}
	sources, err := c.store.ListCatalogSources(ctx)
	if err != nil {
		return err
	}
	merged := make(map[string]spi.CatalogAppDetail)
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		apps, scanErr := scanExternalCatalogDir(filepath.Join(c.catalogsDir, src.ID))
		if scanErr != nil {
			continue
		}
		for _, a := range apps {
			merged[a.ID] = a
		}
	}
	c.mu.Lock()
	c.external = merged
	c.mu.Unlock()
	return nil
}

// scanExternalCatalogDir supports `<repo>/apps/<id>/` or `<repo>/<id>/` with manifest.json or compose files.
func scanExternalCatalogDir(repoDir string) ([]spi.CatalogAppDetail, error) {
	searchRoot := filepath.Join(repoDir, "apps")
	if info, err := os.Stat(searchRoot); err != nil || !info.IsDir() {
		searchRoot = repoDir
	}
	entries, err := os.ReadDir(searchRoot)
	if err != nil {
		return nil, err
	}

	var out []spi.CatalogAppDetail
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		appDir := filepath.Join(searchRoot, entry.Name())
		composeBytes := readFirstExisting(appDir, "compose.template.yaml", "compose.yaml", "docker-compose.yml")
		if len(composeBytes) == 0 {
			continue
		}

		manifestBytes, mErr := os.ReadFile(filepath.Join(appDir, "manifest.json"))
		if mErr == nil {
			var m appManifest
			if json.Unmarshal(manifestBytes, &m) == nil && m.ID != "" {
				out = append(out, spi.CatalogAppDetail{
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
				})
				continue
			}
		}

		// Compatibility adapter: parse raw docker-compose.yml directly when manifest.json is absent.
		if parsed, pErr := ParseComposeYAML(entry.Name(), string(composeBytes)); pErr == nil {
			parsed.Tagline = "External Git catalog stack"
			out = append(out, parsed)
		}
	}
	return out, nil
}

func readFirstExisting(dir string, names ...string) []byte {
	for _, n := range names {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			return b
		}
	}
	return nil
}

func slugifyCatalogID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
