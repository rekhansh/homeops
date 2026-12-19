// Package reconciler coordinates RemoteAccess, Ingress, Cert, and DNS providers
// to implement homeops access modes (no_domain, lan_only, tailscale_private, public).
package reconciler

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// Defaults specifies node-wide preferred providers per routing stage.
type Defaults struct {
	DefaultAccessMode string `json:"defaultAccessMode,omitempty"`
	RemoteAccessID    string `json:"remoteAccessId,omitempty"`
	DNSProviderID     string `json:"dnsProviderId,omitempty"`
	IngressID         string `json:"ingressId,omitempty"`
	PrivateCertID     string `json:"privateCertId,omitempty"`
	PublicCertID      string `json:"publicCertId,omitempty"`
	DefaultBaseDomain string `json:"defaultBaseDomain,omitempty"`
	DefaultRouteStyle string `json:"defaultRouteStyle,omitempty"`
	PublicIP          string `json:"publicIp,omitempty"`
}

// ReconcileInput describes desired network routing for an application.
type ReconcileInput struct {
	AppID             string
	Subdomain         string
	PathPrefix        string
	BaseDomain        string
	DNSProviderID     string
	CertProviderID    string
	IngressProviderID string
	RemoteAccessID    string
	AccessMode        spi.AccessMode
	UpstreamPort      int
	PublicIP          string
}

// ReconcileResult describes the effective endpoint and TLS state after reconciliation.
type ReconcileResult struct {
	URL            string `json:"url"`
	Hostname       string `json:"hostname,omitempty"`
	BaseDomain     string `json:"baseDomain,omitempty"`
	DNSProviderID  string `json:"dnsProviderId,omitempty"`
	CertProviderID string `json:"certProviderId,omitempty"`
	TargetIP       string `json:"targetIp,omitempty"`
	TLS            bool   `json:"tls"`
}

// Reconciler holds configured networking/edge providers keyed by ID and reconciles per-app routes.
type Reconciler struct {
	mu               sync.RWMutex
	remoteProviders  map[string]spi.RemoteAccessProvider
	ingressProviders map[string]spi.IngressProvider
	certProviders    map[string]spi.CertProvider
	dnsProviders     map[string]spi.DNSProvider
	dnsDomains       map[string]string
	defaults         Defaults
	baseDomain       string
	publicIP         string
	lanIPFunc        func() string
	lanBridge        PortBridge
}

// New creates a Reconciler seeded with optional initial providers.
func New(
	remote spi.RemoteAccessProvider,
	ing spi.IngressProvider,
	crt spi.CertProvider,
	dns spi.DNSProvider,
) *Reconciler {
	r := &Reconciler{
		remoteProviders:  make(map[string]spi.RemoteAccessProvider),
		ingressProviders: make(map[string]spi.IngressProvider),
		certProviders:    make(map[string]spi.CertProvider),
		dnsProviders:     make(map[string]spi.DNSProvider),
		dnsDomains:       make(map[string]string),
		lanIPFunc:        detectLANIPv4,
		lanBridge:        newLANBridge(),
	}
	r.UpdateProviders(remote, ing, crt, dns)
	return r
}

// SetBaseDomain configures the fallback base domain (e.g. home.example.com).
func (r *Reconciler) SetBaseDomain(domain string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.baseDomain = strings.TrimSuffix(strings.TrimSpace(domain), ".")
}

// SetPublicIP configures an optional public IP used for public DNS records.
func (r *Reconciler) SetPublicIP(ip string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.publicIP = strings.TrimSpace(ip)
}

// SetPortBridge overrides the PortBridge used for Wi-Fi LAN exposure.
func (r *Reconciler) SetPortBridge(b PortBridge) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lanBridge = b
}

// SetDefaults updates the node-wide preferred providers per stage.
func (r *Reconciler) SetDefaults(d Defaults) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.defaults = d
	if clean := strings.TrimSuffix(strings.TrimSpace(d.DefaultBaseDomain), "."); clean != "" {
		r.baseDomain = clean
	}
}

