// Package orchestrator coordinates Layer 4 providers to manage app lifecycles
// (deploy, start, stop, restart, update/rollback, and removal) while emitting live events.
package orchestrator

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/reconciler"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// SourceTypeHostPort identifies an app record that exposes a local process port on the host PC.
const SourceTypeHostPort = "host_port"

// DeployRequest describes a user request to deploy a catalog, custom Compose, or host-port app.
type DeployRequest struct {
	AppID             string            `json:"appId"`
	Name              string            `json:"name,omitempty"`
	SourceType        string            `json:"sourceType,omitempty"`
	CatalogID         string            `json:"catalogId,omitempty"`
	ComposeYAML       string            `json:"composeYaml,omitempty"`
	AccessMode        string            `json:"accessMode,omitempty"`
	Subdomain         string            `json:"subdomain,omitempty"`
	PathPrefix        string            `json:"pathPrefix,omitempty"`
	BaseDomain        string            `json:"baseDomain,omitempty"`
	DNSProviderID     string            `json:"dnsProviderId,omitempty"`
	CertProviderID    string            `json:"certProviderId,omitempty"`
	IngressProviderID string            `json:"ingressProviderId,omitempty"`
	HostPort          int               `json:"hostPort,omitempty"`
	EnableGPU         bool              `json:"enableGpu,omitempty"`
	Env               map[string]string `json:"env,omitempty"`
}

// PatchRequest updates an existing app's networking, environment, or Compose YAML configuration.
type PatchRequest struct {
	Name              *string           `json:"name,omitempty"`
	AccessMode        *string           `json:"accessMode,omitempty"`
	Subdomain         *string           `json:"subdomain,omitempty"`
	PathPrefix        *string           `json:"pathPrefix,omitempty"`
	BaseDomain        string            `json:"baseDomain,omitempty"`
	DNSProviderID     *string           `json:"dnsProviderId,omitempty"`
	CertProviderID    *string           `json:"certProviderId,omitempty"`
	IngressProviderID *string           `json:"ingressProviderId,omitempty"`
	HostPort          *int              `json:"hostPort,omitempty"`
	Env               map[string]string `json:"env,omitempty"`
	ComposeYAML       *string           `json:"composeYaml,omitempty"`
	ResetCompose      bool              `json:"resetCompose,omitempty"`
	CleanupOldDNS     *bool             `json:"cleanupOldDns,omitempty"`
}

// AppDetailView combines persisted state with live container status and stats.
type AppDetailView struct {
	Record store.AppRecord `json:"record"`
	Live   spi.AppStatus   `json:"live"`
	Stats  spi.AppStats    `json:"stats"`
}

// Manager orchestrates app deployments across Store, SecretStore, Catalog, Runtime, and Reconciler.
type Manager struct {
	platform   *platform.Adapter
	store      store.Store
	secrets    spi.SecretStore
	catalog    spi.CatalogSource
	runtime    spi.RuntimeProvider
	bus        *events.Bus
	reconciler *reconciler.Reconciler
}

// NewManager constructs an orchestrator Manager.
func NewManager(
	plat *platform.Adapter,
	st store.Store,
	sec spi.SecretStore,
	cat spi.CatalogSource,
	rt spi.RuntimeProvider,
	bus *events.Bus,
) *Manager {
	return &Manager{
		platform: plat,
		store:    st,
		secrets:  sec,
		catalog:  cat,
		runtime:  rt,
		bus:      bus,
	}
}

// SetReconciler attaches a Route/DNS Reconciler for automated Ingress, TLS, and DNS wiring.
func (m *Manager) SetReconciler(r *reconciler.Reconciler) {
	m.reconciler = r
}

func (m *Manager) parseComposeYAML(appID, rawYAML string) (spi.CatalogAppDetail, error) {
	parser, ok := m.catalog.(spi.ComposeParser)
	if !ok || m.catalog == nil {
		return spi.CatalogAppDetail{}, fmt.Errorf("active catalog provider does not support compose import")
	}
	return parser.ParseComposeYAML(appID, rawYAML)
}

