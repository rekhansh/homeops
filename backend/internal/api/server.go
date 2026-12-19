// Package api implements the HTTP/JSON and WebSocket control-plane server for homeopsd.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/homeops-dev/homeops/internal/buildinfo"
	"github.com/homeops-dev/homeops/internal/core/alerts"
	"github.com/homeops-dev/homeops/internal/core/assistant"
	"github.com/homeops-dev/homeops/internal/core/backups"
	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/orchestrator"
	"github.com/homeops-dev/homeops/internal/core/plugins"
	"github.com/homeops-dev/homeops/internal/core/reconciler"
	"github.com/homeops-dev/homeops/internal/core/widgets"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	"github.com/homeops-dev/homeops/internal/providers/registry"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
	"github.com/homeops-dev/homeops/internal/webui"
)

// ServerDeps bundles dependencies for the HTTP API server.
type ServerDeps struct {
	ListenAddr     string
	Hosts          reconciler.HostsManager
	Platform       *platform.Adapter
	Store          store.Store
	Secrets        spi.SecretStore
	Registry       *registry.Registry
	Auth           spi.AuthProvider
	Catalog        spi.CatalogSource
	Runtime        spi.RuntimeProvider
	RemoteAccess   spi.RemoteAccessProvider
	Ingress        spi.IngressProvider
	Cert           spi.CertProvider
	DNS            spi.DNSProvider
	Backup         spi.BackupProvider
	AI             spi.AIProvider
	Reconciler     *reconciler.Reconciler
	Orchestrator   *orchestrator.Manager
	FirewallRunner func(ctx context.Context, name string, args ...string) ([]byte, error)
	Backups        *backups.Manager
	Alerts         *alerts.Dispatcher
	Assistant      *assistant.Assistant
	Plugins        *plugins.Bridge
	Widgets        *widgets.Engine
	Bus            *events.Bus
}

// Server exposes v1 REST and WebSocket endpoints.
type Server struct {
	mu          sync.RWMutex
	deps        ServerDeps
	mux         *http.ServeMux
	startedAt   time.Time
	authLimiter *authRateLimiter
}

// NewServer constructs an HTTP API server with v1 routes registered.
func NewServer(deps ServerDeps) *Server {
	s := &Server{
		deps:        deps,
		mux:         http.NewServeMux(),
		startedAt:   time.Now().UTC(),
		authLimiter: newAuthRateLimiter(),
	}
	if s.deps.Alerts == nil {
		s.deps.Alerts = alerts.NewDispatcher(s.deps.Bus)
	}
	if s.deps.Plugins == nil {
		s.deps.Plugins = plugins.NewBridge(s.deps.Store, s.deps.Secrets, s.deps.Bus)
	}
	if s.deps.Assistant == nil {
		s.deps.Assistant = assistant.New(assistant.Deps{
			Platform:     s.deps.Platform,
			Store:        s.deps.Store,
			Orchestrator: s.deps.Orchestrator,
			Runtime: func() spi.RuntimeProvider {
				s.mu.RLock()
				defer s.mu.RUnlock()
				return s.deps.Runtime
			},
			AI: func() spi.AIProvider {
				s.mu.RLock()
				defer s.mu.RUnlock()
				return s.deps.AI
			},
			AIByID: func(ctx context.Context, id string) (spi.AIProvider, error) {
				if s.deps.Registry == nil {
					return nil, fmt.Errorf("provider registry unavailable")
				}
				prov, err := s.resolveProvider(ctx, spi.CategoryAI, id)
				if err != nil {
					return nil, err
				}
				ap, ok := prov.(spi.AIProvider)
				if !ok {
					return nil, fmt.Errorf("provider %q does not implement AI chat", id)
				}
				return ap, nil
			},
		})
	}
	if s.deps.Backups == nil && s.deps.Backup != nil {
		s.deps.Backups = backups.NewManager(
			s.deps.Platform,
			s.deps.Store,
			s.deps.Secrets,
			s.deps.Backup,
			s.deps.Runtime,
			s.deps.Catalog,
			s.deps.Bus,
		)
	}
	if s.deps.Widgets == nil {
		s.deps.Widgets = widgets.NewEngine(widgets.Deps{
			Platform:  s.deps.Platform,
			Store:     s.deps.Store,
			Secrets:   s.deps.Secrets,
			StartedAt: s.startedAt,
			RemoteAccess: func() spi.RemoteAccessProvider {
				s.mu.RLock()
				defer s.mu.RUnlock()
				return s.deps.RemoteAccess
			},
		})
	}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler with configurable CORS and security headers.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	origin := r.Header.Get("Origin")
	if origin != "" && isAllowedOrigin(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Embedded Flutter Web UI & public onboarding/auth routes
	uiHandler := webui.Handler()
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/nodes/preflight", s.handlePreflight)
	s.mux.HandleFunc("POST /api/v1/nodes/init", s.handleNodeInit)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/pair", s.handlePairExchange)
	s.mux.HandleFunc("POST /api/v1/auth/refresh", s.requireAuth(s.handleRefreshToken))

	// Protected routes (enforced once node is initialized)
	s.mux.HandleFunc("GET /api/v1/nodes/status", s.requireAuth(s.handleNodeStatus))
	s.mux.HandleFunc("GET /api/v1/routing/defaults", s.requireAuth(s.handleGetRoutingDefaults))
	s.mux.HandleFunc("PUT /api/v1/routing/defaults", s.requireAuth(s.handleUpdateRoutingDefaults))
	s.mux.HandleFunc("GET /api/v1/host/metrics", s.requireAuth(s.handleHostMetrics))
	s.mux.HandleFunc("GET /api/v1/widgets", s.requireAuth(s.handleListWidgets))
	s.mux.HandleFunc("PUT /api/v1/widgets/{id}", s.requireAuth(s.handleSaveWidget))
	s.mux.HandleFunc("DELETE /api/v1/widgets/{id}", s.requireAuth(s.handleDeleteWidget))
	s.mux.HandleFunc("GET /api/v1/widgets/data", s.requireAuth(s.handleWidgetsData))
	s.mux.HandleFunc("GET /api/v1/providers", s.requireAuth(s.handleListProviders))
	s.mux.HandleFunc("PUT /api/v1/providers/{category}/{id}", s.requireAuth(s.handleConfigureProvider))
	s.mux.HandleFunc("POST /api/v1/providers/{category}/{id}/verify", s.requireAuth(s.handleVerifyProvider))
	s.mux.HandleFunc("GET /api/v1/dns/zones", s.requireAuth(s.handleDNSZones))
	s.mux.HandleFunc("GET /api/v1/network/peers", s.requireAuth(s.handleNetworkPeers))
	s.mux.HandleFunc("POST /api/v1/network/connect", s.requireAuth(s.handleNetworkConnect))
	s.mux.HandleFunc("POST /api/v1/network/disconnect", s.requireAuth(s.handleNetworkDisconnect))
	s.mux.HandleFunc("POST /api/v1/network/logout", s.requireAuth(s.handleNetworkLogout))
	s.mux.HandleFunc("POST /api/v1/network/start", s.requireAuth(s.handleNetworkStart))
	s.mux.HandleFunc("POST /api/v1/ingress/{id}/start", s.requireAuth(s.handleIngressStart))
	s.mux.HandleFunc("GET /api/v1/network/public-ip", s.requireAuth(s.handleDetectPublicIP))
	s.mux.HandleFunc("GET /api/v1/network/wifi-status", s.requireAuth(s.handleWifiStatus))
	s.mux.HandleFunc("GET /api/v1/network/firewall", s.requireAuth(s.handleCheckFirewallRule))
	s.mux.HandleFunc("POST /api/v1/network/firewall", s.requireAuth(s.handleApplyFirewallRule))
	s.mux.HandleFunc("DELETE /api/v1/network/firewall", s.requireAuth(s.handleRemoveFirewallRule))
	s.mux.HandleFunc("GET /api/v1/network/remote-access-status", s.requireAuth(s.handleRemoteAccessStatus))
	s.mux.HandleFunc("GET /api/v1/network/tailscale-status", s.requireAuth(s.handleRemoteAccessStatus))
	s.mux.HandleFunc("GET /api/v1/network/hosts", s.requireAuth(s.handleGetHostsEntry))
	s.mux.HandleFunc("POST /api/v1/network/hosts", s.requireAuth(s.handleUpdateHostsEntry))
	s.mux.HandleFunc("GET /api/v1/certs/trust-root", s.requireAuth(s.handleTrustRoot))
	s.mux.HandleFunc("POST /api/v1/auth/pairing-tokens", s.requireAuth(s.handleCreatePairingToken))
	s.mux.HandleFunc("GET /api/v1/auth/devices", s.requireAuth(s.handleListDevices))
	s.mux.HandleFunc("DELETE /api/v1/auth/devices/{id}", s.requireAuth(s.handleRevokeDevice))
	s.mux.HandleFunc("GET /api/v1/catalog/apps", s.requireAuth(s.handleCatalogApps))
	s.mux.HandleFunc("POST /api/v1/catalog/import-compose", s.requireAuth(s.handleImportCompose))
	s.mux.HandleFunc("POST /api/v1/apps", s.requireAuth(s.handleDeployApp))
	s.mux.HandleFunc("GET /api/v1/apps", s.requireAuth(s.handleListApps))
	s.mux.HandleFunc("GET /api/v1/apps/{id}", s.requireAuth(s.handleGetApp))
	s.mux.HandleFunc("PATCH /api/v1/apps/{id}", s.requireAuth(s.handlePatchApp))
	s.mux.HandleFunc("POST /api/v1/apps/{id}/actions", s.requireAuth(s.handleAppAction))
	s.mux.HandleFunc("DELETE /api/v1/apps/{id}", s.requireAuth(s.handleDeleteApp))
	s.mux.HandleFunc("GET /api/v1/backups/targets", s.requireAuth(s.handleListBackupTargets))
	s.mux.HandleFunc("POST /api/v1/backups/targets", s.requireAuth(s.handleSaveBackupTarget))
	s.mux.HandleFunc("DELETE /api/v1/backups/targets/{id}", s.requireAuth(s.handleDeleteBackupTarget))
	s.mux.HandleFunc("POST /api/v1/backups/apps/{id}/snapshot", s.requireAuth(s.handleSnapshotApp))
	s.mux.HandleFunc("GET /api/v1/backups/apps/{id}/snapshots", s.requireAuth(s.handleListAppSnapshots))
	s.mux.HandleFunc("POST /api/v1/backups/restore", s.requireAuth(s.handleRestoreApp))
	s.mux.HandleFunc("POST /api/v1/alerts/test", s.requireAuth(s.handleTestAlert))
	s.mux.HandleFunc("GET /api/v1/ai/skills", s.requireAuth(s.handleAISkills))
	s.mux.HandleFunc("POST /api/v1/ai/chat", s.requireAuth(s.handleAIChat))
	s.mux.HandleFunc("POST /api/v1/ai/execute", s.requireAuth(s.handleAIExecute))
	s.mux.HandleFunc("GET /api/v1/catalog/sources", s.requireAuth(s.handleListCatalogSources))
	s.mux.HandleFunc("POST /api/v1/catalog/sources", s.requireAuth(s.handleAddCatalogSource))
	s.mux.HandleFunc("POST /api/v1/catalog/sources/{id}/sync", s.requireAuth(s.handleSyncCatalogSource))
	s.mux.HandleFunc("DELETE /api/v1/catalog/sources/{id}", s.requireAuth(s.handleDeleteCatalogSource))
	s.mux.HandleFunc("GET /api/v1/plugins", s.requireAuth(s.handleListPlugins))
	s.mux.HandleFunc("POST /api/v1/plugins", s.requireAuth(s.handleRegisterPlugin))
	s.mux.HandleFunc("POST /api/v1/plugins/{id}/ping", s.requireAuth(s.handlePingPlugin))
	s.mux.HandleFunc("DELETE /api/v1/plugins/{id}", s.requireAuth(s.handleDeletePlugin))
	s.mux.HandleFunc("GET /api/v1/system/logs", s.requireAuth(s.handleListSystemLogs))
	s.mux.HandleFunc("DELETE /api/v1/system/logs", s.requireAuth(s.handleClearSystemLogs))
	s.mux.HandleFunc("GET /api/v1/events", s.requireAuth(s.handleEventsWS))
	s.mux.HandleFunc("GET /api/v1/apps/{id}/logs/stream", s.requireAuth(s.handleLogsWS))

	// Catch-all for Flutter Web static assets (main.dart.js, flutter_bootstrap.js, assets/, etc.)
	s.mux.Handle("GET /", uiHandler)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := s.deps.Store.GetNodeConfig(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !cfg.Initialized || s.deps.Auth == nil {
			next(w, r)
			return
		}

		token := extractBearer(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		if _, err := s.deps.Auth.VerifyRequest(r.Context(), token); err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		next(w, r)
	}
}

func extractBearer(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": buildinfo.Version,
	})
}