// Defaults returns a copy of the current node-wide routing defaults.
func (r *Reconciler) GetDefaults() Defaults {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.defaults
}

// SetRemoteAccessProvider registers or removes an enabled remote access provider by ID.
func (r *Reconciler) SetRemoteAccessProvider(id string, p spi.RemoteAccessProvider, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !enabled || p == nil {
		delete(r.remoteProviders, id)
		return
	}
	r.remoteProviders[id] = p
	if r.defaults.RemoteAccessID == "" {
		r.defaults.RemoteAccessID = id
	}
}

// SetIngressProvider registers or removes an enabled ingress provider by ID.
func (r *Reconciler) SetIngressProvider(id string, p spi.IngressProvider, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !enabled || p == nil {
		delete(r.ingressProviders, id)
		return
	}
	r.ingressProviders[id] = p
	if r.defaults.IngressID == "" {
		r.defaults.IngressID = id
	}
}

// HasIngressProvider reports whether an enabled ingress provider is registered for id.
func (r *Reconciler) HasIngressProvider(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.ingressProviders[id]
	return ok
}

// SetCertProvider registers or removes an enabled cert provider by ID.
func (r *Reconciler) SetCertProvider(id string, p spi.CertProvider, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !enabled || p == nil {
		delete(r.certProviders, id)
		return
	}
	r.certProviders[id] = p
}

// SetDNSProvider registers or removes an enabled DNS provider and its optional base domain by ID.
func (r *Reconciler) SetDNSProvider(id string, p spi.DNSProvider, baseDomain string, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cleanDomain := strings.TrimSuffix(strings.TrimSpace(baseDomain), ".")
	if !enabled || p == nil {
		delete(r.dnsProviders, id)
		delete(r.dnsDomains, id)
		return
	}
	r.dnsProviders[id] = p
	if cleanDomain != "" {
		r.dnsDomains[id] = cleanDomain
	}
	if r.defaults.DNSProviderID == "" {
		r.defaults.DNSProviderID = id
	}
}

// ListDNSProviders returns a snapshot map of active DNS providers keyed by ID.
func (r *Reconciler) ListDNSProviders() map[string]spi.DNSProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]spi.DNSProvider, len(r.dnsProviders))
	for k, v := range r.dnsProviders {
		out[k] = v
	}
	return out
}

// GetDNSProvider returns an active DNS provider by ID, or falls back to the default active one.
func (r *Reconciler) GetDNSProvider(id string) (spi.DNSProvider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if id != "" {
		p, ok := r.dnsProviders[id]
		return p, ok
	}
	if r.defaults.DNSProviderID != "" {
		if p, ok := r.dnsProviders[r.defaults.DNSProviderID]; ok {
			return p, true
		}
	}
	for _, p := range r.dnsProviders {
		return p, true
	}
	return nil, false
}

// UpdateProviders registers active providers from legacy single-slot calls without wiping siblings unless replaced.
func (r *Reconciler) UpdateProviders(
	remote spi.RemoteAccessProvider,
	ing spi.IngressProvider,
	crt spi.CertProvider,
	dns spi.DNSProvider,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if remote != nil {
		id := nonEmpty(remote.Meta().ID, "default")
		r.remoteProviders[id] = remote
		r.defaults.RemoteAccessID = id
	}
	if ing != nil {
		id := nonEmpty(ing.Meta().ID, "default")
		r.ingressProviders[id] = ing
		r.defaults.IngressID = id
	}
	if crt != nil {
		id := nonEmpty(crt.Meta().ID, "default")
		r.certProviders[id] = crt
		if certSupportsPublicTLS(crt) || id == "acme_dns01" {
			r.defaults.PublicCertID = id
		} else if r.defaults.PrivateCertID == "" {
			r.defaults.PrivateCertID = id
		}
	}
	if dns != nil {
		id := nonEmpty(dns.Meta().ID, "default")
		r.dnsProviders[id] = dns
		r.defaults.DNSProviderID = id
	}
}

