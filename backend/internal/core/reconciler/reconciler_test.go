package reconciler

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/cert"
	"github.com/homeops-dev/homeops/internal/providers/ingress"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type stubRemote struct {
	ip       string
	hostname string
	online   bool
}

func (s stubRemote) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "tailscale", Category: spi.CategoryRemoteAccess, ConfigSchema: json.RawMessage(`{}`)}
}
func (s stubRemote) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s stubRemote) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s stubRemote) Connect(context.Context) error    { return nil }
func (s stubRemote) Disconnect(context.Context) error { return nil }
func (s stubRemote) AuthURL(context.Context) (string, error) {
	return "", nil
}
func (s stubRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{NodeID: "n1", IP: s.ip, Hostname: s.hostname, Online: s.online}, nil
}
func (s stubRemote) ListPeers(context.Context) ([]spi.PeerInfo, error) { return nil, nil }
func (s stubRemote) ExposeService(context.Context, string, int, spi.AccessMode) error {
	return nil
}

type stubDNS struct {
	records []spi.DNSRecord
}

func (s *stubDNS) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "cloudflare", Category: spi.CategoryDNS, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubDNS) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubDNS) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubDNS) PresentTXT(context.Context, string, string) error { return nil }
func (s *stubDNS) CleanTXT(context.Context, string, string) error   { return nil }
func (s *stubDNS) ListZones(context.Context) ([]spi.DNSZone, error) { return nil, nil }
func (s *stubDNS) UpsertRecord(_ context.Context, _ string, rec spi.DNSRecord) error {
	s.records = append(s.records, rec)
	return nil
}
func (s *stubDNS) DeleteRecord(context.Context, string, string) error { return nil }

type stubMultiDNS struct {
	id      string
	records []spi.DNSRecord
	deleted []string
}

func (s *stubMultiDNS) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: s.id, Category: spi.CategoryDNS, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubMultiDNS) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubMultiDNS) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubMultiDNS) PresentTXT(context.Context, string, string) error { return nil }
func (s *stubMultiDNS) CleanTXT(context.Context, string, string) error   { return nil }
func (s *stubMultiDNS) ListZones(context.Context) ([]spi.DNSZone, error) { return nil, nil }
func (s *stubMultiDNS) UpsertRecord(_ context.Context, _ string, rec spi.DNSRecord) error {
	s.records = append(s.records, rec)
	return nil
}
func (s *stubMultiDNS) DeleteRecord(_ context.Context, _ string, name string) error {
	s.deleted = append(s.deleted, name)
	return nil
}

func TestReconcileMultiProviderPerAppRoutingAndCleanup(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	ing := ingress.NewCaddyProvider(tmp+"/ingress", tmp+"/certs")
	ca := cert.NewLocalCAProvider(tmp + "/certs")
	cfDNS := &stubMultiDNS{id: "cloudflare"}
	r53DNS := &stubMultiDNS{id: "route53"}
	remote := stubRemote{ip: "100.64.0.42", hostname: "lab.tailnet.ts.net", online: true}

	rec := New(remote, ing, ca, nil)
	rec.lanIPFunc = func() string { return "192.168.1.50" }
	rec.SetPublicIP("203.0.113.10")
	rec.SetDNSProvider("cloudflare", cfDNS, "pub.example.com", true)
	rec.SetDNSProvider("route53", r53DNS, "corp.internal", true)

	// App 1 exposed publicly via Cloudflare
	resPub, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:         "uptime-kuma",
		Subdomain:     "status",
		DNSProviderID: "cloudflare",
		AccessMode:    spi.AccessPublic,
		UpstreamPort:  3001,
	})
	if err != nil || resPub.URL != "https://status.pub.example.com" || len(cfDNS.records) != 1 {
		t.Fatalf("unexpected public multi-DNS reconcile: (%+v, %v, records=%v)", resPub, err, cfDNS.records)
	}

	// App 2 stays private over Tailscale using Route 53 private domain simultaneously
	resPriv, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:         "vaultwarden",
		Subdomain:     "vault",
		DNSProviderID: "route53",
		AccessMode:    spi.AccessTailscalePrivate,
		UpstreamPort:  8222,
	})
	if err != nil || resPriv.URL != "https://vault.corp.internal" || resPriv.TargetIP != "100.64.0.42" || len(r53DNS.records) != 1 {
		t.Fatalf("unexpected private multi-DNS reconcile: (%+v, %v, records=%v)", resPriv, err, r53DNS.records)
	}

	// App 3 uses LAN-only without touching DNS when dnsProviderId="none"
	resLAN, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:         "filebrowser",
		Subdomain:     "files",
		DNSProviderID: "none",
		AccessMode:    spi.AccessLANOnly,
		UpstreamPort:  8080,
	})
	if err != nil || resLAN.URL != "https://files.home.arpa" || len(cfDNS.records) != 1 || len(r53DNS.records) != 1 {
		t.Fatalf("unexpected LAN reconcile without DNS: (%+v, %v)", resLAN, err)
	}

	rec.CleanupDNS(ctx, "cloudflare", "", "status.pub.example.com")
	if len(cfDNS.deleted) != 1 || cfDNS.deleted[0] != "status.pub.example.com" {
		t.Fatalf("expected CleanupDNS to remove stale DNS record, got %v", cfDNS.deleted)
	}
}

