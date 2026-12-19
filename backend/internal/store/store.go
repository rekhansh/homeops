// Package store persists control-plane state (node config, provider settings, app records).
// Phase 1 extends JSONStore with app lifecycle records and auth credentials while preserving
// a Store interface that can later swap in SQLite.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("record not found")

// RoutingDefaults stores node-wide default access mode and preferred provider IDs.
type RoutingDefaults struct {
	DefaultAccessMode string `json:"defaultAccessMode,omitempty"`
	RemoteAccessID    string `json:"remoteAccessId,omitempty"`
	DNSProviderID     string `json:"dnsProviderId,omitempty"`
	IngressID         string `json:"ingressId,omitempty"`
	PrivateCertID     string `json:"privateCertId,omitempty"`
	PublicCertID      string `json:"publicCertId,omitempty"`
	DefaultBaseDomain string `json:"defaultBaseDomain,omitempty"`
	DefaultRouteStyle string `json:"defaultRouteStyle,omitempty"` // subdomain | path | direct_port
	PublicIP          string `json:"publicIp,omitempty"`
}

// NodeConfig captures persisted node identity and storage root choices.
type NodeConfig struct {
	Initialized bool            `json:"initialized"`
	NodeName    string          `json:"nodeName"`
	DataRoot    string          `json:"dataRoot"`
	ConfigDir   string          `json:"configDir"`
	StateDir    string          `json:"stateDir"`
	Routing     RoutingDefaults `json:"routing,omitempty"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// ProviderConfig stores non-secret configuration for a registered provider.
type ProviderConfig struct {
	Category string         `json:"category"`
	ID       string         `json:"id"`
	Enabled  bool           `json:"enabled"`
	Settings map[string]any `json:"settings,omitempty"`
}

// AppRecord persists deployed workload metadata and rollback snapshots.
type AppRecord struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	SourceType      string            `json:"sourceType,omitempty"`
	CatalogID       string            `json:"catalogId,omitempty"`
	Version         string            `json:"version"`
	AccessMode        string            `json:"accessMode"`
	Subdomain         string            `json:"subdomain,omitempty"`
	PathPrefix        string            `json:"pathPrefix,omitempty"`
	BaseDomain        string            `json:"baseDomain,omitempty"`
	DNSProviderID     string            `json:"dnsProviderId,omitempty"`
	CertProviderID    string            `json:"certProviderId,omitempty"`
	IngressProviderID string            `json:"ingressProviderId,omitempty"`
	HostPort          int               `json:"hostPort,omitempty"`
	URL             string            `json:"url,omitempty"`
	WorkingDir      string            `json:"workingDir"`
	ComposeYML      string            `json:"composeYml"`
	PreviousCompose string            `json:"previousCompose,omitempty"`
	CustomCompose       bool              `json:"customCompose,omitempty"`
	SupportsPathRouting *bool             `json:"supportsPathRouting,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	Status          string            `json:"status"`
	LastError       string            `json:"lastError,omitempty"`
	CreatedAt       time.Time         `json:"createdAt"`
	UpdatedAt       time.Time         `json:"updatedAt"`
}

// AuthState stores hashed admin credentials and paired device records.
type AuthState struct {
	AdminSaltB64 string         `json:"adminSalt,omitempty"`
	AdminHashB64 string         `json:"adminHash,omitempty"`
	Devices      []DeviceRecord `json:"devices,omitempty"`
}

// DeviceRecord tracks a paired client/mobile device token ID.
type DeviceRecord struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Scope      string    `json:"scope"`
	Platform   string    `json:"platform,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt,omitempty"`
}

// WidgetSourceSpec defines where a declarative dashboard widget fetches telemetry.
type WidgetSourceSpec struct {
	Kind          string `json:"kind"` // system_metric | app_runtime | http_json | prometheus
	URL           string `json:"url,omitempty"`
	AuthSecretRef string `json:"authSecretRef,omitempty"`
	Query         string `json:"query,omitempty"`
	AppID         string `json:"appId,omitempty"`
}

// WidgetFieldSpec maps a single metric/JSONPath field to a formatted widget readout.
type WidgetFieldSpec struct {
	Label    string `json:"label"`
	JSONPath string `json:"jsonPath,omitempty"`
	Metric   string `json:"metric,omitempty"`
	Format   string `json:"format,omitempty"` // number | percent | bytes | duration | text
	Unit     string `json:"unit,omitempty"`
}