func (s *Server) handlePreflight(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Platform.Preflight())
}

type nodeInitRequest struct {
	NodeName   string `json:"nodeName"`
	DataRoot   string `json:"dataRoot"`
	Passphrase string `json:"passphrase"`
}

func (s *Server) handleNodeInit(w http.ResponseWriter, r *http.Request) {
	existing, err := s.deps.Store.GetNodeConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing.Initialized {
		writeError(w, http.StatusConflict, "node is already initialized")
		return
	}

	var req nodeInitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	req.NodeName = strings.TrimSpace(req.NodeName)
	req.DataRoot = strings.TrimSpace(req.DataRoot)
	if req.NodeName == "" || req.Passphrase == "" {
		writeError(w, http.StatusBadRequest, "nodeName and passphrase are required")
		return
	}

	dirs, err := s.deps.Platform.DefaultDirs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.DataRoot == "" {
		req.DataRoot = dirs.DataRoot
	}

	if err := s.deps.Secrets.Unlock(r.Context(), req.Passphrase); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if mgr, ok := s.deps.Auth.(spi.AdminPasswordManager); ok {
		if err := mgr.SetAdminPassword(r.Context(), req.Passphrase); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	cfg := store.NodeConfig{
		Initialized: true,
		NodeName:    req.NodeName,
		DataRoot:    req.DataRoot,
		ConfigDir:   dirs.ConfigDir,
		StateDir:    dirs.StateDir,
	}
	if err := s.deps.Store.SaveNodeConfig(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, nodeStatusResponse{
		Initialized: cfg.Initialized,
		NodeName:    cfg.NodeName,
		OS:          s.deps.Platform.OS(),
		Arch:        s.deps.Platform.Arch(),
		DataRoot:    cfg.DataRoot,
		ConfigDir:   cfg.ConfigDir,
		StateDir:    cfg.StateDir,
		Routing:     cfg.Routing,
	})
}

type nodeStatusResponse struct {
	Initialized bool                  `json:"initialized"`
	NodeName    string                `json:"nodeName"`
	OS          string                `json:"os"`
	Arch        string                `json:"arch"`
	DataRoot    string                `json:"dataRoot"`
	ConfigDir   string                `json:"configDir"`
	StateDir    string                `json:"stateDir"`
	Routing     store.RoutingDefaults `json:"routing,omitempty"`
}

func (s *Server) handleNodeStatus(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.deps.Store.GetNodeConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	dirs, err := s.deps.Platform.DefaultDirs()
	if err == nil {
		if cfg.DataRoot == "" {
			cfg.DataRoot = dirs.DataRoot
		}
		if cfg.ConfigDir == "" {
			cfg.ConfigDir = dirs.ConfigDir
		}
		if cfg.StateDir == "" {
			cfg.StateDir = dirs.StateDir
		}
	}
	writeJSON(w, http.StatusOK, nodeStatusResponse{
		Initialized: cfg.Initialized,
		NodeName:    cfg.NodeName,
		OS:          s.deps.Platform.OS(),
		Arch:        s.deps.Platform.Arch(),
		DataRoot:    cfg.DataRoot,
		ConfigDir:   cfg.ConfigDir,
		StateDir:    cfg.StateDir,
		Routing:     cfg.Routing,
	})
}

func (s *Server) handleGetRoutingDefaults(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.deps.Store.GetNodeConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg.Routing)
}