// Deploy materializes stack files, generates required secrets, pulls images, starts containers, and reconciles routes.
func (m *Manager) Deploy(ctx context.Context, req DeployRequest) (store.AppRecord, error) {
	if strings.EqualFold(strings.TrimSpace(req.SourceType), SourceTypeHostPort) {
		return m.deployHostPort(ctx, req)
	}
	id := strings.TrimSpace(req.AppID)
	if id == "" {
		id = strings.TrimSpace(req.CatalogID)
	}
	if id == "" {
		return store.AppRecord{}, fmt.Errorf("appId or catalogId is required")
	}

	var detail spi.CatalogAppDetail
	var err error
	if strings.TrimSpace(req.ComposeYAML) != "" {
		detail, err = m.parseComposeYAML(id, req.ComposeYAML)
	} else {
		catID := strings.TrimSpace(req.CatalogID)
		if catID == "" {
			catID = id
		}
		detail, err = m.catalog.GetApp(ctx, catID, "")
	}
	if err != nil {
		return store.AppRecord{}, err
	}

	dataRoot, err := m.resolveDataRoot(ctx)
	if err != nil {
		return store.AppRecord{}, err
	}

	appDir := filepath.Join(dataRoot, "apps", id)
	appDataDir := filepath.Join(appDir, "data")
	if err := os.MkdirAll(appDataDir, 0o755); err != nil {
		return store.AppRecord{}, fmt.Errorf("create app data dir: %w", err)
	}

	env := make(map[string]string, len(req.Env)+2)
	for k, v := range req.Env {
		env[k] = v
	}
	env["APP_DATA_DIR"] = m.platform.TranslateHostPath(appDataDir)

	if err := m.applySchemaDefaultsAndSecrets(ctx, id, detail.ConfigSchema, env); err != nil {
		return store.AppRecord{}, err
	}

	accessMode := strings.TrimSpace(req.AccessMode)
	if accessMode == "" {
		if cfg, err := m.store.GetNodeConfig(ctx); err == nil && strings.TrimSpace(cfg.Routing.DefaultAccessMode) != "" {
			accessMode = strings.TrimSpace(cfg.Routing.DefaultAccessMode)
		} else {
			accessMode = string(spi.AccessLANOnly)
		}
	}
	hostPort := req.HostPort
	if hostPort <= 0 {
		if rawPort, ok := env["PORT"]; ok {
			if p, err := strconv.Atoi(rawPort); err == nil {
				hostPort = p
			}
		}
	}
	if hostPort <= 0 && detail.DefaultPort > 0 {
		hostPort = detail.DefaultPort
	}

	composeText := detail.ComposeTemplate
	if req.EnableGPU || (detail.Requirements != nil && detail.Requirements.GPU == "required") {
		composeText = injectGPUPreset(composeText, m.platform.DetectGPU(), detail.Requirements)
	}

	record := store.AppRecord{
		ID:                id,
		Name:              detail.Name,
		CatalogID:         detail.ID,
		Version:           detail.Version,
		AccessMode:        accessMode,
		Subdomain:         strings.TrimSpace(req.Subdomain),
		PathPrefix:        strings.TrimSpace(req.PathPrefix),
		BaseDomain:        strings.TrimSuffix(strings.TrimSpace(req.BaseDomain), "."),
		DNSProviderID:     strings.TrimSpace(req.DNSProviderID),
		CertProviderID:    strings.TrimSpace(req.CertProviderID),
		IngressProviderID: strings.TrimSpace(req.IngressProviderID),
		HostPort:          hostPort,
		WorkingDir:          appDir,
		ComposeYML:          composeText,
		SupportsPathRouting: detail.SupportsPathRouting,
		Env:                 env,
		Status:            "preparing",
	}

	m.emit(id, "preparing", "in_progress", "Preparing stack files and secrets")
	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}

	spec := spi.StackSpec{
		AppID:      id,
		WorkingDir: appDir,
		ComposeYML: composeText,
		Env:        env,
	}

	m.emit(id, "pulling", "in_progress", "Pulling container images")
	if err := m.runtime.Pull(ctx, spec); err != nil {
		return m.failDeploy(ctx, record, err)
	}

	m.emit(id, "starting", "in_progress", "Starting containers")
	if err := m.runtime.Up(ctx, spec); err != nil {
		return m.failDeploy(ctx, record, err)
	}

	m.emit(id, "verifying", "in_progress", "Verifying container health")
	status, err := m.verifyStartupStatus(ctx, id)
	if err != nil {
		return m.failDeploy(ctx, record, err)
	}
	if status.State == "error" || status.State == "stopped" {
		hint := m.recentContainerError(ctx, id)
		if hint != "" {
			return m.failDeploy(ctx, record, fmt.Errorf("container exited (%s): %s", status.State, hint))
		}
		return m.failDeploy(ctx, record, fmt.Errorf("container exited (%s)", status.State))
	}

	if m.reconciler != nil {
		m.emit(id, "networking", "in_progress", "Reconciling ingress, TLS, and DNS")
		res, recErr := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
			AppID:             id,
			Subdomain:         record.Subdomain,
			PathPrefix:        record.PathPrefix,
			BaseDomain:        record.BaseDomain,
			DNSProviderID:     record.DNSProviderID,
			CertProviderID:    record.CertProviderID,
			IngressProviderID: record.IngressProviderID,
			AccessMode:        spi.AccessMode(record.AccessMode),
			UpstreamPort:      record.HostPort,
		})
		if recErr != nil {
			return m.failDeploy(ctx, record, recErr)
		}
		record.URL = res.URL
	}

	record.Status = status.State
	if record.Status == "" {
		record.Status = "running"
	}
	record.LastError = ""
	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}
	m.emit(id, "running", "completed", "Application is running")
	return record, nil
}

