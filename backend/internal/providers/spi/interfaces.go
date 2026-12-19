package spi

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrInvalidCredentials is returned by AuthProvider implementations when credentials fail verification.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrDeviceNotFound is returned when revoking or looking up an unknown paired device.
	ErrDeviceNotFound = errors.New("device not found")
)

// AccessMode controls how an app is exposed across network boundaries.
type AccessMode string

const (
	AccessLANOnly          AccessMode = "lan_only"
	AccessTailscalePrivate AccessMode = "tailscale_private"
	AccessPublic           AccessMode = "public"
	AccessNoDomain         AccessMode = "no_domain"
	AccessWiFiLAN          AccessMode = "wifi_lan"
)

// StackSpec defines the desired state of a deployed workload stack.
type StackSpec struct {
	AppID      string
	WorkingDir string
	ComposeYML string
	Env        map[string]string
}

// AppStatus summarizes container status for a deployed app.
type AppStatus struct {
	AppID      string
	State      string
	Containers []ContainerInfo
}

// ContainerInfo describes a single running or stopped container.
type ContainerInfo struct {
	Name   string
	Image  string
	State  string
	Health string
}

// AppStats reports point-in-time resource consumption for an app.
type AppStats struct {
	AppID      string
	CPUPercent float64
	MemoryMB   float64
}

// LogLine represents a single streamed log line from a container.
type LogLine struct {
	Service   string    `json:"service"`
	Line      string    `json:"line"`
	Timestamp time.Time `json:"timestamp"`
}

// LogOptions configures container log streaming.
type LogOptions struct {
	Service string
	Tail    int
	Follow  bool
}

// RuntimeProvider manages container lifecycle (Docker Compose, Podman, etc.).
type RuntimeProvider interface {
	Provider
	Pull(ctx context.Context, spec StackSpec) error
	Up(ctx context.Context, spec StackSpec) error
	Down(ctx context.Context, appID string) error
	Restart(ctx context.Context, appID string) error
	Status(ctx context.Context, appID string) (AppStatus, error)
	Stats(ctx context.Context, appID string) (AppStats, error)
	StreamLogs(ctx context.Context, appID string, opts LogOptions) (<-chan LogLine, error)
	Exec(ctx context.Context, appID, service string, cmd []string) ([]byte, error)
}