// Reconcile applies ingress, certificate, and DNS settings matching input.AccessMode and provider preferences.
func (r *Reconciler) Reconcile(ctx context.Context, in ReconcileInput) (ReconcileResult, error) {
	r.mu.RLock()
	remote := r.pickRemoteLocked(in.RemoteAccessID)
	ing, ingOK := r.pickIngressLocked(in.IngressProviderID)
	dns, dnsID, resolvedDomain, dnsErr := r.pickDNSLocked(in.DNSProviderID, in.BaseDomain, in.AccessMode)
	crt, certID, certErr := r.pickCertLocked(in.CertProviderID, in.AccessMode, dns != nil && resolvedDomain != "")
	pubIP := nonEmpty(strings.TrimSpace(in.PublicIP), r.publicIP)
	lanIPFn := r.lanIPFunc
	r.mu.RUnlock()

	if !ingOK && in.IngressProviderID != "" && in.IngressProviderID != "none" {
		return ReconcileResult{}, fmt.Errorf("ingress provider %q is not enabled", in.IngressProviderID)
	}
	if dnsErr != nil {
		return ReconcileResult{}, dnsErr
	}
	if certErr != nil {
		return ReconcileResult{}, certErr
	}

	port := in.UpstreamPort
	if port <= 0 {
		port = 80
	}
	lanIP := lanIPFn()
	if lanIP == "" {
		lanIP = "127.0.0.1"
	}

	mode := in.AccessMode
	if mode == "" {
		mode = spi.AccessLANOnly
	}

	if mode == spi.AccessWiFiLAN {
		r.removeRouteFromAllLockedFree(ctx, in.AppID)
		if lanIP == "" || lanIP == "127.0.0.1" {
			return ReconcileResult{}, fmt.Errorf("could not detect a non-loopback Wi-Fi/LAN IPv4 address")
		}
		if r.lanBridge != nil {
			if err := r.lanBridge.Ensure(in.AppID, lanIP, port); err != nil {
				return ReconcileResult{}, err
			}
		}
		return ReconcileResult{
			URL:      fmt.Sprintf("http://%s:%d", lanIP, port),
			TargetIP: lanIP,
			TLS:      false,
		}, nil
	}

	pathPrefix := normalizePathPrefix(in.PathPrefix)
	directPortRequested := in.IngressProviderID == "none" || (in.IngressProviderID == "" && r.defaults.IngressID == "none")

	if mode != spi.AccessTailscalePrivate && r.lanBridge != nil {
		r.lanBridge.Stop(in.AppID)
	}

	if mode == spi.AccessNoDomain || (mode == spi.AccessLANOnly && strings.TrimSpace(in.Subdomain) == "" && resolvedDomain == "" && pathPrefix == "") {
		r.removeRouteFromAllLockedFree(ctx, in.AppID)
		return ReconcileResult{
			URL:      fmt.Sprintf("http://%s:%d", lanIP, port),
			TargetIP: lanIP,
			TLS:      false,
		}, nil
	}

	sub := strings.TrimSpace(in.Subdomain)
	if sub == "" {
		sub = in.AppID
	}

	var fqdn, targetIP string
	var tlsEnabled bool
	upstream := "127.0.0.1:" + strconv.Itoa(port)

	switch mode {
	case spi.AccessLANOnly:
		domain := nonEmpty(resolvedDomain, "home.arpa")
		fqdn = sub + "." + domain
		if pathPrefix != "" {
			fqdn = domain
		}
		targetIP = lanIP
		if crt != nil {
			if err := crt.EnsureCert(ctx, []string{fqdn}, dns); err == nil {
				tlsEnabled = true
			}
		}
		if ing != nil {
			if err := ing.ApplyRoute(ctx, spi.RouteSpec{
				ID:         in.AppID,
				Hostname:   fqdn,
				PathPrefix: pathPrefix,
				Upstream:   upstream,
				Mode:       mode,
				TLS:        tlsEnabled,
			}); err != nil {
				return ReconcileResult{}, err
			}
		}
		if dns != nil && resolvedDomain != "" {
			if err := dns.UpsertRecord(ctx, resolvedDomain, spi.DNSRecord{
				Type:  "A",
				Name:  fqdn,
				Value: targetIP,
				TTL:   120,
			}); err != nil {
				return ReconcileResult{}, err
			}
		}

	case spi.AccessTailscalePrivate:
		if remote == nil {
			return ReconcileResult{}, fmt.Errorf("tailscale_private access requires an active RemoteAccessProvider")
		}
		id, err := remote.NodeIdentity(ctx)
		if err != nil {
			return ReconcileResult{}, fmt.Errorf("query tailscale identity: %w", err)
		}
		if !id.Online || id.IP == "" {
			return ReconcileResult{}, fmt.Errorf("tailscale node is offline or has no tailnet IP")
		}
		targetIP = id.IP

		if directPortRequested && port > 0 {
			r.removeRouteFromAllLockedFree(ctx, in.AppID)
			if r.lanBridge != nil {
				if err := r.lanBridge.Ensure(in.AppID, targetIP, port); err != nil {
					return ReconcileResult{}, err
				}
			}
			host := nonEmpty(id.Hostname, targetIP)
			return ReconcileResult{
				URL:      fmt.Sprintf("http://%s:%d", host, port),
				Hostname: host,
				TargetIP: targetIP,
				TLS:      false,
			}, nil
		}

		if r.lanBridge != nil {
			r.lanBridge.Stop(in.AppID)
		}

		if pathPrefix != "" {
			fqdn = nonEmpty(resolvedDomain, id.Hostname)
			if fqdn == "" {
				return ReconcileResult{}, fmt.Errorf("tailscale_private path routing requires baseDomain or MagicDNS hostname")
			}
		} else if resolvedDomain != "" {
			fqdn = sub + "." + resolvedDomain
		} else if id.Hostname != "" {
			fqdn = id.Hostname
		} else {
			return ReconcileResult{}, fmt.Errorf("tailscale_private requires baseDomain or MagicDNS hostname")
		}

		if crt != nil && (dns != nil || resolvedDomain == "") {
			if err := crt.EnsureCert(ctx, []string{fqdn}, dns); err == nil {
				tlsEnabled = true
			}
		}
		if ing != nil {
			if err := ing.ApplyRoute(ctx, spi.RouteSpec{
				ID:         in.AppID,
				Hostname:   fqdn,
				PathPrefix: pathPrefix,
				Upstream:   upstream,
				Mode:       mode,
				TLS:        tlsEnabled,
			}); err != nil {
				return ReconcileResult{}, err
			}
		} else {
			_ = remote.ExposeService(ctx, in.AppID, port, mode)
			tlsEnabled = true
		}
		if dns != nil && resolvedDomain != "" {
			if err := dns.UpsertRecord(ctx, resolvedDomain, spi.DNSRecord{
				Type:  "A",
				Name:  fqdn,
				Value: targetIP,
				TTL:   60,
			}); err != nil {
				return ReconcileResult{}, err
			}
		}

	case spi.AccessPublic:
		if resolvedDomain == "" {
			return ReconcileResult{}, fmt.Errorf("public access mode requires a configured baseDomain")
		}
		fqdn = sub + "." + resolvedDomain
		if pathPrefix != "" {
			fqdn = resolvedDomain
		}
		targetIP = pubIP
		type tunnelTargetProvider interface {
			TunnelCNAMETarget() string
		}
		tunnelTarget := ""
		if tp, ok := ing.(tunnelTargetProvider); ok {
			tunnelTarget = tp.TunnelCNAMETarget()
		}
		isPublicTunnel := ing != nil && (ing.Meta().ID == "cloudflared" || tunnelTarget != "")

		if isPublicTunnel {
			// Cloudflare Tunnel terminates public TLS at the edge without local ACME or Public IP.
			tlsEnabled = true
		} else if crt != nil && dns != nil {
			if err := crt.EnsureCert(ctx, []string{fqdn}, dns); err != nil {
				return ReconcileResult{}, err
			}
			tlsEnabled = true
		}
		if ing != nil {
			if err := ing.ApplyRoute(ctx, spi.RouteSpec{
				ID:         in.AppID,
				Hostname:   fqdn,
				PathPrefix: pathPrefix,
				Upstream:   upstream,
				Mode:       mode,
				TLS:        tlsEnabled,
			}); err != nil {
				return ReconcileResult{}, err
			}
		}
		if dns != nil {
			if isPublicTunnel {
				if tunnelTarget == "" {
					return ReconcileResult{}, fmt.Errorf("public access with Cloudflare Tunnel requires a Tunnel ID or Tunnel Token to create the DNS CNAME record")
				}
				if err := dns.UpsertRecord(ctx, resolvedDomain, spi.DNSRecord{
					Type:  "CNAME",
					Name:  fqdn,
					Value: tunnelTarget,
					TTL:   120,
				}); err != nil {
					return ReconcileResult{}, err
				}
			} else {
				if targetIP == "" {
					return ReconcileResult{}, fmt.Errorf("public access requires a Public IP (set Public IP in Access & Routing → Default App Access) to create the DNS A record")
				}
				if err := dns.UpsertRecord(ctx, resolvedDomain, spi.DNSRecord{
					Type:  "A",
					Name:  fqdn,
					Value: targetIP,
					TTL:   120,
				}); err != nil {
					return ReconcileResult{}, err
				}
			}
		}

	default:
		return ReconcileResult{}, fmt.Errorf("unsupported accessMode %q", mode)
	}

	scheme := "http"
	if tlsEnabled {
		scheme = "https"
	}
	return ReconcileResult{
		URL:            scheme + "://" + fqdn + pathPrefix,
		Hostname:       fqdn,
		BaseDomain:     resolvedDomain,
		DNSProviderID:  dnsID,
		CertProviderID: certID,
		TargetIP:       targetIP,
		TLS:            tlsEnabled,
	}, nil
}