func (s *Server) handleUpdateRoutingDefaults(w http.ResponseWriter, r *http.Request) {
	var req store.RoutingDefaults
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	cfg, err := s.deps.Store.GetNodeConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cfg.Routing = req
	if err := s.deps.Store.SaveNodeConfig(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.deps.Reconciler != nil {
		s.deps.Reconciler.SetDefaults(reconciler.Defaults{
			DefaultAccessMode: req.DefaultAccessMode,
			RemoteAccessID:    req.RemoteAccessID,
			DNSProviderID:     req.DNSProviderID,
			IngressID:         req.IngressID,
			PrivateCertID:     req.PrivateCertID,
			PublicCertID:      req.PublicCertID,
			DefaultBaseDomain: strings.TrimSuffix(strings.TrimSpace(req.DefaultBaseDomain), "."),
			DefaultRouteStyle: strings.TrimSpace(req.DefaultRouteStyle),
			PublicIP:          strings.TrimSpace(req.PublicIP),
		})
		s.deps.Reconciler.SetPublicIP(strings.TrimSpace(req.PublicIP))
	}
	writeJSON(w, http.StatusOK, cfg.Routing)
}

type providerView struct {
	spi.ProviderMeta
	Enabled            bool           `json:"enabled"`
	ConfiguredSettings map[string]any `json:"configuredSettings,omitempty"`
	ConfiguredSecrets  []string       `json:"configuredSecrets,omitempty"`
}

func (s *Server) handleListProviders(w http.ResponseWriter, r *http.Request) {
	metas := s.deps.Registry.ListMeta()
	savedMap := make(map[string]store.ProviderConfig)
	if saved, err := s.deps.Store.ListProviderConfigs(r.Context()); err == nil {
		for _, c := range saved {
			savedMap[c.Category+"/"+c.ID] = c
		}
	}
	secretSet := make(map[string]bool)
	if keys, err := s.deps.Secrets.ListKeys(r.Context()); err == nil {
		for _, k := range keys {
			secretSet[k] = true
		}
	}

	views := make([]providerView, 0, len(metas))
	for _, m := range metas {
		v := providerView{ProviderMeta: m}
		if cfg, ok := savedMap[string(m.Category)+"/"+m.ID]; ok {
			v.Enabled = cfg.Enabled
			v.ConfiguredSettings = cfg.Settings
		}
		var schemaObj struct {
			Properties map[string]struct {
				Format string `json:"format"`
			} `json:"properties"`
		}
		if len(m.ConfigSchema) > 0 && json.Unmarshal(m.ConfigSchema, &schemaObj) == nil {
			for k, prop := range schemaObj.Properties {
				if prop.Format == "secret" {
					sKey := fmt.Sprintf("providers.%s.%s.%s", m.Category, m.ID, k)
					if secretSet[sKey] {
						v.ConfiguredSecrets = append(v.ConfiguredSecrets, k)
					}
				}
			}
		}
		views = append(views, v)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"providers": views,
	})
}

type configureProviderRequest struct {
	Enabled  bool           `json:"enabled"`
	Settings map[string]any `json:"settings"`
}

func (s *Server) handleConfigureProvider(w http.ResponseWriter, r *http.Request) {
	cat := spi.ProviderCategory(r.PathValue("category"))
	id := r.PathValue("id")

	prov, err := s.deps.Registry.Create(cat, id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var req configureProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if req.Settings == nil {
		req.Settings = make(map[string]any)
	}

	nonSecret, err := s.extractAndStoreSecrets(r.Context(), cat, id, prov.Meta().ConfigSchema, req.Settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := prov.Configure(r.Context(), req.Settings, s.deps.Secrets); err != nil && req.Enabled {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	pCfg := store.ProviderConfig{
		Category: string(cat),
		ID:       id,
		Enabled:  req.Enabled,
		Settings: nonSecret,
	}
	if err := s.deps.Store.UpsertProviderConfig(r.Context(), pCfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.activateConfiguredProvider(cat, id, req.Enabled, prov, nonSecret)
	health, _ := prov.HealthCheck(r.Context())
	health = s.enrichHealth(cat, id, health)
	writeJSON(w, http.StatusOK, map[string]any{
		"provider": pCfg,
		"health":   health,
	})
}

func (s *Server) handleVerifyProvider(w http.ResponseWriter, r *http.Request) {
	cat := spi.ProviderCategory(r.PathValue("category"))
	id := r.PathValue("id")

	prov, err := s.resolveProvider(r.Context(), cat, id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	health, err := prov.HealthCheck(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	health = s.enrichHealth(cat, id, health)
	writeJSON(w, http.StatusOK, health)
}

func (s *Server) enrichHealth(cat spi.ProviderCategory, id string, h spi.HealthStatus) spi.HealthStatus {
	hostOS := ""
	if s.deps.Platform != nil {
		hostOS = s.deps.Platform.OS()
	}
	return enrichHealthStatus(hostOS, cat, id, h)
}

func (s *Server) handleDNSZones(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	var dnsProv spi.DNSProvider
	if providerID != "" {
		if s.deps.Reconciler != nil {
			if p, ok := s.deps.Reconciler.GetDNSProvider(providerID); ok {
				dnsProv = p
			}
		}
		if dnsProv == nil {
			if p, err := s.resolveProvider(r.Context(), spi.CategoryDNS, providerID); err == nil {
				dnsProv, _ = p.(spi.DNSProvider)
			}
		}
	} else {
		if s.deps.Reconciler != nil {
			if p, ok := s.deps.Reconciler.GetDNSProvider(""); ok {
				dnsProv = p
			}
		}
		if dnsProv == nil {
			s.mu.RLock()
			dnsProv = s.deps.DNS
			s.mu.RUnlock()
		}
	}
	if dnsProv == nil {
		writeError(w, http.StatusBadRequest, "no DNSProvider configured")
		return
	}
	zones, err := dnsProv.ListZones(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"zones": zones})
}

func (s *Server) handleNetworkPeers(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	s.mu.RLock()
	remote := s.deps.RemoteAccess
	s.mu.RUnlock()
	if providerID != "" && s.deps.Registry != nil {
		if prov, err := s.resolveProvider(r.Context(), spi.CategoryRemoteAccess, providerID); err == nil {
			if rp, ok := prov.(spi.RemoteAccessProvider); ok {
				remote = rp
			}
		}
	}
	if remote == nil {
		writeError(w, http.StatusBadRequest, "no RemoteAccessProvider configured")
		return
	}
	identity, err := remote.NodeIdentity(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	peers, err := remote.ListPeers(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"identity": identity,
		"peers":    peers,
	})
}

func (s *Server) handleNetworkConnect(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	s.mu.RLock()
	remote := s.deps.RemoteAccess
	s.mu.RUnlock()
	if providerID != "" && s.deps.Registry != nil {
		if prov, err := s.resolveProvider(r.Context(), spi.CategoryRemoteAccess, providerID); err == nil {
			if rp, ok := prov.(spi.RemoteAccessProvider); ok {
				remote = rp
			}
		}
	}
	if remote == nil {
		writeError(w, http.StatusBadRequest, "no RemoteAccessProvider configured")
		return
	}
	outcome := "Connection attempt did not complete"
	detail := ""
	var operationErr error
	defer func() {
		s.recordRemoteAccessLog(r, remote.Meta().ID, "connect", outcome, detail, operationErr)
	}()

	connectCtx, cancelConnect := context.WithTimeout(r.Context(), 20*time.Second)
	connectErr := remote.Connect(connectCtx)
	connectDeadlineErr := connectCtx.Err()
	cancelConnect()

	statusCtx, cancelStatus := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancelStatus()
	id, err := remote.NodeIdentity(statusCtx)
	if err == nil && id.Online {
		outcome = "Connected"
		detail = "Tailscale reports online=true"
		operationErr = nil
		remoteStatus := s.syncRemoteDaemonBridge(r.Context(), providerID)
		writeJSON(w, http.StatusOK, map[string]any{
			"online":       true,
			"identity":     id,
			"remoteStatus": remoteStatus,
		})
		return
	}
	authURL, authErr := remote.AuthURL(statusCtx)
	if authErr != nil {
		outcome = "Could not read connection or sign-in status"
		detail = authErr.Error()
		operationErr = authErr
		message := fmt.Sprintf("get remote access sign-in status: %v", authErr)
		if connectDeadlineErr != nil {
			detail = fmt.Sprintf("connect: %v; sign-in status: %v", connectErr, authErr)
			message = "Tailscale did not finish starting within 20 seconds and no sign-in link was returned. Open Tailscale on the HomeOps host to finish signing in."
		}
		writeError(w, http.StatusBadGateway, message)
		return
	}
	if authURL == "" {
		if connectErr != nil {
			outcome = "Connect command failed"
			detail = connectErr.Error()
			operationErr = connectErr
			message := fmt.Sprintf("connect remote access: %v", connectErr)
			if connectDeadlineErr != nil {
				outcome = "Connect command timed out"
				message = "Tailscale did not finish connecting within 20 seconds. Check the Tailscale app on the HomeOps host, then try again."
			}
			writeError(w, http.StatusBadGateway, message)
			return
		}
		if err != nil {
			outcome = "Could not check connection status"
			detail = err.Error()
			operationErr = err
			writeError(w, http.StatusBadGateway, fmt.Sprintf("check remote access status: %v", err))
			return
		}
		message := fmt.Sprintf("%s is not connected and did not return a sign-in link", remote.Meta().DisplayName)
		if remote.Meta().ID == "tailscale" {
			message = "Tailscale is not connected and did not return a sign-in link. Make sure Tailscale is running on the HomeOps host, then try again."
		}
		outcome = "Not connected; no sign-in link returned"
		detail = message
		operationErr = errors.New(message)
		writeError(w, http.StatusBadGateway, message)
		return
	}
	outcome = "Sign-in required"
	detail = "A sign-in URL was returned; URL omitted from logs"
	if connectDeadlineErr != nil {
		detail = "Connect command exceeded its 20-second limit; a sign-in URL was returned and is omitted from logs"
		operationErr = connectDeadlineErr
	} else {
		operationErr = nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"online":  false,
		"authUrl": authURL,
	})
}

func (s *Server) networkRemoteAccess(r *http.Request) (spi.RemoteAccessProvider, error) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	s.mu.RLock()
	remote := s.deps.RemoteAccess
	s.mu.RUnlock()
	if providerID != "" {
		if s.deps.Registry != nil {
			prov, err := s.resolveProvider(r.Context(), spi.CategoryRemoteAccess, providerID)
			if err != nil {
				return nil, err
			}
			var ok bool
			remote, ok = prov.(spi.RemoteAccessProvider)
			if !ok {
				return nil, fmt.Errorf("provider %q does not support remote access", providerID)
			}
		} else if remote == nil || remote.Meta().ID != providerID {
			return nil, fmt.Errorf("remote access provider %q not found", providerID)
		}
	}
	if remote == nil {
		return nil, errors.New("no RemoteAccessProvider configured")
	}
	return remote, nil
}

func (s *Server) handleNetworkDisconnect(w http.ResponseWriter, r *http.Request) {
	remote, err := s.networkRemoteAccess(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := remote.Disconnect(r.Context()); err != nil {
		s.recordRemoteAccessLog(r, remote.Meta().ID, "disconnect", "Disconnect failed", err.Error(), err)
		writeError(w, http.StatusBadGateway, fmt.Sprintf("disconnect remote access: %v", err))
		return
	}
	s.recordRemoteAccessLog(r, remote.Meta().ID, "disconnect", "Disconnected", "Disconnect command completed", nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"disconnected": true,
		"providerId":   remote.Meta().ID,
	})
}

func (s *Server) handleNetworkLogout(w http.ResponseWriter, r *http.Request) {
	remote, err := s.networkRemoteAccess(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logout, ok := remote.(spi.RemoteAccessLogout)
	if !ok {
		writeError(w, http.StatusNotImplemented, "this remote access provider does not support logout")
		return
	}
	if err := logout.Logout(r.Context()); err != nil {
		s.recordRemoteAccessLog(r, remote.Meta().ID, "logout", "Log out failed", err.Error(), err)
		writeError(w, http.StatusBadGateway, fmt.Sprintf("log out of remote access: %v", err))
		return
	}
	s.recordRemoteAccessLog(r, remote.Meta().ID, "logout", "Logged out", "Logout command completed", nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"loggedOut":  true,
		"providerId": remote.Meta().ID,
	})
}

func (s *Server) handleNetworkStart(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	s.mu.RLock()
	remote := s.deps.RemoteAccess
	s.mu.RUnlock()
	if providerID != "" && s.deps.Registry != nil {
		prov, err := s.resolveProvider(r.Context(), spi.CategoryRemoteAccess, providerID)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		var ok bool
		remote, ok = prov.(spi.RemoteAccessProvider)
		if !ok {
			writeError(w, http.StatusBadRequest, "provider does not support remote access")
			return
		}
	} else if providerID != "" && remote != nil && remote.Meta().ID != providerID {
		writeError(w, http.StatusNotFound, "remote access provider not found")
		return
	}
	if remote == nil {
		writeError(w, http.StatusBadRequest, "no RemoteAccessProvider configured")
		return
	}
	starter, ok := remote.(spi.RemoteAccessServiceStarter)
	if !ok {
		writeError(w, http.StatusNotImplemented, "this remote access provider cannot start a host service")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := starter.StartService(ctx); err != nil {
		s.recordRemoteAccessLog(r, remote.Meta().ID, "start_service", "Service start failed", err.Error(), err)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.recordRemoteAccessLog(r, remote.Meta().ID, "start_service", "Service started", "Service start command completed", nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"started":    true,
		"providerId": remote.Meta().ID,
	})
}

func (s *Server) handleIngressStart(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.PathValue("id"))
	if providerID == "" {
		providerID = "caddy"
	}
	var ing spi.IngressProvider
	s.mu.RLock()
	ing = s.deps.Ingress
	s.mu.RUnlock()
	if s.deps.Registry != nil {
		if prov, err := s.resolveProvider(r.Context(), spi.CategoryIngress, providerID); err == nil {
			if ip, ok := prov.(spi.IngressProvider); ok {
				ing = ip
			}
		}
	}
	type ingressStarter interface {
		StartService(context.Context) error
		Meta() spi.ProviderMeta
	}
	starter, ok := ing.(ingressStarter)
	if !ok {
		writeError(w, http.StatusBadRequest, "provider does not support service start")
		return
	}
	if err := starter.StartService(r.Context()); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providerId": starter.Meta().ID, "started": true})
}

func (s *Server) handleDetectPublicIP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.ipify.org", nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("detect public IP: %v", err))
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("read public IP response: %v", err))
		return
	}
	ipStr := strings.TrimSpace(string(body))
	if net.ParseIP(ipStr) == nil || resp.StatusCode >= 400 {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("unexpected public IP response %q", ipStr))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"publicIp": ipStr})
}