// PatchApp updates subdomain, accessMode, provider overrides, hostPort, or env vars and reconciles runtime + routes.
func (m *Manager) PatchApp(ctx context.Context, appID string, req PatchRequest) (store.AppRecord, error) {
	record, err := m.store.GetApp(ctx, appID)
	if err != nil {
		return store.AppRecord{}, err
	}
	prevURL := record.URL
	prevDNS := record.DNSProviderID
	prevDomain := record.BaseDomain

	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		record.Name = strings.TrimSpace(*req.Name)
	}
	if req.AccessMode != nil && strings.TrimSpace(*req.AccessMode) != "" {
		record.AccessMode = strings.TrimSpace(*req.AccessMode)
	}
	if req.Subdomain != nil {
		record.Subdomain = strings.TrimSpace(*req.Subdomain)
	}
	if req.PathPrefix != nil {
		trimmedPath := strings.TrimSpace(*req.PathPrefix)
		if trimmedPath != "" && !m.supportsPathRouting(ctx, record) {
			return store.AppRecord{}, fmt.Errorf("URL path routing is not supported by %s; use a subdomain instead", record.Name)
		}
		record.PathPrefix = trimmedPath
	}
	if req.BaseDomain != "" {
		record.BaseDomain = strings.TrimSuffix(strings.TrimSpace(req.BaseDomain), ".")
	}
	if req.DNSProviderID != nil {
		record.DNSProviderID = strings.TrimSpace(*req.DNSProviderID)
	}
	if req.CertProviderID != nil {
		record.CertProviderID = strings.TrimSpace(*req.CertProviderID)
	}
	if req.IngressProviderID != nil {
		record.IngressProviderID = strings.TrimSpace(*req.IngressProviderID)
	}
	if req.HostPort != nil && *req.HostPort > 0 {
		record.HostPort = *req.HostPort
	}
	if len(req.Env) > 0 {
		if record.Env == nil {
			record.Env = make(map[string]string)
		}
		for k, v := range req.Env {
			record.Env[k] = v
		}
	}

	if isHostPortApp(record) {
		if req.ResetCompose || (req.ComposeYAML != nil && strings.TrimSpace(*req.ComposeYAML) != "") {
			return store.AppRecord{}, fmt.Errorf("host-port services do not use Compose YAML")
		}
		if record.HostPort <= 0 || record.HostPort > 65535 {
			return store.AppRecord{}, fmt.Errorf("hostPort must be between 1 and 65535")
		}
		if m.reconciler != nil && record.Status != "stopped" {
			res, recErr := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
				AppID:             record.ID,
				Subdomain:         record.Subdomain,
				PathPrefix:        record.PathPrefix,
				BaseDomain:        record.BaseDomain,
				DNSProviderID:     record.DNSProviderID,
				CertProviderID:    record.CertProviderID,
				IngressProviderID: record.IngressProviderID,
				AccessMode:        spi.AccessMode(record.AccessMode),
				UpstreamPort:      record.HostPort,
			})
			if recErr != nil {
				return m.failDeploy(ctx, record, recErr)
			}
			shouldCleanupDNS := req.CleanupOldDNS == nil || *req.CleanupOldDNS
			if shouldCleanupDNS {
				if prevHost := hostnameFromURL(prevURL); prevHost != "" && prevHost != res.Hostname {
					m.reconciler.CleanupDNS(ctx, prevDNS, prevDomain, prevHost)
				}
			}
			record.URL = res.URL
		}
		if err := m.store.SaveApp(ctx, record); err != nil {
			return store.AppRecord{}, err
		}
		return record, nil
	}

	var composeChanged bool
	var nextCompose string
	var nextCustom bool
	if req.ResetCompose && record.CatalogID != "" && m.catalog != nil {
		d, catErr := m.catalog.GetApp(ctx, record.CatalogID, "")
		if catErr != nil {
			return store.AppRecord{}, fmt.Errorf("load catalog template: %w", catErr)
		}
		nextCompose = d.ComposeTemplate
		nextCustom = false
		composeChanged = strings.TrimSpace(nextCompose) != strings.TrimSpace(record.ComposeYML) || record.CustomCompose
	} else if req.ComposeYAML != nil {
		trimmedYAML := strings.TrimSpace(*req.ComposeYAML)
		if trimmedYAML != strings.TrimSpace(record.ComposeYML) {
			if _, parseErr := m.parseComposeYAML(record.ID, *req.ComposeYAML); parseErr != nil {
				return store.AppRecord{}, parseErr
			}
			nextCompose = *req.ComposeYAML
			nextCustom = true
			composeChanged = true
		}
	}

	if composeChanged {
		prevCompose := record.ComposeYML
		prevCustom := record.CustomCompose
		record.PreviousCompose = prevCompose
		record.ComposeYML = nextCompose
		record.CustomCompose = nextCustom
		spec := spi.StackSpec{
			AppID:      record.ID,
			WorkingDir: record.WorkingDir,
			ComposeYML: record.ComposeYML,
			Env:        record.Env,
		}
		m.emit(record.ID, "updating", "in_progress", "Pulling images for updated Compose YAML")
		if err := m.runtime.Pull(ctx, spec); err != nil {
			record.ComposeYML = prevCompose
			record.CustomCompose = prevCustom
			return m.failDeploy(ctx, record, fmt.Errorf("compose pull failed: %w", err))
		}
		m.emit(record.ID, "starting", "in_progress", "Applying updated Compose stack")
		if err := m.runtime.Up(ctx, spec); err != nil {
			_ = m.rollbackInternal(ctx, record)
			record.ComposeYML = prevCompose
			record.CustomCompose = prevCustom
			return m.failDeploy(ctx, record, fmt.Errorf("compose apply failed (rolled back): %w", err))
		}
		if st, stErr := m.runtime.Status(ctx, record.ID); stErr == nil {
			if st.State == "error" || st.State == "stopped" {
				hint := m.recentContainerError(ctx, record.ID)
				_ = m.rollbackInternal(ctx, record)
				record.ComposeYML = prevCompose
				record.CustomCompose = prevCustom
				if hint != "" {
					return m.failDeploy(ctx, record, fmt.Errorf("updated container failed to stay running (rolled back): %s", hint))
				}
				return m.failDeploy(ctx, record, fmt.Errorf("updated container exited (%s, rolled back)", st.State))
			}
			if st.State != "" {
				record.Status = st.State
			}
		}
		record.LastError = ""
		m.emit(record.ID, "updated", "completed", "Compose YAML updated")
	} else if len(req.Env) > 0 {
		if err := m.runtime.Up(ctx, spi.StackSpec{
			AppID:      record.ID,
			WorkingDir: record.WorkingDir,
			ComposeYML: record.ComposeYML,
			Env:        record.Env,
		}); err != nil {
			return m.failDeploy(ctx, record, err)
		}
	}

	if m.reconciler != nil {
		res, err := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
			AppID:             record.ID,
			Subdomain:         record.Subdomain,
			PathPrefix:        record.PathPrefix,
			BaseDomain:        record.BaseDomain,
			DNSProviderID:     record.DNSProviderID,
			CertProviderID:    record.CertProviderID,
			IngressProviderID: record.IngressProviderID,
			AccessMode:        spi.AccessMode(record.AccessMode),
			UpstreamPort:      record.HostPort,
		})
		if err != nil {
			return m.failDeploy(ctx, record, err)
		}
		if prevHost := hostnameFromURL(prevURL); prevHost != "" && prevHost != res.Hostname {
			m.reconciler.CleanupDNS(ctx, prevDNS, prevDomain, prevHost)
		}
		record.URL = res.URL
	}

	if !composeChanged && m.runtime != nil {
		if st, stErr := m.runtime.Status(ctx, record.ID); stErr == nil && st.State == "running" {
			record.Status = "running"
			record.LastError = ""
		}
	}

	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}
	return record, nil
}