func normalizePathPrefix(raw string) string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	return "/" + trimmed
}

func (r *Reconciler) pickRemoteLocked(requestedID string) spi.RemoteAccessProvider {
	if requestedID != "" {
		return r.remoteProviders[requestedID]
	}
	if r.defaults.RemoteAccessID != "" {
		if p, ok := r.remoteProviders[r.defaults.RemoteAccessID]; ok {
			return p
		}
	}
	for _, p := range r.remoteProviders {
		return p
	}
	return nil
}

func (r *Reconciler) pickIngressLocked(requestedID string) (spi.IngressProvider, bool) {
	if requestedID == "none" {
		return nil, true
	}
	if requestedID != "" {
		p, ok := r.ingressProviders[requestedID]
		return p, ok
	}
	if r.defaults.IngressID != "" {
		if p, ok := r.ingressProviders[r.defaults.IngressID]; ok {
			return p, true
		}
	}
	for _, p := range r.ingressProviders {
		return p, true
	}
	return nil, false
}

func (r *Reconciler) pickDNSLocked(requestedID, overrideDomain string, mode spi.AccessMode) (spi.DNSProvider, string, string, error) {
	cleanOverride := strings.TrimSuffix(strings.TrimSpace(overrideDomain), ".")
	if requestedID == "none" {
		return nil, "", nonEmpty(cleanOverride, r.defaults.DefaultBaseDomain), nil
	}
	if requestedID != "" {
		p, ok := r.dnsProviders[requestedID]
		if !ok {
			return nil, "", "", fmt.Errorf("dns provider %q is not enabled", requestedID)
		}
		dom := nonEmpty(cleanOverride, nonEmpty(r.dnsDomains[requestedID], r.baseDomain))
		return p, requestedID, dom, nil
	}
	// When tailscale_private has no explicit DNS override and no configured DNS domain,
	// allow MagicDNS fallback cleanly unless a default DNS provider has a configured domain.
	if r.defaults.DNSProviderID != "" {
		if p, ok := r.dnsProviders[r.defaults.DNSProviderID]; ok {
			dom := nonEmpty(cleanOverride, nonEmpty(r.dnsDomains[r.defaults.DNSProviderID], r.baseDomain))
			return p, r.defaults.DNSProviderID, dom, nil
		}
	}
	for id, p := range r.dnsProviders {
		dom := nonEmpty(cleanOverride, nonEmpty(r.dnsDomains[id], r.baseDomain))
		return p, id, dom, nil
	}
	_ = mode
	return nil, "", nonEmpty(cleanOverride, r.baseDomain), nil
}