func (s *Server) handleWifiStatus(w http.ResponseWriter, r *http.Request) {
	appID := strings.TrimSpace(r.URL.Query().Get("appId"))
	port, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("port")))

	lanIP := ""
	bridgeActive := false
	if s.deps.Reconciler != nil {
		if appID != "" && s.deps.Store != nil {
			if appRec, err := s.deps.Store.GetApp(r.Context(), appID); err == nil &&
				appRec.AccessMode == string(spi.AccessWiFiLAN) &&
				appRec.Status != "stopped" {
				targetPort := port
				if targetPort <= 0 {
					targetPort = appRec.HostPort
				}
				if targetPort > 0 {
					if res, recErr := s.deps.Reconciler.Reconcile(r.Context(), reconciler.ReconcileInput{
						AppID:        appRec.ID,
						AccessMode:   spi.AccessWiFiLAN,
						UpstreamPort: targetPort,
					}); recErr == nil && res.URL != "" && res.URL != appRec.URL {
						appRec.URL = res.URL
						_ = s.deps.Store.SaveApp(r.Context(), appRec)
					}
				}
			}
		}
		lanIP = s.deps.Reconciler.DetectLANIP()
		if appID != "" {
			bridgeActive = s.deps.Reconciler.HasLANBridge(appID)
		}
	}

	daemonAddr := strings.TrimSpace(s.deps.ListenAddr)
	if daemonAddr == "" {
		daemonAddr = "127.0.0.1:8080"
	}
	daemonHost, daemonPort, _ := net.SplitHostPort(daemonAddr)
	daemonWifiReady := daemonHost == "" || daemonHost == "0.0.0.0" || daemonHost == "::" || (lanIP != "" && daemonHost == lanIP)

	localReachable := false
	lanReachable := false
	if port > 0 {
		if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 350*time.Millisecond); err == nil {
			localReachable = true
			_ = c.Close()
		}
		if lanIP != "" {
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(lanIP, strconv.Itoa(port)), 350*time.Millisecond); err == nil {
				lanReachable = true
				_ = c.Close()
			}
		}
	}

	wifiURL := ""
	if lanIP != "" && port > 0 {
		wifiURL = fmt.Sprintf("http://%s:%d", lanIP, port)
	}
	daemonWifiURL := ""
	if lanIP != "" && daemonPort != "" {
		daemonWifiURL = fmt.Sprintf("http://%s:%s", lanIP, daemonPort)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"lanIp":           lanIP,
		"daemonAddr":      daemonAddr,
		"daemonWifiReady": daemonWifiReady,
		"daemonWifiUrl":   daemonWifiURL,
		"appId":           appID,
		"port":            port,
		"localReachable":  localReachable,
		"lanReachable":    lanReachable,
		"bridgeActive":    bridgeActive,
		"wifiUrl":         wifiURL,
	})
}