// Action runs start, stop, restart, update, or rollback on an installed app.
func (m *Manager) Action(ctx context.Context, appID, action string) (store.AppRecord, error) {
	record, err := m.store.GetApp(ctx, appID)
	if err != nil {
		return store.AppRecord{}, err
	}

	if isHostPortApp(record) {
		return m.actionHostPort(ctx, record, action)
	}

	spec := spi.StackSpec{
		AppID:      record.ID,
		WorkingDir: record.WorkingDir,
		ComposeYML: record.ComposeYML,
		Env:        record.Env,
	}

	switch strings.ToLower(strings.TrimSpace(action)) {
	case "start":
		if err := m.runtime.Up(ctx, spec); err != nil {
			return m.failDeploy(ctx, record, err)
		}
		if st, err := m.verifyStartupStatus(ctx, appID); err == nil && (st.State == "error" || st.State == "stopped") {
			hint := m.recentContainerError(ctx, appID)
			return m.failDeploy(ctx, record, fmt.Errorf("container failed to stay running (%s): %s", st.State, hint))
		}
		if record.AccessMode == string(spi.AccessWiFiLAN) && m.reconciler != nil && record.HostPort > 0 {
			if res, recErr := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
				AppID:        record.ID,
				AccessMode:   spi.AccessWiFiLAN,
				UpstreamPort: record.HostPort,
			}); recErr == nil && res.URL != "" {
				record.URL = res.URL
			}
		}
		record.Status = "running"
		record.LastError = ""
	case "stop":
		if m.reconciler != nil {
			m.reconciler.StopLANBridge(appID)
		}
		if err := m.runtime.Down(ctx, appID); err != nil {
			return store.AppRecord{}, err
		}
		record.Status = "stopped"
		record.LastError = ""
	case "restart":
		if err := m.runtime.Restart(ctx, appID); err != nil {
			return store.AppRecord{}, err
		}
		if st, err := m.verifyStartupStatus(ctx, appID); err == nil && (st.State == "error" || st.State == "stopped") {
			hint := m.recentContainerError(ctx, appID)
			return m.failDeploy(ctx, record, fmt.Errorf("container failed after restart (%s): %s", st.State, hint))
		}
		record.Status = "running"
		record.LastError = ""
	case "clear_error":
		record.LastError = ""
		if m.runtime != nil {
			if st, stErr := m.runtime.Status(ctx, appID); stErr == nil && st.State != "" {
				if !(record.Status == "failed" && st.State == "stopped" && len(st.Containers) == 0) {
					record.Status = st.State
				}
			}
		}
		if record.Status == "failed" || record.Status == "error" {
			record.Status = "stopped"
		}
	case "update":
		record.PreviousCompose = record.ComposeYML
		if record.CatalogID != "" && !record.CustomCompose && m.catalog != nil {
			if d, err := m.catalog.GetApp(ctx, record.CatalogID, ""); err == nil && strings.TrimSpace(d.ComposeTemplate) != "" {
				record.ComposeYML = d.ComposeTemplate
				spec.ComposeYML = d.ComposeTemplate
				if d.Version != "" {
					record.Version = d.Version
				}
			}
		}
		m.emit(appID, "updating", "in_progress", "Pulling latest images")
		if err := m.runtime.Pull(ctx, spec); err != nil {
			return m.failDeploy(ctx, record, err)
		}
		if err := m.runtime.Up(ctx, spec); err != nil {
			_ = m.rollbackInternal(ctx, record)
			return m.failDeploy(ctx, record, fmt.Errorf("update failed (rolled back): %w", err))
		}
		st, err := m.runtime.Status(ctx, appID)
		if err != nil || st.State == "stopped" || st.State == "error" {
			_ = m.rollbackInternal(ctx, record)
			return m.failDeploy(ctx, record, fmt.Errorf("post-update health check failed (rolled back)"))
		}
		record.Status = st.State
		record.LastError = ""
		m.emit(appID, "updated", "completed", "Update completed")
	case "rollback":
		if record.PreviousCompose == "" {
			return store.AppRecord{}, fmt.Errorf("no previous revision recorded for %s", appID)
		}
		if err := m.rollbackInternal(ctx, record); err != nil {
			return store.AppRecord{}, err
		}
		record.ComposeYML = record.PreviousCompose
		record.Status = "running"
		record.LastError = ""
		m.emit(appID, "rolled_back", "completed", "Rolled back to previous revision")
	default:
		return store.AppRecord{}, fmt.Errorf("unsupported action %q", action)
	}

	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}
	return record, nil
}