// WidgetSpec defines a declarative dashboard widget persisted in control-plane state.
type WidgetSpec struct {
	ID                 string            `json:"id"`
	Title              string            `json:"title"`
	Type               string            `json:"type"` // stat_card | gauge_row | sparkline_chart | service_list | peer_list | action_bar
	Span               string            `json:"span,omitempty"`
	Order              int               `json:"order"`
	Enabled            bool              `json:"enabled"`
	RefreshIntervalSec int               `json:"refreshIntervalSec,omitempty"`
	Source             WidgetSourceSpec  `json:"source"`
	Fields             []WidgetFieldSpec `json:"fields,omitempty"`
}

// BackupTarget configures a Restic/backup destination and optional interval schedule.
type BackupTarget struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	ProviderID    string    `json:"providerId"`
	Kind          string    `json:"kind"` // local-disk | s3 | b2 | sftp
	Repository    string    `json:"repository,omitempty"`
	Path          string    `json:"path,omitempty"`
	Bucket        string    `json:"bucket,omitempty"`
	Endpoint      string    `json:"endpoint,omitempty"`
	Host          string    `json:"host,omitempty"`
	User          string    `json:"user,omitempty"`
	IntervalHours int       `json:"intervalHours,omitempty"`
	Enabled       bool      `json:"enabled"`
	LastRunAt     time.Time `json:"lastRunAt,omitempty"`
	LastStatus    string    `json:"lastStatus,omitempty"`
	LastError     string    `json:"lastError,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// BackupSnapshotRecord tracks snapshots created by HomeOps across targets and apps.
type BackupSnapshotRecord struct {
	ID        string    `json:"id"`
	AppID     string    `json:"appId"`
	TargetID  string    `json:"targetId"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
}

// ExternalCatalogSource configures a community or private Git repository catalog.
type ExternalCatalogSource struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	Branch       string    `json:"branch,omitempty"`
	Enabled      bool      `json:"enabled"`
	AppCount     int       `json:"appCount,omitempty"`
	LastError    string    `json:"lastError,omitempty"`
	LastSyncedAt time.Time `json:"lastSyncedAt,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// ExternalPlugin configures a Tier 3 out-of-process plugin or EventBus webhook subscriber.
type ExternalPlugin struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"` // webhook | process
	URL        string    `json:"url,omitempty"`
	Command    string    `json:"command,omitempty"`
	Args       []string  `json:"args,omitempty"`
	Events     []string  `json:"events,omitempty"`
	Enabled    bool      `json:"enabled"`
	LastStatus string    `json:"lastStatus,omitempty"`
	LastError  string    `json:"lastError,omitempty"`
	LastPingAt time.Time `json:"lastPingAt,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// SystemLogEntry records a persistent system diagnostic or audit log entry.
type SystemLogEntry struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // system | audit
	Level     string    `json:"level"` // info | warn | error
	Source    string    `json:"source"` // orchestrator | api | runtime | backup | ai | auth
	Action    string    `json:"action,omitempty"`
	AppID     string    `json:"appId,omitempty"`
	Actor     string    `json:"actor,omitempty"`
	Message   string    `json:"message"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store defines the control-plane persistence boundary.
type Store interface {
	GetNodeConfig(ctx context.Context) (NodeConfig, error)
	SaveNodeConfig(ctx context.Context, cfg NodeConfig) error
	UpsertProviderConfig(ctx context.Context, cfg ProviderConfig) error
	ListProviderConfigs(ctx context.Context) ([]ProviderConfig, error)
	SaveApp(ctx context.Context, app AppRecord) error
	GetApp(ctx context.Context, appID string) (AppRecord, error)
	ListApps(ctx context.Context) ([]AppRecord, error)
	DeleteApp(ctx context.Context, appID string) error
	GetAuthState(ctx context.Context) (AuthState, error)
	SaveAuthState(ctx context.Context, auth AuthState) error
	ListWidgets(ctx context.Context) ([]WidgetSpec, error)
	SaveWidget(ctx context.Context, widget WidgetSpec) error
	DeleteWidget(ctx context.Context, widgetID string) error
	ListBackupTargets(ctx context.Context) ([]BackupTarget, error)
	SaveBackupTarget(ctx context.Context, target BackupTarget) error
	DeleteBackupTarget(ctx context.Context, targetID string) error
	SaveBackupSnapshot(ctx context.Context, snap BackupSnapshotRecord) error
	ListBackupSnapshots(ctx context.Context, appID string) ([]BackupSnapshotRecord, error)
	ListCatalogSources(ctx context.Context) ([]ExternalCatalogSource, error)
	SaveCatalogSource(ctx context.Context, src ExternalCatalogSource) error
	DeleteCatalogSource(ctx context.Context, id string) error
	ListPlugins(ctx context.Context) ([]ExternalPlugin, error)
	SavePlugin(ctx context.Context, plug ExternalPlugin) error
	DeletePlugin(ctx context.Context, id string) error
	AppendLog(ctx context.Context, entry SystemLogEntry) error
	ListLogs(ctx context.Context, kind, level, appID string, limit int) ([]SystemLogEntry, error)
	ClearLogs(ctx context.Context, kind string) error
	Close() error
}