func (r *Reconciler) pickCertLocked(requestedID string, mode spi.AccessMode, hasCustomDNS bool) (spi.CertProvider, string, error) {
	if requestedID == "none" {
		return nil, "", nil
	}
	if requestedID != "" {
		p, ok := r.certProviders[requestedID]
		if !ok {
			return nil, "", fmt.Errorf("cert provider %q is not enabled", requestedID)
		}
		return p, requestedID, nil
	}
	if mode == spi.AccessPublic {
		if r.defaults.PublicCertID != "" {
			if p, ok := r.certProviders[r.defaults.PublicCertID]; ok {
				return p, r.defaults.PublicCertID, nil
			}
		}
		for id, p := range r.certProviders {
			if certSupportsPublicTLS(p) || id == "acme_dns01" {
				return p, id, nil
			}
		}
	}
	if r.defaults.PrivateCertID != "" {
		if p, ok := r.certProviders[r.defaults.PrivateCertID]; ok {
			if (!certRequiresDNS(p) && r.defaults.PrivateCertID != "acme_dns01") || hasCustomDNS {
				return p, r.defaults.PrivateCertID, nil
			}
		}
	}
	for id, p := range r.certProviders {
		if certHasCapability(p, "lan_tls") || id == "local_ca" {
			return p, id, nil
		}
	}
	for id, p := range r.certProviders {
		if (certRequiresDNS(p) || id == "acme_dns01") && !hasCustomDNS && mode != spi.AccessPublic {
			continue
		}
		return p, id, nil
	}
	return nil, "", nil
}