// ListApps returns all apps with live container status synchronized for active workloads.
func (m *Manager) ListApps(ctx context.Context) ([]store.AppRecord, error) {
	apps, err := m.store.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	if len(apps) == 0 || m.runtime == nil {
		return apps, nil
	}

	syncCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := range apps {
		cur := apps[i]
		if cur.Status == "preparing" || isHostPortApp(cur) {
			continue
		}
		wg.Add(1)
		go func(idx int, rec store.AppRecord) {
			defer wg.Done()
			live, stErr := m.runtime.Status(syncCtx, rec.ID)
			if stErr != nil || !m.applyLiveStatus(syncCtx, &rec, live) {
				return
			}
			_ = m.store.SaveApp(ctx, rec)
			mu.Lock()
			apps[idx] = rec
			mu.Unlock()
		}(i, cur)
	}
	wg.Wait()
	return apps, nil
}

// GetDetail fetches persisted record plus live runtime status and stats.
func (m *Manager) GetDetail(ctx context.Context, appID string) (AppDetailView, error) {
	record, err := m.store.GetApp(ctx, appID)
	if err != nil {
		return AppDetailView{}, err
	}
	if record.SupportsPathRouting == nil && !m.supportsPathRouting(ctx, record) {
		unsupported := false
		record.SupportsPathRouting = &unsupported
	}
	if isHostPortApp(record) {
		listening := probeLocalPort(record.HostPort)
		liveState := "stopped"
		health := "unreachable"
		if listening {
			liveState = "running"
			health = "listening"
		}
		return AppDetailView{
			Record: record,
			Live: spi.AppStatus{
				AppID: appID,
				State: liveState,
				Containers: []spi.ContainerInfo{
					{
						Name:   fmt.Sprintf("127.0.0.1:%d", record.HostPort),
						Image:  "local-port",
						State:  liveState,
						Health: health,
					},
				},
			},
		}, nil
	}
	live, err := m.runtime.Status(ctx, appID)
	if err != nil {
		live = spi.AppStatus{AppID: appID, State: record.Status}
	} else if m.applyLiveStatus(ctx, &record, live) {
		_ = m.store.SaveApp(ctx, record)
	}
	stats, _ := m.runtime.Stats(ctx, appID)
	return AppDetailView{
		Record: record,
		Live:   live,
		Stats:  stats,
	}, nil
}