type firewallRuleRequest struct {
	Ports []int  `json:"ports"`
	Name  string `json:"name"`
}

func (s *Server) firewallRunner() func(ctx context.Context, name string, args ...string) ([]byte, error) {
	if s.deps.FirewallRunner != nil {
		return s.deps.FirewallRunner
	}
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	}
}

func (s *Server) handleCheckFirewallRule(w http.ResponseWriter, r *http.Request) {
	ruleName := sanitizeFirewallRuleName(r.URL.Query().Get("name"))
	runner := s.firewallRunner()
	exists := false
	switch runtime.GOOS {
	case "windows":
		cmd := fmt.Sprintf(
			"if (Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Where-Object { $_.Enabled -eq 'True' -and $_.Action -eq 'Allow' }) { 'EXISTS' }",
			ruleName,
		)
		out, err := runner(r.Context(), "powershell", "-NoProfile", "-NonInteractive", "-Command", cmd)
		if err == nil && strings.Contains(string(out), "EXISTS") {
			exists = true
		}
	case "linux":
		if _, err := exec.LookPath("ufw"); err == nil {
			out, err := runner(r.Context(), "ufw", "status")
			if err == nil && strings.Contains(string(out), "ALLOW") {
				exists = true
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exists": exists,
		"name":   ruleName,
		"os":     runtime.GOOS,
	})
}

func (s *Server) handleApplyFirewallRule(w http.ResponseWriter, r *http.Request) {
	s.runFirewallMutation(w, r, false)
}

func (s *Server) handleRemoveFirewallRule(w http.ResponseWriter, r *http.Request) {
	s.runFirewallMutation(w, r, true)
}

func (s *Server) runFirewallMutation(w http.ResponseWriter, r *http.Request, remove bool) {
	var req firewallRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if req.Name == "" {
		req.Name = r.URL.Query().Get("name")
	}
	ports := make([]int, 0, len(req.Ports))
	for _, p := range req.Ports {
		if p > 0 && p <= 65535 {
			ports = append(ports, p)
		}
	}
	if len(ports) == 0 {
		ports = []int{8080}
	}
	ruleName := sanitizeFirewallRuleName(req.Name)
	portStrs := make([]string, len(ports))
	for i, p := range ports {
		portStrs[i] = strconv.Itoa(p)
	}
	portCSV := strings.Join(portStrs, ",")
	runner := s.firewallRunner()

	var (
		bin     string
		args    []string
		display string
	)
	switch runtime.GOOS {
	case "windows":
		var psRule string
		if remove {
			psRule = fmt.Sprintf("Remove-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue; exit 0", ruleName)
		} else {
			psRule = fmt.Sprintf(
				"Remove-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue; New-NetFirewallRule -DisplayName '%s' -Direction Inbound -Protocol TCP -LocalPort %s -Action Allow -Profile Private,Public -ErrorAction Stop | Out-Null",
				ruleName,
				ruleName,
				portCSV,
			)
		}
		display = psRule
		bin = "powershell"
		encodedRule := encodePowerShellCommand(psRule)
		elevateCmd := fmt.Sprintf(
			"$ErrorActionPreference = 'Stop'; try { $p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile','-NonInteractive','-EncodedCommand','%s'; if ($null -eq $p) { Write-Error 'Elevation cancelled'; exit 1 }; exit $p.ExitCode } catch { Write-Error $_.Exception.Message; exit 1 }",
			encodedRule,
		)
		args = []string{"-NoProfile", "-NonInteractive", "-Command", elevateCmd}
	case "linux":
		if _, err := exec.LookPath("ufw"); err == nil {
			bin = "ufw"
			if remove {
				args = []string{"delete", "allow", portStrs[0] + "/tcp"}
				display = fmt.Sprintf("sudo ufw delete allow %s/tcp", portStrs[0])
			} else {
				args = []string{"allow", portStrs[0] + "/tcp"}
				display = fmt.Sprintf("sudo ufw allow %s/tcp", portStrs[0])
			}
		} else {
			bin = "firewall-cmd"
			if remove {
				args = []string{"--remove-port=" + portStrs[0] + "/tcp", "--permanent"}
				display = fmt.Sprintf("sudo firewall-cmd --remove-port=%s/tcp --permanent", portStrs[0])
			} else {
				args = []string{"--add-port=" + portStrs[0] + "/tcp", "--permanent"}
				display = fmt.Sprintf("sudo firewall-cmd --add-port=%s/tcp --permanent", portStrs[0])
			}
		}
	default:
		writeError(w, http.StatusBadRequest, "automatic firewall rules are not supported on "+runtime.GOOS)
		return
	}

	out, err := runner(r.Context(), bin, args...)
	action := "network.firewall.apply"
	verb := "Apply"
	if remove {
		action = "network.firewall.remove"
		verb = "Remove"
	}
	s.recordAudit(r, "api", action, "", verb+" firewall rule "+ruleName+" for ports "+portCSV, err)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		writeError(w, http.StatusBadRequest, fmt.Sprintf("firewall rule failed (%s): %s", display, msg))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"applied": !remove,
		"removed": remove,
		"os":      runtime.GOOS,
		"ports":   ports,
		"name":    ruleName,
		"command": display,
	})
}

func encodePowerShellCommand(script string) string {
	u16 := utf16.Encode([]rune(script))
	raw := make([]byte, len(u16)*2)
	for i, v := range u16 {
		raw[i*2] = byte(v)
		raw[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func sanitizeFirewallRuleName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "HomeOps Wi-Fi"
	}
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "HomeOps Wi-Fi"
	}
	return out
}

func (s *Server) handleRemoteAccessStatus(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	status := s.syncRemoteDaemonBridge(r.Context(), providerID)
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) syncRemoteDaemonBridge(ctx context.Context, requestedID string) reconciler.RemoteDaemonStatus {
	s.mu.RLock()
	remote := s.deps.RemoteAccess
	rec := s.deps.Reconciler
	listenAddr := s.deps.ListenAddr
	s.mu.RUnlock()

	if rec == nil {
		return reconciler.RemoteDaemonStatus{}
	}

	exposeEnabled := false
	enabledID := ""
	if s.deps.Store != nil {
		if cfgs, err := s.deps.Store.ListProviderConfigs(ctx); err == nil {
			for _, c := range cfgs {
				if c.Category != string(spi.CategoryRemoteAccess) || !c.Enabled {
					continue
				}
				if requestedID != "" && c.ID != requestedID {
					continue
				}
				enabledID = c.ID
				exposeEnabled = true
				break
			}
		}
	}

	if requestedID != "" && s.deps.Registry != nil {
		if prov, err := s.resolveProvider(ctx, spi.CategoryRemoteAccess, requestedID); err == nil {
			if rp, ok := prov.(spi.RemoteAccessProvider); ok {
				remote = rp
			}
		}
	} else if enabledID != "" && s.deps.Registry != nil && (remote == nil || remote.Meta().ID != enabledID) {
		if prov, err := s.resolveProvider(ctx, spi.CategoryRemoteAccess, enabledID); err == nil {
			if rp, ok := prov.(spi.RemoteAccessProvider); ok {
				remote = rp
			}
		}
	}

	if exposeEnabled {
		if exposer, ok := remote.(spi.RemoteDaemonExposer); ok {
			exposeEnabled = exposer.ExposeDaemonEnabled()
		}
	}
	return rec.SyncDaemonRemoteBridge(ctx, remote, exposeEnabled, listenAddr)
}

func (s *Server) hostsManager() reconciler.HostsManager {
	if s.deps.Hosts != nil {
		return s.deps.Hosts
	}
	return reconciler.NewOSHostsManager("")
}