func certHasCapability(p spi.CertProvider, capability string) bool {
	if p == nil {
		return false
	}
	return slices.Contains(p.Meta().Capabilities, capability)
}

func certSupportsPublicTLS(p spi.CertProvider) bool {
	return certHasCapability(p, "public_tls") || certHasCapability(p, "dns01")
}

func certRequiresDNS(p spi.CertProvider) bool {
	return certHasCapability(p, "dns01")
}

func (r *Reconciler) removeRouteFromAllLockedFree(ctx context.Context, appID string) {
	r.mu.RLock()
	list := make([]spi.IngressProvider, 0, len(r.ingressProviders))
	for _, ing := range r.ingressProviders {
		list = append(list, ing)
	}
	r.mu.RUnlock()
	for _, ing := range list {
		_ = ing.RemoveRoute(ctx, appID)
	}
}

// CleanupDNS deletes an obsolete DNS A record if hostname/domain changed or exposure was downgraded.
func (r *Reconciler) CleanupDNS(ctx context.Context, dnsID, baseDomain, hostname string) {
	if strings.TrimSpace(hostname) == "" {
		return
	}
	r.mu.RLock()
	id := dnsID
	if id == "" {
		id = r.defaults.DNSProviderID
	}
	dns := r.dnsProviders[id]
	if dns == nil && id == "" {
		for k, p := range r.dnsProviders {
			id, dns = k, p
			break
		}
	}
	dom := nonEmpty(strings.TrimSuffix(strings.TrimSpace(baseDomain), "."), nonEmpty(r.dnsDomains[id], r.baseDomain))
	r.mu.RUnlock()
	if dns == nil || dom == "" {
		return
	}
	_ = dns.DeleteRecord(ctx, dom, hostname)
}