func TestReconcileAllAccessModesAndRemoval(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	ing := ingress.NewCaddyProvider(tmp+"/ingress", tmp+"/certs")
	ca := cert.NewLocalCAProvider(tmp + "/certs")
	dns := &stubDNS{}
	remote := stubRemote{ip: "100.64.0.42", hostname: "lab.tailnet.ts.net", online: true}

	rec := New(remote, ing, ca, dns)
	rec.lanIPFunc = func() string { return "192.168.1.50" }
	rec.SetBaseDomain("home.example.com")
	rec.SetPublicIP("203.0.113.10")

	// 1. Tailscale Private mode
	res, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "vaultwarden",
		Subdomain:    "vault",
		AccessMode:   spi.AccessTailscalePrivate,
		UpstreamPort: 8081,
	})
	if err != nil || res.URL != "https://vault.home.example.com" || res.TargetIP != "100.64.0.42" || !res.TLS {
		t.Fatalf("unexpected tailscale reconcile result: (%+v, %v)", res, err)
	}

	// 2. LAN-only mode
	resLAN, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "uptime-kuma",
		Subdomain:    "status",
		AccessMode:   spi.AccessLANOnly,
		UpstreamPort: 3001,
	})
	if err != nil || resLAN.TargetIP != "192.168.1.50" || !resLAN.TLS {
		t.Fatalf("unexpected LAN reconcile result: (%+v, %v)", resLAN, err)
	}

	// 3. Public mode
	resPub, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "jellyfin",
		Subdomain:    "watch",
		AccessMode:   spi.AccessPublic,
		UpstreamPort: 8096,
	})
	if err != nil || resPub.URL != "https://watch.home.example.com" || resPub.TargetIP != "203.0.113.10" {
		t.Fatalf("unexpected Public reconcile result: (%+v, %v)", resPub, err)
	}

	// 4. No-domain mode removes stale route and returns direct IP:port URL
	resPort, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "jellyfin",
		AccessMode:   spi.AccessNoDomain,
		UpstreamPort: 8096,
	})
	if err != nil || resPort.URL != "http://192.168.1.50:8096" || resPort.TLS {
		t.Fatalf("unexpected no_domain reconcile result: (%+v, %v)", resPort, err)
	}

	// 5. Remove route
	if err := rec.Remove(ctx, "vaultwarden"); err != nil {
		t.Fatalf("Remove() error: %v", err)
	}
	routes, _ := ing.ListRoutes(ctx)
	if len(routes) != 1 || routes[0].ID != "uptime-kuma" {
		t.Fatalf("expected only uptime-kuma route remaining, got %+v", routes)
	}

	// 6. Error guards: offline Tailscale and missing public baseDomain.
	offlineRec := New(stubRemote{online: false}, ing, ca, dns)
	if _, err := offlineRec.Reconcile(ctx, ReconcileInput{
		AppID:      "vault",
		AccessMode: spi.AccessTailscalePrivate,
	}); err == nil {
		t.Fatalf("expected error when Tailscale is offline")
	}
	if _, err := offlineRec.Reconcile(ctx, ReconcileInput{
		AppID:      "web",
		AccessMode: spi.AccessPublic,
	}); err == nil {
		t.Fatalf("expected error when public mode has no baseDomain")
	}

	noPubIPRec := New(remote, ing, ca, dns)
	noPubIPRec.SetBaseDomain("home.example.com")
	if _, err := noPubIPRec.Reconcile(ctx, ReconcileInput{
		AppID:      "web",
		Subdomain:  "web",
		AccessMode: spi.AccessPublic,
	}); err == nil {
		t.Fatalf("expected error when public mode with DNS has no PublicIP configured")
	}
}

func TestPickBestLANIPv4PrefersRealLANOverVirtualAdapters(t *testing.T) {
	ips := []net.IP{
		net.ParseIP("127.0.0.1"),
		net.ParseIP("169.254.12.34"),
		net.ParseIP("172.24.160.1"), // typical WSL / Hyper-V / Podman bridge
		net.ParseIP("192.168.1.42"),
	}
	if got := pickBestLANIPv4(ips); got != "192.168.1.42" {
		t.Fatalf("expected 192.168.1.42, got %q", got)
	}
	onlyBridge := []net.IP{
		net.ParseIP("169.254.1.2"),
		net.ParseIP("172.17.0.1"),
	}
	if got := pickBestLANIPv4(onlyBridge); got != "172.17.0.1" {
		t.Fatalf("expected fallback 172.17.0.1, got %q", got)
	}
}