type stateDoc struct {
	Version         int                              `json:"version"`
	Node            NodeConfig                       `json:"node"`
	Auth            AuthState                        `json:"auth"`
	Providers       map[string]ProviderConfig        `json:"providers"`
	Apps            map[string]AppRecord             `json:"apps"`
	Widgets         map[string]WidgetSpec            `json:"widgets,omitempty"`
	BackupTargets   map[string]BackupTarget          `json:"backupTargets,omitempty"`
	BackupSnapshots []BackupSnapshotRecord           `json:"backupSnapshots,omitempty"`
	CatalogSources  map[string]ExternalCatalogSource `json:"catalogSources,omitempty"`
	Plugins         map[string]ExternalPlugin        `json:"plugins,omitempty"`
	Logs            []SystemLogEntry                 `json:"logs,omitempty"`
}

// JSONStore persists control-plane state atomically to a local JSON file.
type JSONStore struct {
	mu       sync.RWMutex
	filePath string
	doc      stateDoc
}

// OpenJSON opens or initializes a JSONStore at filePath.
func OpenJSON(filePath string) (*JSONStore, error) {
	s := &JSONStore{
		filePath: filePath,
		doc: stateDoc{
			Version:        1,
			Providers:      make(map[string]ProviderConfig),
			Apps:           make(map[string]AppRecord),
			Widgets:        make(map[string]WidgetSpec),
			BackupTargets:  make(map[string]BackupTarget),
			CatalogSources: make(map[string]ExternalCatalogSource),
			Plugins:        make(map[string]ExternalPlugin),
		},
	}
	raw, err := os.ReadFile(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state file: %w", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.doc); err != nil {
			return nil, fmt.Errorf("parse state file: %w", err)
		}
		if s.doc.Providers == nil {
			s.doc.Providers = make(map[string]ProviderConfig)
		}
		if s.doc.Apps == nil {
			s.doc.Apps = make(map[string]AppRecord)
		}
		if s.doc.Widgets == nil {
			s.doc.Widgets = make(map[string]WidgetSpec)
		}
		if s.doc.BackupTargets == nil {
			s.doc.BackupTargets = make(map[string]BackupTarget)
		}
		if s.doc.CatalogSources == nil {
			s.doc.CatalogSources = make(map[string]ExternalCatalogSource)
		}
		if s.doc.Plugins == nil {
			s.doc.Plugins = make(map[string]ExternalPlugin)
		}
	}
	return s, nil
}

// GetNodeConfig returns the persisted node configuration.
func (s *JSONStore) GetNodeConfig(_ context.Context) (NodeConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.doc.Node, nil
}

// SaveNodeConfig persists updated node configuration atomically.
func (s *JSONStore) SaveNodeConfig(_ context.Context, cfg NodeConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg.UpdatedAt = time.Now().UTC()
	s.doc.Node = cfg
	return s.persistLocked()
}

