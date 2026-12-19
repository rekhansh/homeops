// Package backups coordinates scheduled and on-demand app backups, pre-snapshot DB hooks, and restores.
package backups

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// SaveTargetRequest creates or updates a backup destination and initializes its repository.
type SaveTargetRequest struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ProviderID      string `json:"providerId,omitempty"`
	Kind            string `json:"kind"` // local-disk | s3 | b2 | sftp
	Repository      string `json:"repository,omitempty"`
	Path            string `json:"path,omitempty"`
	Bucket          string `json:"bucket,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	Host            string `json:"host,omitempty"`
	User            string `json:"user,omitempty"`
	IntervalHours   int    `json:"intervalHours,omitempty"`
	Enabled         bool   `json:"enabled"`
	ResticPassword  string `json:"resticPassword,omitempty"`
	AccessKeyID     string `json:"accessKeyId,omitempty"`
	SecretAccessKey string `json:"secretAccessKey,omitempty"`
	SkipInit        bool   `json:"skipInit,omitempty"`
}

// RestoreRequest restores an app snapshot to its original or a new machine directory.
type RestoreRequest struct {
	AppID      string `json:"appId"`
	TargetID   string `json:"targetId,omitempty"`
	SnapshotID string `json:"snapshotId"`
	DestPath   string `json:"destPath,omitempty"`
}

// Manager orchestrates backup targets, pre-snapshot hooks, snapshots, schedules, and restores.
type Manager struct {
	mu       sync.Mutex
	platform *platform.Adapter
	store    store.Store
	secrets  spi.SecretStore
	provider spi.BackupProvider
	runtime  spi.RuntimeProvider
	catalog  spi.CatalogSource
	bus      *events.Bus
}

// NewManager constructs a backup Manager.
func NewManager(
	plat *platform.Adapter,
	st store.Store,
	sec spi.SecretStore,
	prov spi.BackupProvider,
	rt spi.RuntimeProvider,
	cat spi.CatalogSource,
	bus *events.Bus,
) *Manager {
	return &Manager{
		platform: plat,
		store:    st,
		secrets:  sec,
		provider: prov,
		runtime:  rt,
		catalog:  cat,
		bus:      bus,
	}
}

// SaveTarget persists a backup target, encrypts credentials in SecretStore, and initializes the repo.
func (m *Manager) SaveTarget(ctx context.Context, req SaveTargetRequest) (store.BackupTarget, error) {
	if m.provider == nil {
		return store.BackupTarget{}, fmt.Errorf("no BackupProvider configured")
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = slugify(req.Name)
	}
	if id == "" {
		return store.BackupTarget{}, fmt.Errorf("target id or name is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = id
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "local-disk"
	}
	providerID := strings.TrimSpace(req.ProviderID)
	if providerID == "" {
		providerID = m.provider.Meta().ID
	}

	target := store.BackupTarget{
		ID:            id,
		Name:          name,
		ProviderID:    providerID,
		Kind:          kind,
		Repository:    strings.TrimSpace(req.Repository),
		Path:          strings.TrimSpace(req.Path),
		Bucket:        strings.TrimSpace(req.Bucket),
		Endpoint:      strings.TrimSpace(req.Endpoint),
		Host:          strings.TrimSpace(req.Host),
		User:          strings.TrimSpace(req.User),
		IntervalHours: req.IntervalHours,
		Enabled:       req.Enabled,
	}

	if m.secrets != nil {
		for field, val := range map[string]string{
			"resticPassword":  req.ResticPassword,
			"accessKeyId":     req.AccessKeyID,
			"secretAccessKey": req.SecretAccessKey,
		} {
			if strings.TrimSpace(val) != "" {
				if err := m.secrets.Set(ctx, targetSecretKey(id, field), strings.TrimSpace(val)); err != nil {
					return store.BackupTarget{}, fmt.Errorf("store %s secret: %w", field, err)
				}
			}
		}
	}

	cfgMap := targetToConfigMap(target)
	if !req.SkipInit {
		if err := m.provider.Configure(ctx, cfgMap, m.secrets); err != nil {
			return store.BackupTarget{}, err
		}
		if err := m.provider.InitRepo(ctx, cfgMap); err != nil {
			return store.BackupTarget{}, err
		}
	}

	if err := m.store.SaveBackupTarget(ctx, target); err != nil {
		return store.BackupTarget{}, err
	}
	return target, nil
}

// SnapshotApp executes pre-snapshot DB hooks and takes a snapshot of appID onto targetID.
func (m *Manager) SnapshotApp(ctx context.Context, appID, targetID string) (store.BackupSnapshotRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.provider == nil {
		return store.BackupSnapshotRecord{}, fmt.Errorf("no BackupProvider configured")
	}
	app, err := m.store.GetApp(ctx, strings.TrimSpace(appID))
	if err != nil {
		return store.BackupSnapshotRecord{}, err
	}
	target, err := m.resolveTarget(ctx, targetID)
	if err != nil {
		return store.BackupSnapshotRecord{}, err
	}

	m.publish(events.Event{
		Type:    "backup.started",
		AppID:   app.ID,
		Step:    "hooks",
		Status:  "in_progress",
		Message: fmt.Sprintf("Preparing backup snapshot for %s onto %s", app.ID, target.Name),
	})

	if err := m.runPreHooks(ctx, app); err != nil {
		m.recordTargetResult(ctx, target, "failed", err.Error())
		m.publish(events.Event{
			Type:    "backup.failed",
			AppID:   app.ID,
			Step:    "hooks",
			Status:  "failed",
			Message: err.Error(),
		})
		return store.BackupSnapshotRecord{}, err
	}

	if err := m.provider.Configure(ctx, targetToConfigMap(target), m.secrets); err != nil {
		m.recordTargetResult(ctx, target, "failed", err.Error())
		return store.BackupSnapshotRecord{}, err
	}

	snapPath := app.WorkingDir
	if snapPath == "" {
		return store.BackupSnapshotRecord{}, fmt.Errorf("app %q has no workingDir to snapshot", app.ID)
	}

	info, err := m.provider.Snapshot(ctx, app.ID, []string{snapPath})
	if err != nil {
		m.recordTargetResult(ctx, target, "failed", err.Error())
		m.publish(events.Event{
			Type:    "backup.failed",
			AppID:   app.ID,
			Step:    "snapshot",
			Status:  "failed",
			Message: fmt.Sprintf("Backup snapshot failed for %s: %v", app.ID, err),
		})
		return store.BackupSnapshotRecord{}, err
	}

	rec := store.BackupSnapshotRecord{
		ID:        info.ID,
		AppID:     app.ID,
		TargetID:  target.ID,
		SizeBytes: info.SizeBytes,
		CreatedAt: info.CreatedAt,
	}
	if err := m.store.SaveBackupSnapshot(ctx, rec); err != nil {
		return store.BackupSnapshotRecord{}, err
	}
	m.recordTargetResult(ctx, target, "ok", "")
	m.publish(events.Event{
		Type:    "backup.completed",
		AppID:   app.ID,
		Step:    "completed",
		Status:  "completed",
		Message: fmt.Sprintf("Snapshot %s saved for %s (%d bytes)", rec.ID, app.ID, rec.SizeBytes),
	})
	return rec, nil
}

// ListSnapshots returns recorded snapshots merged with live BackupProvider snapshots when available.
func (m *Manager) ListSnapshots(ctx context.Context, appID, targetID string) ([]store.BackupSnapshotRecord, error) {
	stored, err := m.store.ListBackupSnapshots(ctx, strings.TrimSpace(appID))
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(stored))
	for _, s := range stored {
		seen[s.ID] = true
	}

	if m.provider != nil {
		if target, terr := m.resolveTarget(ctx, targetID); terr == nil {
			if m.provider.Configure(ctx, targetToConfigMap(target), m.secrets) == nil {
				if live, lerr := m.provider.ListSnapshots(ctx, strings.TrimSpace(appID)); lerr == nil {
					for _, s := range live {
						if !seen[s.ID] {
							seen[s.ID] = true
							stored = append(stored, store.BackupSnapshotRecord{
								ID:        s.ID,
								AppID:     s.AppID,
								TargetID:  target.ID,
								SizeBytes: s.SizeBytes,
								CreatedAt: s.CreatedAt,
							})
						}
					}
				}
			}
		}
	}
	return stored, nil
}

// RestoreApp restores a snapshot to an existing app directory or a fresh destination path.
func (m *Manager) RestoreApp(ctx context.Context, req RestoreRequest) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.provider == nil {
		return nil, fmt.Errorf("no BackupProvider configured")
	}
	snapID := strings.TrimSpace(req.SnapshotID)
	appID := strings.TrimSpace(req.AppID)
	if snapID == "" || appID == "" {
		return nil, fmt.Errorf("appId and snapshotId are required")
	}

	target, err := m.resolveTarget(ctx, req.TargetID)
	if err != nil {
		return nil, err
	}
	if err := m.provider.Configure(ctx, targetToConfigMap(target), m.secrets); err != nil {
		return nil, err
	}

	existingApp, appErr := m.store.GetApp(ctx, appID)
	destPath := strings.TrimSpace(req.DestPath)
	if destPath == "" {
		if appErr == nil && existingApp.WorkingDir != "" {
			destPath = existingApp.WorkingDir
		} else {
			dataRoot := ""
			if cfg, cerr := m.store.GetNodeConfig(ctx); cerr == nil && cfg.DataRoot != "" {
				dataRoot = cfg.DataRoot
			} else if m.platform != nil {
				if dirs, derr := m.platform.DefaultDirs(); derr == nil {
					dataRoot = dirs.DataRoot
				}
			}
			if dataRoot == "" {
				return nil, fmt.Errorf("destPath is required when node dataRoot is unset")
			}
			destPath = filepath.Join(dataRoot, "apps", appID)
		}
	}

	if appErr == nil && m.runtime != nil {
		_ = m.runtime.Down(ctx, appID)
	}

	if err := m.provider.Restore(ctx, snapID, destPath); err != nil {
		m.publish(events.Event{
			Type:    "backup.failed",
			AppID:   appID,
			Step:    "restore",
			Status:  "failed",
			Message: fmt.Sprintf("Restore %s failed for %s: %v", snapID, appID, err),
		})
		return nil, err
	}

	restarted := false
	composePath := filepath.Join(destPath, "compose.yaml")
	if composeBytes, statErr := os.ReadFile(composePath); statErr == nil && m.runtime != nil && appErr == nil {
		if upErr := m.runtime.Up(ctx, spi.StackSpec{
			AppID:      appID,
			WorkingDir: destPath,
			ComposeYML: string(composeBytes),
			Env:        existingApp.Env,
		}); upErr == nil {
			restarted = true
			existingApp.Status = "running"
			existingApp.LastError = ""
			_ = m.store.SaveApp(ctx, existingApp)
		}
	}

	m.publish(events.Event{
		Type:    "backup.restored",
		AppID:   appID,
		Step:    "restored",
		Status:  "completed",
		Message: fmt.Sprintf("Restored snapshot %s to %s", snapID, destPath),
	})

	return map[string]any{
		"restored":   true,
		"appId":      appID,
		"snapshotId": snapID,
		"targetId":   target.ID,
		"destPath":   destPath,
		"restarted":  restarted,
	}, nil
}

// RunDueSchedules evaluates enabled targets with intervalHours > 0 and snapshots apps when due.
func (m *Manager) RunDueSchedules(ctx context.Context) int {
	targets, err := m.store.ListBackupTargets(ctx)
	if err != nil {
		return 0
	}
	apps, err := m.store.ListApps(ctx)
	if err != nil || len(apps) == 0 {
		return 0
	}

	ran := 0
	now := time.Now().UTC()
	for _, t := range targets {
		if !t.Enabled || t.IntervalHours <= 0 {
			continue
		}
		if !t.LastRunAt.IsZero() && now.Sub(t.LastRunAt) < time.Duration(t.IntervalHours)*time.Hour {
			continue
		}
		for _, a := range apps {
			if _, err := m.SnapshotApp(ctx, a.ID, t.ID); err == nil {
				ran++
			}
		}
	}
	return ran
}

// StartScheduler runs RunDueSchedules periodically until ctx is cancelled.
func (m *Manager) StartScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.RunDueSchedules(ctx)
			}
		}
	}()
}

func (m *Manager) runPreHooks(ctx context.Context, app store.AppRecord) error {
	if m.catalog == nil || m.runtime == nil || app.CatalogID == "" {
		return nil
	}
	detail, err := m.catalog.GetApp(ctx, app.CatalogID, "")
	if err != nil || len(detail.BackupHooks) == 0 {
		return nil
	}
	if !strings.EqualFold(app.Status, "running") {
		return nil
	}
	for _, hook := range detail.BackupHooks {
		if len(hook.Command) == 0 {
			continue
		}
		svc := hook.Service
		if svc == "" {
			svc = app.ID
		}
		if _, err := m.runtime.Exec(ctx, app.ID, svc, hook.Command); err != nil {
			return fmt.Errorf("pre-snapshot hook (%s): %w", svc, err)
		}
	}
	return nil
}

func (m *Manager) resolveTarget(ctx context.Context, targetID string) (store.BackupTarget, error) {
	targets, err := m.store.ListBackupTargets(ctx)
	if err != nil {
		return store.BackupTarget{}, err
	}
	id := strings.TrimSpace(targetID)
	if id == "" {
		for _, t := range targets {
			if t.Enabled {
				return t, nil
			}
		}
		if len(targets) > 0 {
			return targets[0], nil
		}
		return store.BackupTarget{}, fmt.Errorf("no backup target configured")
	}
	for _, t := range targets {
		if t.ID == id {
			return t, nil
		}
	}
	return store.BackupTarget{}, store.ErrNotFound
}

func (m *Manager) recordTargetResult(ctx context.Context, target store.BackupTarget, status, lastErr string) {
	target.LastRunAt = time.Now().UTC()
	target.LastStatus = status
	target.LastError = lastErr
	_ = m.store.SaveBackupTarget(ctx, target)
}

func (m *Manager) publish(ev events.Event) {
	if m.bus != nil {
		m.bus.Publish(ev)
	}
}

func targetSecretKey(targetID, field string) string {
	return fmt.Sprintf("backup.target.%s.%s", targetID, field)
}

func targetToConfigMap(t store.BackupTarget) map[string]any {
	return map[string]any{
		"targetKind":         t.Kind,
		"repository":         t.Repository,
		"path":               t.Path,
		"bucket":             t.Bucket,
		"endpoint":           t.Endpoint,
		"host":               t.Host,
		"user":               t.User,
		"resticPasswordRef":  targetSecretKey(t.ID, "resticPassword"),
		"accessKeyIdRef":     targetSecretKey(t.ID, "accessKeyId"),
		"secretAccessKeyRef": targetSecretKey(t.ID, "secretAccessKey"),
	}
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