func TestWiFiLANAccessModeAndBridge(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	ing := ingress.NewCaddyProvider(tmp+"/ingress", tmp+"/certs")
	ca := cert.NewLocalCAProvider(tmp + "/certs")

	rec := New(nil, ing, ca, nil)
	rec.lanIPFunc = func() string { return "127.0.0.1" }
	if _, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "filebrowser",
		AccessMode:   spi.AccessWiFiLAN,
		UpstreamPort: 8082,
	}); err == nil {
		t.Fatalf("expected error when lanIP is loopback-only 127.0.0.1")
	}

	// Verify already-listening LAN address succeeds gracefully in LANBridge.Ensure.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	if err := rec.lanBridge.Ensure("filebrowser", "127.0.0.1", port); err != nil {
		t.Fatalf("expected already-bound port to succeed cleanly, got %v", err)
	}

	// Verify Reconcile returns http://<lanIP>:<port> for AccessWiFiLAN.
	rec.lanBridge = nil
	rec.lanIPFunc = func() string { return "192.168.1.11" }
	res, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "filebrowser",
		AccessMode:   spi.AccessWiFiLAN,
		UpstreamPort: 8082,
	})
	if err != nil || res.URL != "http://192.168.1.11:8082" || res.TargetIP != "192.168.1.11" || res.TLS {
		t.Fatalf("unexpected AccessWiFiLAN result: (%+v, %v)", res, err)
	}
}

type stubPortBridge struct {
	active map[string]string
}

func (s *stubPortBridge) Ensure(appID, ip string, port int) error {
	if s.active == nil {
		s.active = make(map[string]string)
	}
	s.active[appID] = net.JoinHostPort(ip, strconv.Itoa(port))
	return nil
}

func (s *stubPortBridge) HasActive(appID string) bool {
	_, ok := s.active[appID]
	return ok
}

func (s *stubPortBridge) Stop(appID string) {
	delete(s.active, appID)
}

func (s *stubPortBridge) Close() {
	s.active = nil
}

func TestSyncDaemonRemoteBridgeLifecycle(t *testing.T) {
	remote := stubRemote{ip: "100.64.0.10", hostname: "desk.tail.ts.net", online: true}
	rec := New(remote, nil, nil, nil)
	bridge := &stubPortBridge{}
	rec.SetPortBridge(bridge)

	st := rec.SyncDaemonRemoteBridge(context.Background(), remote, true, "127.0.0.1:8080")
	if !st.Online || st.OverlayIP != "100.64.0.10" || !st.BridgeActive || st.DaemonURL != "http://desk.tail.ts.net:8080" || st.ProviderID != "tailscale" {
		t.Fatalf("unexpected remote daemon status when enabled: %+v", st)
	}
	if bridge.active[DaemonRemoteBridgeID] != "100.64.0.10:8080" {
		t.Fatalf("expected bridge target 100.64.0.10:8080, got %+v", bridge.active)
	}

	stOff := rec.SyncDaemonRemoteBridge(context.Background(), remote, false, "127.0.0.1:8080")
	if stOff.BridgeActive {
		t.Fatalf("expected bridge stopped when expose disabled: %+v", stOff)
	}
}

type stubCapCert struct {
	id           string
	capabilities []string
	domains      [][]string
}

func (s *stubCapCert) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           s.id,
		Category:     spi.CategoryCert,
		Capabilities: s.capabilities,
		ConfigSchema: json.RawMessage(`{}`),
	}
}
func (s *stubCapCert) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubCapCert) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubCapCert) EnsureCert(_ context.Context, domains []string, _ spi.DNSChallengeSolver) error {
	s.domains = append(s.domains, domains)
	return nil
}
func (s *stubCapCert) CertStatus(context.Context, string) (spi.CertStatus, error) {
	return spi.CertStatus{Valid: true}, nil
}
func (s *stubCapCert) ExportTrustRoot(context.Context) ([]byte, error) {
	return []byte("-----BEGIN CERTIFICATE-----\nSTUB\n-----END CERTIFICATE-----\n"), nil
}

type stubCapIngress struct {
	id     string
	routes []spi.RouteSpec
}