// NodeIdentity identifies the local host on a mesh/VPN overlay.
type NodeIdentity struct {
	NodeID   string `json:"nodeId"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	Online   bool   `json:"online"`
}

// PeerInfo describes another node/device on the remote access mesh.
type PeerInfo struct {
	ID       string   `json:"id"`
	Hostname string   `json:"hostname"`
	IPs      []string `json:"ips"`
	OS       string   `json:"os"`
	Online   bool     `json:"online"`
}

// RemoteAccessProvider manages private overlay networking (Tailscale, WireGuard, etc.).
type RemoteAccessProvider interface {
	Provider
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	AuthURL(ctx context.Context) (string, error)
	NodeIdentity(ctx context.Context) (NodeIdentity, error)
	ListPeers(ctx context.Context) ([]PeerInfo, error)
	ExposeService(ctx context.Context, appID string, localPort int, mode AccessMode) error
}

// RemoteAccessServiceStarter optionally starts the host service for a remote-access provider.
type RemoteAccessServiceStarter interface {
	StartService(ctx context.Context) error
}

// RemoteAccessLogout is an optional capability for providers with a distinct logout action.
type RemoteAccessLogout interface {
	Logout(ctx context.Context) error
}

// RemoteDaemonExposer is an optional capability implemented by RemoteAccessProvider backends
// that support exposing the homeopsd control plane over the overlay network or tunnel.
type RemoteDaemonExposer interface {
	ExposeDaemonEnabled() bool
	DaemonServeHint(daemonPort int) string
}

// RouteSpec defines an ingress reverse proxy mapping.
type RouteSpec struct {
	ID         string
	Hostname   string
	PathPrefix string
	Upstream   string
	Mode       AccessMode
	TLS        bool
}

// IngressProvider manages reverse proxy routes (Caddy, Traefik, Cloudflared).
type IngressProvider interface {
	Provider
	ApplyRoute(ctx context.Context, route RouteSpec) error
	RemoveRoute(ctx context.Context, routeID string) error
	ListRoutes(ctx context.Context) ([]RouteSpec, error)
	Reload(ctx context.Context) error
}

// DNSChallengeSolver presents/cleans TXT records during ACME DNS-01 issuance.
type DNSChallengeSolver interface {
	PresentTXT(ctx context.Context, domain, value string) error
	CleanTXT(ctx context.Context, domain, value string) error
}

// CertStatus reports TLS certificate status for a domain.
type CertStatus struct {
	Domain    string
	Issuer    string
	ExpiresAt time.Time
	Valid     bool
}

// CertProvider manages TLS certificates (ACME DNS-01, Local CA, etc.).
type CertProvider interface {
	Provider
	EnsureCert(ctx context.Context, domains []string, solver DNSChallengeSolver) error
	CertStatus(ctx context.Context, domain string) (CertStatus, error)
	ExportTrustRoot(ctx context.Context) ([]byte, error)
}

// DNSZone represents an available DNS zone.
type DNSZone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DNSRecord represents a DNS record inside a zone.
type DNSRecord struct {
	ID    string `json:"id,omitempty"`
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	TTL   int    `json:"ttl"`
}

// DNSProvider manages DNS records (Cloudflare, Route53, AdGuard local DNS).
type DNSProvider interface {
	Provider
	DNSChallengeSolver
	ListZones(ctx context.Context) ([]DNSZone, error)
	UpsertRecord(ctx context.Context, zone string, record DNSRecord) error
	DeleteRecord(ctx context.Context, zone, recordID string) error
}

// BackupHookSpec defines a command executed inside a container before taking a backup snapshot.
type BackupHookSpec struct {
	Service string   `json:"service"`
	Command []string `json:"command"`
}

// AppRequirementsSpec declares minimum hardware and GPU capabilities for a catalog app.
type AppRequirementsSpec struct {
	MinRAMMB   int      `json:"minRamMb,omitempty"`
	GPU        string   `json:"gpu,omitempty"` // none | optional | required
	GPUVendors []string `json:"gpuVendors,omitempty"`
}

// CatalogAppSummary describes a catalog entry in listing views and deploy forms.
type CatalogAppSummary struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Version          string               `json:"version"`
	Tagline          string               `json:"tagline"`
	Category         string               `json:"category"`
	Architectures    []string             `json:"architectures"`
	Compatible       bool                 `json:"compatible"`
	DefaultPort         int                  `json:"defaultPort,omitempty"`
	DefaultSubdomain    string               `json:"defaultSubdomain,omitempty"`
	SupportsPathRouting *bool                `json:"supportsPathRouting,omitempty"`
	Requirements     *AppRequirementsSpec `json:"requirements,omitempty"`
	BackupHooks      []BackupHookSpec     `json:"backupHooks,omitempty"`
	ConfigSchema     map[string]any       `json:"configSchema,omitempty"`
}

// CatalogAppDetail contains the parsed manifest and compose template for deployment.
type CatalogAppDetail struct {
	CatalogAppSummary
	ComposeTemplate string `json:"composeTemplate"`
}

// CatalogSource discovers and parses deployable app templates.
type CatalogSource interface {
	Provider
	Sync(ctx context.Context) error
	ListApps(ctx context.Context, hostArch string) ([]CatalogAppSummary, error)
	GetApp(ctx context.Context, appID, version string) (CatalogAppDetail, error)
}

// ComposeParser is optionally implemented by CatalogSource providers that parse custom Compose YAML.
type ComposeParser interface {
	ParseComposeYAML(appID, rawYAML string) (CatalogAppDetail, error)
}

// SnapshotInfo describes a point-in-time backup snapshot.
type SnapshotInfo struct {
	ID        string    `json:"id"`
	AppID     string    `json:"appId"`
	CreatedAt time.Time `json:"createdAt"`
	SizeBytes int64     `json:"sizeBytes"`
}

// BackupProvider manages volume/config backups and restores (Restic, Borg, etc.).
type BackupProvider interface {
	Provider
	InitRepo(ctx context.Context, targetCfg map[string]any) error
	Snapshot(ctx context.Context, appID string, paths []string) (SnapshotInfo, error)
	ListSnapshots(ctx context.Context, appID string) ([]SnapshotInfo, error)
	Restore(ctx context.Context, snapshotID, destPath string) error
}

// Notification represents an alert or event message.
type Notification struct {
	Severity  string `json:"severity"` // info | warning | critical
	Title     string `json:"title"`
	Body      string `json:"body"`
	ActionURL string `json:"actionUrl,omitempty"`
}

// NotifierProvider dispatches alerts (ntfy, Discord, Slack, etc.).
type NotifierProvider interface {
	Provider
	Send(ctx context.Context, msg Notification) error
}

// Principal represents an authenticated caller.
type Principal struct {
	Subject string   `json:"subject"`
	Role    string   `json:"role"`
	Scopes  []string `json:"scopes"`
}

// PairedDevice describes a paired mobile or client device managed by an AuthProvider.
type PairedDevice struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Scope      string    `json:"scope"`
	Platform   string    `json:"platform,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt,omitempty"`
}

// AuthProvider verifies requests and issues pairing/session tokens.
type AuthProvider interface {
	Provider
	Authenticate(ctx context.Context, credentials map[string]string) (string, error)
	CreatePairingToken(ctx context.Context, scope string, ttl time.Duration) (string, error)
	ExchangePairingToken(ctx context.Context, token, deviceName string) (string, error)
	VerifyRequest(ctx context.Context, token string) (Principal, error)
}

// AdminPasswordManager is optionally implemented by AuthProviders that support local passphrase initialization.
type AdminPasswordManager interface {
	SetAdminPassword(ctx context.Context, password string) error
}

// TokenRefresher is optionally implemented by AuthProviders that issue refreshed session tokens.
type TokenRefresher interface {
	RefreshToken(ctx context.Context, principal Principal) (string, error)
}

// DevicePairingManager is optionally implemented by AuthProviders that track paired client devices.
type DevicePairingManager interface {
	ExchangePairingTokenWithMeta(ctx context.Context, token, deviceName, platform string) (string, PairedDevice, error)
	ListDevices(ctx context.Context) ([]PairedDevice, error)
	RevokeDevice(ctx context.Context, deviceID string) error
}

// SecretStore encrypts and stores sensitive configuration values.
type SecretStore interface {
	Provider
	SecretReader
	Unlock(ctx context.Context, passphrase string) error
	Set(ctx context.Context, key, plaintext string) error
	Delete(ctx context.Context, key string) error
	ListKeys(ctx context.Context) ([]string, error)
}

// ChatMessage is a single turn in an AI diagnostics conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AIProvider provides optional log/health diagnostics chat.
type AIProvider interface {
	Provider
	Chat(ctx context.Context, messages []ChatMessage) (ChatMessage, error)
}