func (m *Manager) supportsPathRouting(ctx context.Context, record store.AppRecord) bool {
	if record.SupportsPathRouting != nil {
		return *record.SupportsPathRouting
	}
	if m.catalog != nil && record.CatalogID != "" {
		if detail, err := m.catalog.GetApp(ctx, record.CatalogID, ""); err == nil && detail.SupportsPathRouting != nil {
			return *detail.SupportsPathRouting
		}
	}
	return true
}

func (m *Manager) applyLiveStatus(ctx context.Context, rec *store.AppRecord, live spi.AppStatus) bool {
	if live.State == "" || rec.Status == "preparing" {
		return false
	}
	needsClear := live.State == "running" && rec.LastError != ""
	if live.State == rec.Status && !needsClear {
		return false
	}
	// Do not flip an app without existing containers back to stopped when already recorded as failed.
	if rec.Status == "failed" && live.State == "stopped" && len(live.Containers) == 0 {
		return false
	}
	rec.Status = live.State
	if live.State == "error" && rec.LastError == "" {
		if hint := m.recentContainerError(ctx, rec.ID); hint != "" {
			rec.LastError = hint
		} else {
			rec.LastError = "Container exited unexpectedly (check Live Logs for details)"
		}
	} else if live.State == "running" {
		rec.LastError = ""
	}
	return true
}

func (m *Manager) verifyStartupStatus(ctx context.Context, appID string) (spi.AppStatus, error) {
	var last spi.AppStatus
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		last, err = m.runtime.Status(ctx, appID)
		if err != nil {
			return spi.AppStatus{}, err
		}
		if last.State == "running" || last.State == "error" {
			return last, nil
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return last, nil
			case <-time.After(900 * time.Millisecond):
			}
		}
	}
	return last, nil
}