// Remove cleans up ingress routes and any Wi-Fi LAN bridges for appID.
func (r *Reconciler) Remove(ctx context.Context, appID string) error {
	if r.lanBridge != nil {
		r.lanBridge.Stop(appID)
	}
	r.mu.RLock()
	list := make([]spi.IngressProvider, 0, len(r.ingressProviders))
	for _, ing := range r.ingressProviders {
		list = append(list, ing)
	}
	r.mu.RUnlock()
	for _, ing := range list {
		if err := ing.RemoveRoute(ctx, appID); err != nil {
			return err
		}
	}
	return nil
}

// DetectLANIP returns the host's best non-loopback LAN IPv4 address.
func (r *Reconciler) DetectLANIP() string {
	r.mu.RLock()
	fn := r.lanIPFunc
	r.mu.RUnlock()
	if fn != nil {
		return fn()
	}
	return detectLANIPv4()
}

// HasLANBridge returns true when a Wi-Fi/LAN TCP forwarder is active for appID.
func (r *Reconciler) HasLANBridge(appID string) bool {
	return r.lanBridge != nil && r.lanBridge.HasActive(appID)
}

// StopLANBridge stops any active Wi-Fi/LAN TCP forwarder for appID.
func (r *Reconciler) StopLANBridge(appID string) {
	if r.lanBridge != nil {
		r.lanBridge.Stop(appID)
	}
}

// DaemonRemoteBridgeID identifies the port-bridge entry exposing homeopsd itself on the remote overlay IP.
const DaemonRemoteBridgeID = "__homeopsd_remote__"

// RemoteDaemonStatus describes remote-access connectivity and reachability of homeopsd over any RemoteAccessProvider.
type RemoteDaemonStatus struct {
	ProviderID      string `json:"providerId"`
	ProviderName    string `json:"providerName"`
	Online          bool   `json:"online"`
	OverlayIP       string `json:"overlayIp"`
	Hostname        string `json:"hostname"`
	DaemonPort      int    `json:"daemonPort"`
	ExposeEnabled   bool   `json:"exposeEnabled"`
	BridgeActive    bool   `json:"bridgeActive"`
	DaemonReachable bool   `json:"daemonReachable"`
	DaemonURL       string `json:"daemonUrl"`
	OverlayIPURL    string `json:"overlayIpUrl"`
	ServeCommand    string `json:"serveCommand,omitempty"`
	Error           string `json:"error,omitempty"`
}

// SyncDaemonRemoteBridge ensures homeopsd is reachable over its active RemoteAccessProvider overlay IP when enabled.
func (r *Reconciler) SyncDaemonRemoteBridge(ctx context.Context, remote spi.RemoteAccessProvider, exposeEnabled bool, listenAddr string) RemoteDaemonStatus {
	port := parseDaemonPort(listenAddr)
	host := parseDaemonHost(listenAddr)
	status := RemoteDaemonStatus{
		DaemonPort:    port,
		ExposeEnabled: exposeEnabled,
	}

	if remote == nil {
		r.mu.RLock()
		remote = r.pickRemoteLocked("")
		r.mu.RUnlock()
	}
	if remote == nil {
		r.StopLANBridge(DaemonRemoteBridgeID)
		status.Error = "no remote access provider registered"
		return status
	}

	meta := remote.Meta()
	status.ProviderID = meta.ID
	status.ProviderName = nonEmpty(meta.DisplayName, meta.ID)
	if exposer, ok := remote.(spi.RemoteDaemonExposer); ok {
		status.ServeCommand = exposer.DaemonServeHint(port)
	}

	id, err := remote.NodeIdentity(ctx)
	if err != nil {
		r.StopLANBridge(DaemonRemoteBridgeID)
		status.Error = err.Error()
		return status
	}
	status.Online = id.Online
	status.OverlayIP = strings.TrimSpace(id.IP)
	status.Hostname = strings.TrimSuffix(strings.TrimSpace(id.Hostname), ".")

	if status.OverlayIP != "" {
		status.OverlayIPURL = fmt.Sprintf("http://%s:%d", status.OverlayIP, port)
		if status.Hostname != "" {
			status.DaemonURL = fmt.Sprintf("http://%s:%d", status.Hostname, port)
		} else {
			status.DaemonURL = status.OverlayIPURL
		}
	} else if status.Hostname != "" {
		status.DaemonURL = fmt.Sprintf("https://%s", status.Hostname)
	}

	alreadyWildcard := host == "" || host == "0.0.0.0" || host == "::" || (status.OverlayIP != "" && host == status.OverlayIP)
	if exposeEnabled && status.Online && status.OverlayIP != "" && !alreadyWildcard && r.lanBridge != nil {
		if err := r.lanBridge.Ensure(DaemonRemoteBridgeID, status.OverlayIP, port); err != nil {
			status.Error = err.Error()
		}
	} else if !exposeEnabled || !status.Online || status.OverlayIP == "" {
		r.StopLANBridge(DaemonRemoteBridgeID)
	}

	status.BridgeActive = r.HasLANBridge(DaemonRemoteBridgeID)
	if status.Online && status.OverlayIP != "" && port > 0 {
		if c, dialErr := net.DialTimeout("tcp", net.JoinHostPort(status.OverlayIP, strconv.Itoa(port)), 350*time.Millisecond); dialErr == nil {
			status.DaemonReachable = true
			_ = c.Close()
		}
	}
	return status
}