func (s *Server) handleGetHostsEntry(w http.ResponseWriter, r *http.Request) {
	hm := s.hostsManager()
	hostname := strings.TrimSpace(r.URL.Query().Get("hostname"))
	if hostname == "" {
		writeJSON(w, http.StatusOK, reconciler.HostsEntryStatus{HostsPath: hm.Path()})
		return
	}
	st, err := hm.Inspect(hostname)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

type hostsEntryRequest struct {
	Action   string `json:"action"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	AppID    string `json:"appId"`
}

func (s *Server) handleUpdateHostsEntry(w http.ResponseWriter, r *http.Request) {
	var req hostsEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	hm := s.hostsManager()
	var (
		st  reconciler.HostsEntryStatus
		err error
	)
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "add", "":
		ip := strings.TrimSpace(req.IP)
		if ip == "" {
			ip = "127.0.0.1"
		}
		st, err = hm.Upsert(ip, req.Hostname, req.AppID)
	case "remove":
		st, err = hm.Remove(req.Hostname, req.AppID)
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unsupported hosts action %q", req.Action))
		return
	}
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, os.ErrPermission) {
			code = http.StatusForbidden
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleTrustRoot(w http.ResponseWriter, r *http.Request) {
	providerID := strings.TrimSpace(r.URL.Query().Get("providerId"))
	var crt spi.CertProvider
	if providerID != "" {
		if p, err := s.resolveProvider(r.Context(), spi.CategoryCert, providerID); err == nil {
			crt, _ = p.(spi.CertProvider)
		}
	}
	if crt == nil {
		s.mu.RLock()
		crt = s.deps.Cert
		s.mu.RUnlock()
	}
	if crt == nil {
		writeError(w, http.StatusBadRequest, "no CertProvider configured")
		return
	}
	pemBytes, err := crt.ExportTrustRoot(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="homeops-root-ca.crt"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pemBytes)
}

func (s *Server) extractAndStoreSecrets(
	ctx context.Context,
	cat spi.ProviderCategory,
	id string,
	schemaRaw json.RawMessage,
	settings map[string]any,
) (map[string]any, error) {
	nonSecret := make(map[string]any, len(settings))
	secretFields := make(map[string]bool)

	var schemaObj struct {
		Properties map[string]struct {
			Format string `json:"format"`
		} `json:"properties"`
	}
	if len(schemaRaw) > 0 && json.Unmarshal(schemaRaw, &schemaObj) == nil {
		for k, prop := range schemaObj.Properties {
			if prop.Format == "secret" {
				secretFields[k] = true
			}
		}
	}

	for k, v := range settings {
		if secretFields[k] {
			if strVal, ok := v.(string); ok && strings.TrimSpace(strVal) != "" {
				secretKey := fmt.Sprintf("providers.%s.%s.%s", cat, id, k)
				if err := s.deps.Secrets.Set(ctx, secretKey, strVal); err != nil {
					return nil, err
				}
			}
			continue
		}
		nonSecret[k] = v
	}

	// Preserve existing non-secret settings if omitted on partial update.
	if existing, err := s.deps.Store.ListProviderConfigs(ctx); err == nil {
		for _, pc := range existing {
			if pc.Category == string(cat) && pc.ID == id {
				for k, prevVal := range pc.Settings {
					if _, present := nonSecret[k]; !present {
						nonSecret[k] = prevVal
					}
				}
			}
		}
	}
	return nonSecret, nil
}

func (s *Server) activateConfiguredProvider(cat spi.ProviderCategory, id string, enabled bool, prov spi.Provider, nonSecret map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	baseDomain, _ := nonSecret["baseDomain"].(string)
	baseDomain = strings.TrimSpace(baseDomain)

	switch cat {
	case spi.CategoryAuth:
		if ap, ok := prov.(spi.AuthProvider); ok && enabled {
			s.deps.Auth = ap
		} else if s.deps.Auth != nil {
			_ = s.deps.Auth.Configure(context.Background(), nonSecret, s.deps.Secrets)
		}
	case spi.CategoryCatalog:
		if cp, ok := prov.(spi.CatalogSource); ok && enabled {
			s.deps.Catalog = cp
		} else if s.deps.Catalog != nil {
			_ = s.deps.Catalog.Configure(context.Background(), nonSecret, s.deps.Secrets)
		}
	case spi.CategoryRuntime:
		if rp, ok := prov.(spi.RuntimeProvider); ok && enabled {
			s.deps.Runtime = rp
		} else if s.deps.Runtime != nil {
			_ = s.deps.Runtime.Configure(context.Background(), nonSecret, s.deps.Secrets)
		}
	case spi.CategoryRemoteAccess:
		if rp, ok := prov.(spi.RemoteAccessProvider); ok {
			if enabled {
				s.deps.RemoteAccess = rp
			}
			if s.deps.Reconciler != nil {
				s.deps.Reconciler.SetRemoteAccessProvider(id, rp, enabled)
			}
		}
		go func() {
			_ = s.syncRemoteDaemonBridge(context.Background(), "")
		}()
	case spi.CategoryIngress:
		if ip, ok := prov.(spi.IngressProvider); ok {
			if enabled {
				s.deps.Ingress = ip
			}
			if s.deps.Reconciler != nil {
				s.deps.Reconciler.SetIngressProvider(id, ip, enabled)
			}
		}
	case spi.CategoryCert:
		if cp, ok := prov.(spi.CertProvider); ok {
			if enabled {
				s.deps.Cert = cp
			}
			if s.deps.Reconciler != nil {
				s.deps.Reconciler.SetCertProvider(id, cp, enabled)
			}
		}
	case spi.CategoryDNS:
		if dp, ok := prov.(spi.DNSProvider); ok {
			if enabled {
				s.deps.DNS = dp
			}
			if s.deps.Reconciler != nil {
				s.deps.Reconciler.SetDNSProvider(id, dp, baseDomain, enabled)
			}
		}
	case spi.CategoryBackup:
		if bp, ok := prov.(spi.BackupProvider); ok && enabled {
			s.deps.Backup = bp
			s.deps.Backups = backups.NewManager(
				s.deps.Platform,
				s.deps.Store,
				s.deps.Secrets,
				bp,
				s.deps.Runtime,
				s.deps.Catalog,
				s.deps.Bus,
			)
		}
	case spi.CategoryNotifier:
		if np, ok := prov.(spi.NotifierProvider); ok && s.deps.Alerts != nil {
			s.deps.Alerts.SetNotifier(id, np, enabled)
		}
	case spi.CategoryAI:
		if ap, ok := prov.(spi.AIProvider); ok {
			if enabled {
				s.deps.AI = ap
			} else if s.deps.AI != nil && s.deps.AI.Meta().ID == id {
				s.deps.AI = nil
			}
		}
	}

	if s.deps.Reconciler != nil && enabled && baseDomain != "" {
		s.deps.Reconciler.SetBaseDomain(baseDomain)
	}
}

func (s *Server) resolveProvider(ctx context.Context, cat spi.ProviderCategory, id string) (spi.Provider, error) {
	prov, err := s.deps.Registry.Create(cat, id)
	if err != nil {
		return nil, err
	}
	configs, err := s.deps.Store.ListProviderConfigs(ctx)
	if err == nil {
		for _, c := range configs {
			if c.Category == string(cat) && c.ID == id {
				_ = prov.Configure(ctx, c.Settings, s.deps.Secrets)
				return prov, nil
			}
		}
	}
	_ = prov.Configure(ctx, map[string]any{}, s.deps.Secrets)
	return prov, nil
}

type loginRequest struct {
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	now := time.Now().UTC()
	if ok, retryAfter := s.authLimiter.allow(ip, now); !ok {
		secs := int(retryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, http.StatusTooManyRequests, "too many failed login attempts; try again later")
		return
	}
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	tok, err := s.deps.Auth.Authenticate(r.Context(), map[string]string{"password": req.Password})
	if err != nil {
		if errors.Is(err, spi.ErrInvalidCredentials) {
			s.authLimiter.recordFailure(ip, now)
			s.recordAudit(r, "auth", "login", "", "login failed", err)
			writeError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.authLimiter.reset(ip)
	s.reloadProvidersFromStore(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}

func (s *Server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	if s.deps.Auth == nil {
		writeError(w, http.StatusServiceUnavailable, "auth provider not configured")
		return
	}
	principal, err := s.deps.Auth.VerifyRequest(r.Context(), extractBearer(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	refresher, ok := s.deps.Auth.(spi.TokenRefresher)
	if !ok {
		writeError(w, http.StatusNotImplemented, "active auth provider does not support token refresh")
		return
	}
	tok, err := refresher.RefreshToken(r.Context(), principal)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}

func (s *Server) reloadProvidersFromStore(ctx context.Context) {
	if s.deps.Store == nil || s.deps.Registry == nil {
		return
	}
	configs, err := s.deps.Store.ListProviderConfigs(ctx)
	if err != nil {
		return
	}
	for _, c := range configs {
		prov, err := s.deps.Registry.Create(spi.ProviderCategory(c.Category), c.ID)
		if err != nil {
			continue
		}
		_ = prov.Configure(ctx, c.Settings, s.deps.Secrets)
		s.activateConfiguredProvider(spi.ProviderCategory(c.Category), c.ID, c.Enabled, prov, c.Settings)
	}
}

type pairingCreateRequest struct {
	Scope      string `json:"scope"`
	TTLSeconds int    `json:"ttlSeconds"`
	BaseURL    string `json:"baseUrl,omitempty"`
}

func (s *Server) handleCreatePairingToken(w http.ResponseWriter, r *http.Request) {
	var req pairingCreateRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	ttl := time.Duration(req.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	tok, err := s.deps.Auth.CreatePairingToken(r.Context(), req.Scope, ttl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	nodeName := "homeops"
	if cfg, cfgErr := s.deps.Store.GetNodeConfig(r.Context()); cfgErr == nil && strings.TrimSpace(cfg.NodeName) != "" {
		nodeName = cfg.NodeName
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" && strings.TrimSpace(r.Host) != "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		baseURL = scheme + "://" + r.Host
	}

	q := url.Values{}
	if baseURL != "" {
		q.Set("url", baseURL)
	}
	q.Set("token", tok)
	q.Set("name", nodeName)
	qrPayload := "homeops://pair?" + q.Encode()

	writeJSON(w, http.StatusOK, map[string]any{
		"pairingToken": tok,
		"expiresInSec": int(ttl.Seconds()),
		"expiresAt":    time.Now().UTC().Add(ttl),
		"nodeName":     nodeName,
		"qrPayload":    qrPayload,
	})
}

type pairExchangeRequest struct {
	PairingToken string `json:"pairingToken"`
	DeviceName   string `json:"deviceName"`
	Platform     string `json:"platform,omitempty"`
}

func (s *Server) handlePairExchange(w http.ResponseWriter, r *http.Request) {
	var req pairExchangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if mgr, ok := s.deps.Auth.(spi.DevicePairingManager); ok {
		tok, rec, err := mgr.ExchangePairingTokenWithMeta(r.Context(), req.PairingToken, req.DeviceName, req.Platform)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"token":    tok,
			"deviceId": rec.ID,
			"device":   rec,
		})
		return
	}
	tok, err := s.deps.Auth.ExchangePairingToken(r.Context(), req.PairingToken, req.DeviceName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": tok,
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	if s.deps.Auth == nil {
		writeError(w, http.StatusServiceUnavailable, "auth provider not configured")
		return
	}
	mgr, ok := s.deps.Auth.(spi.DevicePairingManager)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"devices": []spi.PairedDevice{}})
		return
	}
	devices, err := mgr.ListDevices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	if s.deps.Auth == nil {
		writeError(w, http.StatusServiceUnavailable, "auth provider not configured")
		return
	}
	mgr, ok := s.deps.Auth.(spi.DevicePairingManager)
	if !ok {
		writeError(w, http.StatusNotImplemented, "active auth provider does not manage paired devices")
		return
	}
	id := r.PathValue("id")
	if err := mgr.RevokeDevice(r.Context(), id); err != nil {
		if errors.Is(err, spi.ErrDeviceNotFound) || errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "device not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"revoked": true,
		"id":      id,
	})
}

func (s *Server) handleListWidgets(w http.ResponseWriter, r *http.Request) {
	specs, builtinIDs, err := s.deps.Widgets.ListSpecs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type specView struct {
		store.WidgetSpec
		Builtin bool `json:"builtin"`
	}
	out := make([]specView, 0, len(specs))
	for _, sp := range specs {
		out = append(out, specView{WidgetSpec: sp, Builtin: builtinIDs[sp.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"widgets": out})
}

func (s *Server) handleSaveWidget(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "widget id is required")
		return
	}
	var spec store.WidgetSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	spec.ID = id
	if strings.TrimSpace(spec.Title) == "" {
		writeError(w, http.StatusBadRequest, "widget title is required")
		return
	}
	if strings.TrimSpace(spec.Type) == "" {
		spec.Type = "stat_card"
	}
	if strings.TrimSpace(spec.Span) == "" {
		spec.Span = "1x1"
	}
	if strings.TrimSpace(spec.Source.Kind) == "" {
		spec.Source.Kind = "system_metric"
	}
	if err := s.deps.Store.SaveWidget(r.Context(), spec); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, spec)
}

func (s *Server) handleDeleteWidget(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.deps.Store.DeleteWidget(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "widget not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleWidgetsData(w http.ResponseWriter, r *http.Request) {
	includeDisabled := strings.EqualFold(r.URL.Query().Get("includeDisabled"), "true") || r.URL.Query().Get("includeDisabled") == "1"
	payloads, err := s.deps.Widgets.EvaluateAll(r.Context(), includeDisabled)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"widgets":     payloads,
		"generatedAt": time.Now().UTC(),
	})
}

func (s *Server) handleListBackupTargets(w http.ResponseWriter, r *http.Request) {
	targets, err := s.deps.Store.ListBackupTargets(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": targets})
}

func (s *Server) handleSaveBackupTarget(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup manager not configured")
		return
	}
	var req backups.SaveTargetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	target, err := s.deps.Backups.SaveTarget(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, target)
}

func (s *Server) handleDeleteBackupTarget(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.deps.Store.DeleteBackupTarget(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "backup target not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleSnapshotApp(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup manager not configured")
		return
	}
	appID := strings.TrimSpace(r.PathValue("id"))
	var body struct {
		TargetID string `json:"targetId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	snap, err := s.deps.Backups.SnapshotApp(r.Context(), appID, body.TargetID)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleListAppSnapshots(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup manager not configured")
		return
	}
	appID := strings.TrimSpace(r.PathValue("id"))
	targetID := strings.TrimSpace(r.URL.Query().Get("targetId"))
	snaps, err := s.deps.Backups.ListSnapshots(r.Context(), appID, targetID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func (s *Server) handleRestoreApp(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup manager not configured")
		return
	}
	var req backups.RestoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	res, err := s.deps.Backups.RestoreApp(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTestAlert(w http.ResponseWriter, r *http.Request) {
	if s.deps.Alerts == nil {
		writeError(w, http.StatusServiceUnavailable, "alert dispatcher not configured")
		return
	}
	var req struct {
		Title    string `json:"title"`
		Body     string `json:"body"`
		Severity string `json:"severity"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "HomeOps Test Alert"
	}
	if strings.TrimSpace(req.Body) == "" {
		req.Body = "Notification channel verification succeeded."
	}
	if strings.TrimSpace(req.Severity) == "" {
		req.Severity = "info"
	}
	if err := s.deps.Alerts.Dispatch(r.Context(), spi.Notification{
		Severity: req.Severity,
		Title:    req.Title,
		Body:     req.Body,
	}); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}

func (s *Server) handleAISkills(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"skills": s.deps.Assistant.ListSkills()})
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var req assistant.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	resp, err := s.deps.Assistant.Chat(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAIExecute(w http.ResponseWriter, r *http.Request) {
	var req assistant.ExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	rec, err := s.deps.Assistant.ExecuteConfirmedAction(r.Context(), req)
	s.recordAudit(r, "ai", "ai."+req.Action, req.AppID, "AI confirmed action "+req.Action, err)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleListCatalogSources(w http.ResponseWriter, r *http.Request) {
	sources, err := s.deps.Store.ListCatalogSources(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}

func (s *Server) handleAddCatalogSource(w http.ResponseWriter, r *http.Request) {
	comp, ok := s.deps.Catalog.(*catalog.CompositeCatalog)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "external Git catalogs not supported by active catalog provider")
		return
	}
	var src store.ExternalCatalogSource
	if err := json.NewDecoder(r.Body).Decode(&src); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	saved, err := comp.AddAndSyncSource(r.Context(), src)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSyncCatalogSource(w http.ResponseWriter, r *http.Request) {
	comp, ok := s.deps.Catalog.(*catalog.CompositeCatalog)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "external Git catalogs not supported by active catalog provider")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	synced, err := comp.SyncSource(r.Context(), id)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, synced)
}

func (s *Server) handleDeleteCatalogSource(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if comp, ok := s.deps.Catalog.(*catalog.CompositeCatalog); ok {
		if err := comp.DeleteSource(r.Context(), id); err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, store.ErrNotFound) {
				code = http.StatusNotFound
			}
			writeError(w, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
		return
	}
	if err := s.deps.Store.DeleteCatalogSource(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	list, err := s.deps.Store.ListPlugins(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plugins": list})
}

func (s *Server) handleRegisterPlugin(w http.ResponseWriter, r *http.Request) {
	var req plugins.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	plug, err := s.deps.Plugins.Register(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plug)
}

func (s *Server) handlePingPlugin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	plug, err := s.deps.Plugins.Ping(r.Context(), id)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, store.ErrNotFound) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plug)
}

func (s *Server) handleDeletePlugin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.deps.Store.DeletePlugin(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "plugin not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleCatalogApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.deps.Catalog.ListApps(r.Context(), s.deps.Platform.PlatformArch())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

type importComposeRequest struct {
	AppID       string `json:"appId"`
	ComposeYAML string `json:"composeYaml"`
}

func (s *Server) handleImportCompose(w http.ResponseWriter, r *http.Request) {
	var req importComposeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	parser, ok := s.deps.Catalog.(spi.ComposeParser)
	if !ok || s.deps.Catalog == nil {
		writeError(w, http.StatusNotImplemented, "active catalog provider does not support compose import")
		return
	}
	detail, err := parser.ParseComposeYAML(req.AppID, req.ComposeYAML)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) syncEnabledProvidersToReconciler(ctx context.Context) {
	if s.deps.Reconciler == nil || s.deps.Store == nil || s.deps.Registry == nil {
		return
	}
	cfgs, err := s.deps.Store.ListProviderConfigs(ctx)
	if err != nil {
		return
	}
	for _, pc := range cfgs {
		if !pc.Enabled || spi.ProviderCategory(pc.Category) != spi.CategoryIngress {
			continue
		}
		if s.deps.Reconciler.HasIngressProvider(pc.ID) {
			continue
		}
		if prov, err := s.resolveProvider(ctx, spi.CategoryIngress, pc.ID); err == nil {
			if ip, ok := prov.(spi.IngressProvider); ok {
				s.deps.Reconciler.SetIngressProvider(pc.ID, ip, true)
			}
		}
	}
}

func (s *Server) handleDeployApp(w http.ResponseWriter, r *http.Request) {
	var req orchestrator.DeployRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	s.syncEnabledProvidersToReconciler(r.Context())
	rec, err := s.deps.Orchestrator.Deploy(r.Context(), req)
	s.recordAudit(r, "api", "app.deploy", req.AppID, "Deploy app "+req.AppID, err)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	var (
		apps []store.AppRecord
		err  error
	)
	if s.deps.Orchestrator != nil {
		apps, err = s.deps.Orchestrator.ListApps(r.Context())
	} else {
		apps, err = s.deps.Store.ListApps(r.Context())
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (s *Server) handleGetApp(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	detail, err := s.deps.Orchestrator.GetDetail(r.Context(), appID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handlePatchApp(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	var req orchestrator.PatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	s.syncEnabledProvidersToReconciler(r.Context())
	rec, err := s.deps.Orchestrator.PatchApp(r.Context(), appID, req)
	s.recordAudit(r, "api", "app.patch", appID, "Update app config "+appID, err)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

type appActionRequest struct {
	Action string `json:"action"`
}

func (s *Server) handleAppAction(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	var req appActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	rec, err := s.deps.Orchestrator.Action(r.Context(), appID, req.Action)
	s.recordAudit(r, "api", "app."+req.Action, appID, "App action "+req.Action+" on "+appID, err)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	purge := strings.EqualFold(r.URL.Query().Get("purgeData"), "true")
	err := s.deps.Orchestrator.Delete(r.Context(), appID, purge)
	s.recordAudit(r, "api", "app.delete", appID, "Delete app "+appID, err)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": appID})
}

func (s *Server) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	evCh, unsub := s.deps.Bus.Subscribe(64)
	defer unsub()

	ws, err := upgradeWebSocket(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer func() { _ = ws.Close() }()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		ws.ReadLoop()
		cancel()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-evCh:
			if !ok {
				return
			}
			payload, _ := json.Marshal(ev)
			if err := ws.WriteText(payload); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleLogsWS(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("id")
	if _, err := s.deps.Store.GetApp(r.Context(), appID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "app not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	tail := 100
	if rawTail := r.URL.Query().Get("tail"); rawTail != "" {
		if parsed, err := strconv.Atoi(rawTail); err == nil && parsed > 0 {
			tail = parsed
		}
	}
	follow := !strings.EqualFold(r.URL.Query().Get("follow"), "false")

	ws, err := upgradeWebSocket(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer func() { _ = ws.Close() }()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		ws.ReadLoop()
		cancel()
	}()

	logCh, err := s.deps.Runtime.StreamLogs(ctx, appID, spi.LogOptions{
		Service: r.URL.Query().Get("service"),
		Tail:    tail,
		Follow:  follow,
	})
	if err != nil {
		errJSON, _ := json.Marshal(map[string]string{"error": err.Error()})
		_ = ws.WriteText(errJSON)
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case line, ok := <-logCh:
			if !ok {
				return
			}
			payload, _ := json.Marshal(line)
			if err := ws.WriteText(payload); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleHostMetrics(w http.ResponseWriter, r *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	apps, _ := s.deps.Store.ListApps(r.Context())
	running := 0
	for _, a := range apps {
		if a.Status == "running" {
			running++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"os":          s.deps.Platform.OS(),
		"arch":        s.deps.Platform.Arch(),
		"uptimeSec":   int64(time.Since(s.startedAt).Seconds()),
		"goroutines":  runtime.NumGoroutine(),
		"memAllocMB":  float64(ms.Alloc) / (1024.0 * 1024.0),
		"totalApps":   len(apps),
		"runningApps": running,
	})
}

func isAllowedOrigin(origin string) bool {
	if extra := strings.TrimSpace(os.Getenv("HOMEOPS_CORS_ORIGINS")); extra != "" {
		for _, allowed := range strings.Split(extra, ",") {
			if strings.EqualFold(strings.TrimSpace(allowed), origin) || strings.TrimSpace(allowed) == "*" {
				return true
			}
		}
	}
	return isLoopbackOrigin(origin)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) recordAudit(r *http.Request, source, action, appID, msg string, err error) {
	if s.deps.Store == nil {
		return
	}
	level := "info"
	detail := ""
	if err != nil {
		level = "error"
		detail = err.Error()
		msg = msg + " failed"
	}
	actor := "admin"
	if r != nil {
		if ua := strings.TrimSpace(r.Header.Get("X-HomeOps-Device")); ua != "" {
			actor = ua
		}
	}
	_ = s.deps.Store.AppendLog(context.Background(), store.SystemLogEntry{
		Kind:    "audit",
		Level:   level,
		Source:  source,
		Action:  action,
		AppID:   appID,
		Actor:   actor,
		Message: msg,
		Detail:  detail,
	})
	if err != nil {
		_ = s.deps.Store.AppendLog(context.Background(), store.SystemLogEntry{
			Kind:    "system",
			Level:   "error",
			Source:  source,
			Action:  action,
			AppID:   appID,
			Message: msg,
			Detail:  detail,
		})
	}
}

var (
	remoteAccessURLPattern     = regexp.MustCompile(`https?://[^\s"'<>]+`)
	remoteAccessAuthKeyPattern = regexp.MustCompile(`(?i)(--authkey(?:=|\s+))\S+`)
	tailscaleAuthKeyPattern    = regexp.MustCompile(`\btskey-[A-Za-z0-9_-]+\b`)
)

func redactRemoteAccessLogDetail(detail string) string {
	detail = remoteAccessAuthKeyPattern.ReplaceAllString(detail, "${1}<redacted>")
	detail = tailscaleAuthKeyPattern.ReplaceAllString(detail, "<redacted-auth-key>")
	return remoteAccessURLPattern.ReplaceAllString(detail, "<redacted-url>")
}

func (s *Server) recordRemoteAccessLog(
	r *http.Request,
	providerID, action, message, detail string,
	operationErr error,
) {
	if s.deps.Store == nil {
		return
	}
	level := "info"
	if operationErr != nil {
		level = "error"
	}
	actor := "admin"
	if r != nil {
		if device := strings.TrimSpace(r.Header.Get("X-HomeOps-Device")); device != "" {
			actor = device
		}
	}
	entry := store.SystemLogEntry{
		Kind:    "system",
		Level:   level,
		Source:  "remote_access",
		Action:  action,
		AppID:   providerID,
		Actor:   actor,
		Message: message,
		Detail:  redactRemoteAccessLogDetail(detail),
	}
	if err := s.deps.Store.AppendLog(context.Background(), entry); err != nil {
		log.Printf("persist remote access log (%s/%s): %v", providerID, action, err)
	}
}

func (s *Server) handleListSystemLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 200
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	logs, err := s.deps.Store.ListLogs(
		r.Context(),
		q.Get("kind"),
		q.Get("level"),
		q.Get("appId"),
		limit,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleClearSystemLogs(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if err := s.deps.Store.ClearLogs(r.Context(), kind); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}