func (m *Manager) recentContainerError(ctx context.Context, appID string) string {
	if m.runtime == nil {
		return ""
	}
	logCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	ch, err := m.runtime.StreamLogs(logCtx, appID, spi.LogOptions{Tail: 20, Follow: false})
	if err != nil {
		return ""
	}
	var lines []string
	for line := range ch {
		txt := strings.TrimSpace(line.Line)
		if txt != "" {
			lines = append(lines, txt)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	return strings.Join(lines, "\n")
}

// Delete stops the app, removes ingress routes, deletes its store record, and optionally deletes local stack files.
func (m *Manager) Delete(ctx context.Context, appID string, purgeData bool) error {
	record, err := m.store.GetApp(ctx, appID)
	if err != nil {
		return err
	}
	if !isHostPortApp(record) && m.runtime != nil {
		_ = m.runtime.Down(ctx, appID)
	}
	if m.reconciler != nil {
		_ = m.reconciler.Remove(ctx, appID)
		if host := hostnameFromURL(record.URL); host != "" {
			m.reconciler.CleanupDNS(ctx, record.DNSProviderID, record.BaseDomain, host)
		}
	}
	if err := m.store.DeleteApp(ctx, appID); err != nil {
		return err
	}
	if purgeData && record.WorkingDir != "" {
		if err := os.RemoveAll(record.WorkingDir); err != nil {
			return fmt.Errorf("purge app dir: %w", err)
		}
	}
	m.emit(appID, "deleted", "completed", "Application removed")
	return nil
}

func (m *Manager) rollbackInternal(ctx context.Context, record store.AppRecord) error {
	if record.PreviousCompose == "" {
		return nil
	}
	return m.runtime.Up(ctx, spi.StackSpec{
		AppID:      record.ID,
		WorkingDir: record.WorkingDir,
		ComposeYML: record.PreviousCompose,
		Env:        record.Env,
	})
}

func (m *Manager) resolveDataRoot(ctx context.Context) (string, error) {
	cfg, err := m.store.GetNodeConfig(ctx)
	if err == nil && strings.TrimSpace(cfg.DataRoot) != "" {
		return cfg.DataRoot, nil
	}
	dirs, err := m.platform.DefaultDirs()
	if err != nil {
		return "", err
	}
	return dirs.DataRoot, nil
}

func (m *Manager) applySchemaDefaultsAndSecrets(ctx context.Context, appID string, schema map[string]any, env map[string]string) error {
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil
	}
	for key, rawField := range props {
		if _, set := env[key]; set {
			continue
		}
		field, ok := rawField.(map[string]any)
		if !ok {
			continue
		}
		if autoGen, _ := field["autoGenerate"].(string); autoGen == "hex32" {
			secretKey := fmt.Sprintf("apps.%s.%s", appID, key)
			if existing, err := m.secrets.Get(ctx, secretKey); err == nil && existing != "" {
				env[key] = existing
				continue
			}
			val, err := randomHex(32)
			if err != nil {
				return err
			}
			_ = m.secrets.Set(ctx, secretKey, val)
			env[key] = val
			continue
		}
		if defVal, ok := field["default"]; ok && defVal != nil {
			env[key] = fmt.Sprint(defVal)
		}
	}
	return nil
}

func (m *Manager) failDeploy(ctx context.Context, record store.AppRecord, err error) (store.AppRecord, error) {
	record.Status = "failed"
	record.LastError = err.Error()
	_ = m.store.SaveApp(ctx, record)
	m.emit(record.ID, "failed", "error", err.Error())
	return record, err
}

func (m *Manager) emit(appID, step, status, msg string) {
	if m.store != nil && (status == "error" || status == "failed") {
		_ = m.store.AppendLog(context.Background(), store.SystemLogEntry{
			Kind:    "system",
			Level:   "error",
			Source:  "orchestrator",
			Action:  step,
			AppID:   appID,
			Message: fmt.Sprintf("%s failed: %s", step, msg),
			Detail:  msg,
		})
	}
	if m.bus == nil {
		return
	}
	m.bus.Publish(events.Event{
		Type:    "deploy.progress",
		AppID:   appID,
		Step:    step,
		Status:  status,
		Message: msg,
	})
}

func isHostPortApp(rec store.AppRecord) bool {
	return strings.EqualFold(strings.TrimSpace(rec.SourceType), SourceTypeHostPort)
}

func (m *Manager) deployHostPort(ctx context.Context, req DeployRequest) (store.AppRecord, error) {
	if req.HostPort <= 0 || req.HostPort > 65535 {
		return store.AppRecord{}, fmt.Errorf("hostPort must be between 1 and 65535")
	}

	name := strings.TrimSpace(req.Name)
	id := slugifyAppID(req.AppID)
	if id == "" {
		id = slugifyAppID(name)
	}
	if id == "" {
		id = fmt.Sprintf("port-%d", req.HostPort)
	}
	if name == "" {
		name = id
	}

	accessMode := strings.TrimSpace(req.AccessMode)
	if accessMode == "" {
		if cfg, err := m.store.GetNodeConfig(ctx); err == nil && strings.TrimSpace(cfg.Routing.DefaultAccessMode) != "" {
			accessMode = strings.TrimSpace(cfg.Routing.DefaultAccessMode)
		} else {
			accessMode = string(spi.AccessLANOnly)
		}
	}

	record := store.AppRecord{
		ID:                id,
		Name:              name,
		SourceType:        SourceTypeHostPort,
		Version:           "local-port",
		AccessMode:        accessMode,
		Subdomain:         strings.TrimSpace(req.Subdomain),
		PathPrefix:        strings.TrimSpace(req.PathPrefix),
		BaseDomain:        strings.TrimSuffix(strings.TrimSpace(req.BaseDomain), "."),
		DNSProviderID:     strings.TrimSpace(req.DNSProviderID),
		CertProviderID:    strings.TrimSpace(req.CertProviderID),
		IngressProviderID: strings.TrimSpace(req.IngressProviderID),
		HostPort:          req.HostPort,
		Status:            "preparing",
	}

	m.emit(id, "preparing", "in_progress", fmt.Sprintf("Registering local port %d", req.HostPort))
	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}

	if m.reconciler != nil {
		m.emit(id, "networking", "in_progress", "Reconciling ingress, TLS, and DNS")
		res, recErr := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
			AppID:             id,
			Subdomain:         record.Subdomain,
			PathPrefix:        record.PathPrefix,
			BaseDomain:        record.BaseDomain,
			DNSProviderID:     record.DNSProviderID,
			CertProviderID:    record.CertProviderID,
			IngressProviderID: record.IngressProviderID,
			AccessMode:        spi.AccessMode(record.AccessMode),
			UpstreamPort:      record.HostPort,
		})
		if recErr != nil {
			return m.failDeploy(ctx, record, recErr)
		}
		record.URL = res.URL
	}

	record.Status = "running"
	record.LastError = ""
	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}
	m.emit(id, "running", "completed", fmt.Sprintf("Local port %d exposed", req.HostPort))
	return record, nil
}