func (s *stubCapIngress) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: s.id, Category: spi.CategoryIngress, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubCapIngress) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubCapIngress) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubCapIngress) ApplyRoute(_ context.Context, route spi.RouteSpec) error {
	s.routes = append(s.routes, route)
	return nil
}
func (s *stubCapIngress) RemoveRoute(context.Context, string) error { return nil }
func (s *stubCapIngress) ListRoutes(context.Context) ([]spi.RouteSpec, error) {
	return append([]spi.RouteSpec(nil), s.routes...), nil
}
func (s *stubCapIngress) Reload(context.Context) error { return nil }

func TestCapabilityDrivenCertAndIngressSelection(t *testing.T) {
	ctx := context.Background()
	stepCA := &stubCapCert{id: "step_ca", capabilities: []string{"lan_tls", "trust_root_export"}}
	zeroSSL := &stubCapCert{id: "acme_zerossl", capabilities: []string{"public_tls", "dns01"}}
	traefik := &stubCapIngress{id: "traefik"}
	headscale := stubRemote{ip: "100.64.9.9", hostname: "lab.headscale.net", online: true}
	cfDNS := &stubMultiDNS{id: "powerdns"}

	rec := New(headscale, traefik, nil, cfDNS)
	rec.lanIPFunc = func() string { return "192.168.1.90" }
	rec.SetPublicIP("198.51.100.42")
	rec.SetCertProvider("step_ca", stepCA, true)
	rec.SetCertProvider("acme_zerossl", zeroSSL, true)
	rec.SetDNSProvider("powerdns", cfDNS, "home.example.org", true)

	lanRes, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "notes",
		AccessMode:   spi.AccessLANOnly,
		UpstreamPort: 8090,
	})
	if err != nil || !lanRes.TLS || len(stepCA.domains) != 1 || len(zeroSSL.domains) != 0 {
		t.Fatalf("expected LAN mode to pick step_ca by lan_tls capability, got res=%+v err=%v stepCA=%v zeroSSL=%v", lanRes, err, stepCA.domains, zeroSSL.domains)
	}

	pubRes, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:        "notes",
		AccessMode:   spi.AccessPublic,
		UpstreamPort: 8090,
	})
	if err != nil || !pubRes.TLS || len(zeroSSL.domains) != 1 {
		t.Fatalf("expected public mode to pick acme_zerossl by public_tls/dns01 capability, got res=%+v err=%v zeroSSL=%v", pubRes, err, zeroSSL.domains)
	}
	if len(traefik.routes) != 2 {
		t.Fatalf("expected traefik ingress to receive both routes, got %+v", traefik.routes)
	}
}

func TestMeshDirectPortWithoutCaddyAndPathPrefixRouting(t *testing.T) {
	ctx := context.Background()
	remote := stubRemote{ip: "100.64.0.77", hostname: "mesh.tailnet.ts.net", online: true}
	traefik := &stubCapIngress{id: "traefik"}
	cfDNS := &stubMultiDNS{id: "cloudflare"}

	rec := New(remote, traefik, nil, cfDNS)
	bridge := &stubPortBridge{}
	rec.SetPortBridge(bridge)
	rec.SetDefaults(Defaults{DefaultBaseDomain: "apps.example.org"})

	// 1. Private Mesh VPN + Direct Port (IngressProviderID="none") needs NO Caddy.
	directRes, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:             "kuma",
		AccessMode:        spi.AccessTailscalePrivate,
		DNSProviderID:     "none",
		IngressProviderID: "none",
		UpstreamPort:      3001,
	})
	if err != nil || directRes.TLS || directRes.URL != "http://mesh.tailnet.ts.net:3001" {
		t.Fatalf("unexpected direct-port mesh result: (%+v, %v)", directRes, err)
	}
	if len(traefik.routes) != 0 || bridge.active["kuma"] != "100.64.0.77:3001" {
		t.Fatalf("expected zero ingress routes and active overlay bridge, got routes=%+v bridge=%+v", traefik.routes, bridge.active)
	}

	// 2. Path prefix routing uses Caddy + DefaultBaseDomain.
	rec.SetPublicIP("198.51.100.42")
	zeroSSL := &stubCapCert{id: "acme_zerossl", capabilities: []string{"public_tls", "dns01"}}
	rec.SetCertProvider("acme_zerossl", zeroSSL, true)
	pathRes, err := rec.Reconcile(ctx, ReconcileInput{
		AppID:         "kuma",
		PathPrefix:    "status",
		AccessMode:    spi.AccessPublic,
		DNSProviderID: "cloudflare",
		UpstreamPort:  3001,
	})
	if err != nil || pathRes.URL != "https://apps.example.org/status" || len(traefik.routes) != 1 || traefik.routes[0].PathPrefix != "/status" {
		t.Fatalf("unexpected path-prefix reconcile: (%+v, %v, routes=%+v)", pathRes, err, traefik.routes)
	}
}