func parseDaemonHost(listenAddr string) string {
	trimmed := strings.TrimSpace(listenAddr)
	if trimmed == "" {
		return "127.0.0.1"
	}
	host, _, err := net.SplitHostPort(trimmed)
	if err != nil {
		return "127.0.0.1"
	}
	return strings.Trim(host, "[]")
}

func parseDaemonPort(listenAddr string) int {
	trimmed := strings.TrimSpace(listenAddr)
	if trimmed != "" {
		if _, portStr, err := net.SplitHostPort(trimmed); err == nil {
			if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
				return p
			}
		}
	}
	return 8080
}

// CloseBridges stops all active Wi-Fi/LAN TCP forwarders cleanly.
func (r *Reconciler) CloseBridges() {
	if r.lanBridge != nil {
		r.lanBridge.Close()
	}
}

func detectLANIPv4() string {
	// Ask the OS routing table which local interface owns the default outbound route.
	if conn, err := net.DialTimeout("udp4", "1.1.1.1:80", 300*time.Millisecond); err == nil {
		defer conn.Close()
		if udpAddr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			if ip4 := udpAddr.IP.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() {
				return ip4.String()
			}
		}
	}

	ifaces, err := net.Interfaces()
	if err == nil {
		ips := make([]net.IP, 0)
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			lower := strings.ToLower(iface.Name)
			if strings.Contains(lower, "vethernet") ||
				strings.Contains(lower, "wsl") ||
				strings.Contains(lower, "docker") ||
				strings.Contains(lower, "podman") ||
				strings.Contains(lower, "tailscale") ||
				strings.Contains(lower, "virbr") {
				continue
			}
			addrs, addrErr := iface.Addrs()
			if addrErr != nil {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok {
					ips = append(ips, ipNet.IP)
				}
			}
		}
		if ip := pickBestLANIPv4(ips); ip != "" {
			return ip
		}
	}

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok {
			ips = append(ips, ipNet.IP)
		}
	}
	return pickBestLANIPv4(ips)
}

func pickBestLANIPv4(ips []net.IP) string {
	var fallback172, fallbackOther string
	for _, raw := range ips {
		ip4 := raw.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
			continue
		}
		// Prefer standard home/office LAN ranges over Docker/WSL/Podman 172.16-31.x bridges.
		if (ip4[0] == 192 && ip4[1] == 168) || ip4[0] == 10 {
			return ip4.String()
		}
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			if fallback172 == "" {
				fallback172 = ip4.String()
			}
			continue
		}
		if fallbackOther == "" {
			fallbackOther = ip4.String()
		}
	}
	if fallback172 != "" {
		return fallback172
	}
	return fallbackOther
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