func (m *Manager) actionHostPort(ctx context.Context, record store.AppRecord, action string) (store.AppRecord, error) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "start", "restart":
		if m.reconciler != nil {
			res, recErr := m.reconciler.Reconcile(ctx, reconciler.ReconcileInput{
				AppID:             record.ID,
				Subdomain:         record.Subdomain,
				PathPrefix:        record.PathPrefix,
				BaseDomain:        record.BaseDomain,
				DNSProviderID:     record.DNSProviderID,
				CertProviderID:    record.CertProviderID,
				IngressProviderID: record.IngressProviderID,
				AccessMode:        spi.AccessMode(record.AccessMode),
				UpstreamPort:      record.HostPort,
			})
			if recErr != nil {
				return m.failDeploy(ctx, record, recErr)
			}
			record.URL = res.URL
		}
		record.Status = "running"
		record.LastError = ""
	case "stop":
		if m.reconciler != nil {
			m.reconciler.StopLANBridge(record.ID)
			_ = m.reconciler.Remove(ctx, record.ID)
		}
		record.Status = "stopped"
		record.LastError = ""
	case "clear_error":
		record.LastError = ""
		if record.Status == "failed" || record.Status == "error" {
			record.Status = "stopped"
		}
	case "update", "rollback":
		return store.AppRecord{}, fmt.Errorf("%s is not supported for local port services", action)
	default:
		return store.AppRecord{}, fmt.Errorf("unsupported action %q", action)
	}

	if err := m.store.SaveApp(ctx, record); err != nil {
		return store.AppRecord{}, err
	}
	return record, nil
}

func probeLocalPort(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func slugifyAppID(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func hostnameFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// injectGPUPreset appends standard QuickSync/VAAPI or NVIDIA device mappings when supported by host and app.
func injectGPUPreset(composeYML string, hostVendors []string, req *spi.AppRequirementsSpec) string {
	if len(hostVendors) == 0 {
		return composeYML
	}
	supportsVendor := func(v string) bool {
		if req == nil || len(req.GPUVendors) == 0 {
			return true
		}
		for _, allowed := range req.GPUVendors {
			if strings.EqualFold(allowed, v) {
				return true
			}
		}
		return false
	}

	hasNvidia := false
	hasDRI := false
	for _, v := range hostVendors {
		switch v {
		case "nvidia":
			if supportsVendor("nvidia") {
				hasNvidia = true
			}
		case "intel_quicksync", "amd":
			if supportsVendor("intel_quicksync") || supportsVendor("amd") {
				hasDRI = true
			}
		}
	}

	out := composeYML
	if hasDRI && !strings.Contains(out, "/dev/dri") {
		out = strings.TrimRight(out, "\r\n") + "\n    devices:\n      - /dev/dri:/dev/dri\n"
	}
	if hasNvidia && !strings.Contains(out, "driver: nvidia") {
		out = strings.TrimRight(out, "\r\n") + "\n    deploy:\n      resources:\n        reservations:\n          devices:\n            - driver: nvidia\n              count: 1\n              capabilities: [gpu]\n"
	}
	return out
}