// UpsertProviderConfig creates or updates a provider's non-secret configuration.
func (s *JSONStore) UpsertProviderConfig(_ context.Context, cfg ProviderConfig) error {
	if cfg.Category == "" || cfg.ID == "" {
		return fmt.Errorf("provider category and id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doc.Providers[cfg.Category+"/"+cfg.ID] = cfg
	return s.persistLocked()
}

// ListProviderConfigs returns all persisted provider configurations.
func (s *JSONStore) ListProviderConfigs(_ context.Context) ([]ProviderConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ProviderConfig, 0, len(s.doc.Providers))
	for _, p := range s.doc.Providers {
		out = append(out, p)
	}
	return out, nil
}

// SaveApp creates or updates an AppRecord.
func (s *JSONStore) SaveApp(_ context.Context, app AppRecord) error {
	if app.ID == "" {
		return fmt.Errorf("app id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if app.CreatedAt.IsZero() {
		if prev, ok := s.doc.Apps[app.ID]; ok {
			app.CreatedAt = prev.CreatedAt
		} else {
			app.CreatedAt = now
		}
	}
	app.UpdatedAt = now
	s.doc.Apps[app.ID] = app
	return s.persistLocked()
}

// GetApp retrieves an AppRecord by ID.
func (s *JSONStore) GetApp(_ context.Context, appID string) (AppRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	app, ok := s.doc.Apps[appID]
	if !ok {
		return AppRecord{}, ErrNotFound
	}
	return app, nil
}

// ListApps returns all persisted AppRecords sorted by ID.
func (s *JSONStore) ListApps(_ context.Context) ([]AppRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AppRecord, 0, len(s.doc.Apps))
	for _, app := range s.doc.Apps {
		out = append(out, app)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// DeleteApp removes an AppRecord by ID.
func (s *JSONStore) DeleteApp(_ context.Context, appID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.Apps[appID]; !ok {
		return ErrNotFound
	}
	delete(s.doc.Apps, appID)
	return s.persistLocked()
}

// GetAuthState returns persisted authentication credentials and paired devices.
func (s *JSONStore) GetAuthState(_ context.Context) (AuthState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.doc.Auth, nil
}

// SaveAuthState persists updated authentication state.
func (s *JSONStore) SaveAuthState(_ context.Context, auth AuthState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doc.Auth = auth
	return s.persistLocked()
}

// ListWidgets returns all persisted declarative widget specs sorted by order then ID.
func (s *JSONStore) ListWidgets(_ context.Context) ([]WidgetSpec, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]WidgetSpec, 0, len(s.doc.Widgets))
	for _, w := range s.doc.Widgets {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// SaveWidget creates or updates a declarative widget spec.
func (s *JSONStore) SaveWidget(_ context.Context, widget WidgetSpec) error {
	if widget.ID == "" {
		return fmt.Errorf("widget id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.Widgets == nil {
		s.doc.Widgets = make(map[string]WidgetSpec)
	}
	s.doc.Widgets[widget.ID] = widget
	return s.persistLocked()
}

// DeleteWidget removes a persisted widget spec by ID.
func (s *JSONStore) DeleteWidget(_ context.Context, widgetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.Widgets[widgetID]; !ok {
		return ErrNotFound
	}
	delete(s.doc.Widgets, widgetID)
	return s.persistLocked()
}

// ListBackupTargets returns all configured backup targets sorted by ID.
func (s *JSONStore) ListBackupTargets(_ context.Context) ([]BackupTarget, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]BackupTarget, 0, len(s.doc.BackupTargets))
	for _, t := range s.doc.BackupTargets {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SaveBackupTarget creates or updates a backup target.
func (s *JSONStore) SaveBackupTarget(_ context.Context, target BackupTarget) error {
	if target.ID == "" {
		return fmt.Errorf("backup target id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.BackupTargets == nil {
		s.doc.BackupTargets = make(map[string]BackupTarget)
	}
	if target.CreatedAt.IsZero() {
		if prev, ok := s.doc.BackupTargets[target.ID]; ok && !prev.CreatedAt.IsZero() {
			target.CreatedAt = prev.CreatedAt
		} else {
			target.CreatedAt = time.Now().UTC()
		}
	}
	s.doc.BackupTargets[target.ID] = target
	return s.persistLocked()
}

// DeleteBackupTarget removes a backup target by ID.
func (s *JSONStore) DeleteBackupTarget(_ context.Context, targetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.BackupTargets[targetID]; !ok {
		return ErrNotFound
	}
	delete(s.doc.BackupTargets, targetID)
	return s.persistLocked()
}

// SaveBackupSnapshot records a backup snapshot metadata entry.
func (s *JSONStore) SaveBackupSnapshot(_ context.Context, snap BackupSnapshotRecord) error {
	if snap.ID == "" {
		return fmt.Errorf("snapshot id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if snap.CreatedAt.IsZero() {
		snap.CreatedAt = time.Now().UTC()
	}
	s.doc.BackupSnapshots = append(s.doc.BackupSnapshots, snap)
	return s.persistLocked()
}

// ListBackupSnapshots returns recorded snapshots filtered by appID (or all if empty), newest first.
func (s *JSONStore) ListBackupSnapshots(_ context.Context, appID string) ([]BackupSnapshotRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []BackupSnapshotRecord
	for _, snap := range s.doc.BackupSnapshots {
		if appID == "" || snap.AppID == appID {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// ListCatalogSources returns persisted external Git catalog sources sorted by ID.
func (s *JSONStore) ListCatalogSources(_ context.Context) ([]ExternalCatalogSource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ExternalCatalogSource, 0, len(s.doc.CatalogSources))
	for _, src := range s.doc.CatalogSources {
		out = append(out, src)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SaveCatalogSource creates or updates an external Git catalog source.
func (s *JSONStore) SaveCatalogSource(_ context.Context, src ExternalCatalogSource) error {
	if src.ID == "" {
		return fmt.Errorf("catalog source id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.CatalogSources == nil {
		s.doc.CatalogSources = make(map[string]ExternalCatalogSource)
	}
	if src.CreatedAt.IsZero() {
		if prev, ok := s.doc.CatalogSources[src.ID]; ok && !prev.CreatedAt.IsZero() {
			src.CreatedAt = prev.CreatedAt
		} else {
			src.CreatedAt = time.Now().UTC()
		}
	}
	s.doc.CatalogSources[src.ID] = src
	return s.persistLocked()
}

// DeleteCatalogSource removes an external Git catalog source by ID.
func (s *JSONStore) DeleteCatalogSource(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.CatalogSources[id]; !ok {
		return ErrNotFound
	}
	delete(s.doc.CatalogSources, id)
	return s.persistLocked()
}

// ListPlugins returns persisted Tier 3 external plugins/webhooks sorted by ID.
func (s *JSONStore) ListPlugins(_ context.Context) ([]ExternalPlugin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ExternalPlugin, 0, len(s.doc.Plugins))
	for _, p := range s.doc.Plugins {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SavePlugin creates or updates a Tier 3 external plugin or webhook subscription.
func (s *JSONStore) SavePlugin(_ context.Context, plug ExternalPlugin) error {
	if plug.ID == "" {
		return fmt.Errorf("plugin id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.Plugins == nil {
		s.doc.Plugins = make(map[string]ExternalPlugin)
	}
	if plug.CreatedAt.IsZero() {
		if prev, ok := s.doc.Plugins[plug.ID]; ok && !prev.CreatedAt.IsZero() {
			plug.CreatedAt = prev.CreatedAt
		} else {
			plug.CreatedAt = time.Now().UTC()
		}
	}
	s.doc.Plugins[plug.ID] = plug
	return s.persistLocked()
}

// DeletePlugin removes a Tier 3 plugin by ID.
func (s *JSONStore) DeletePlugin(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.Plugins[id]; !ok {
		return ErrNotFound
	}
	delete(s.doc.Plugins, id)
	return s.persistLocked()
}

const maxPersistedLogs = 500

// AppendLog persists a system or audit log entry, keeping at most maxPersistedLogs recent entries.
func (s *JSONStore) AppendLog(_ context.Context, entry SystemLogEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("log-%d", entry.CreatedAt.UnixNano())
	}
	if entry.Kind == "" {
		entry.Kind = "system"
	}
	if entry.Level == "" {
		entry.Level = "info"
	}
	s.doc.Logs = append(s.doc.Logs, entry)
	if len(s.doc.Logs) > maxPersistedLogs {
		s.doc.Logs = append([]SystemLogEntry(nil), s.doc.Logs[len(s.doc.Logs)-maxPersistedLogs:]...)
	}
	return s.persistLocked()
}

// ListLogs returns persisted system/audit log entries newest-first, filtered by kind, level, and appID.
func (s *JSONStore) ListLogs(_ context.Context, kind, level, appID string, limit int) ([]SystemLogEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > maxPersistedLogs {
		limit = 200
	}
	kind = strings.TrimSpace(strings.ToLower(kind))
	level = strings.TrimSpace(strings.ToLower(level))
	appID = strings.TrimSpace(appID)

	out := make([]SystemLogEntry, 0, min(limit, len(s.doc.Logs)))
	for i := len(s.doc.Logs) - 1; i >= 0; i-- {
		e := s.doc.Logs[i]
		if kind != "" && strings.ToLower(e.Kind) != kind {
			continue
		}
		if level != "" && strings.ToLower(e.Level) != level {
			continue
		}
		if appID != "" && e.AppID != appID {
			continue
		}
		out = append(out, e)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ClearLogs clears persisted log entries (all if kind is empty, or only matching kind).
func (s *JSONStore) ClearLogs(_ context.Context, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kind = strings.TrimSpace(strings.ToLower(kind))
	if kind == "" {
		s.doc.Logs = nil
		return s.persistLocked()
	}
	filtered := make([]SystemLogEntry, 0, len(s.doc.Logs))
	for _, e := range s.doc.Logs {
		if strings.ToLower(e.Kind) != kind {
			filtered = append(filtered, e)
		}
	}
	s.doc.Logs = filtered
	return s.persistLocked()
}

// Close releases store resources.
func (s *JSONStore) Close() error { return nil }

func (s *JSONStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := os.Rename(tmp, s.filePath); err != nil {
		return fmt.Errorf("commit state: %w", err)
	}
	return nil
}
