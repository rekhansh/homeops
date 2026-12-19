// Command homeopsd runs the homeops control-plane daemon.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/homeops-dev/homeops/internal/api"
	"github.com/homeops-dev/homeops/internal/buildinfo"
	"github.com/homeops-dev/homeops/internal/core/alerts"
	"github.com/homeops-dev/homeops/internal/core/backups"
	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/orchestrator"
	"github.com/homeops-dev/homeops/internal/core/plugins"
	"github.com/homeops-dev/homeops/internal/core/reconciler"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/ai"
	"github.com/homeops-dev/homeops/internal/providers/auth"
	"github.com/homeops-dev/homeops/internal/providers/backup"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	"github.com/homeops-dev/homeops/internal/providers/cert"
	"github.com/homeops-dev/homeops/internal/providers/dns"
	"github.com/homeops-dev/homeops/internal/providers/ingress"
	"github.com/homeops-dev/homeops/internal/providers/notifier"
	"github.com/homeops-dev/homeops/internal/providers/registry"
	remoteaccess "github.com/homeops-dev/homeops/internal/providers/remote_access"
	"github.com/homeops-dev/homeops/internal/providers/runtime"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

func main() {
	defaultAddr := os.Getenv("HOMEOPS_ADDR")
	if defaultAddr == "" {
		defaultAddr = "127.0.0.1:8080"
	}
	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	flag.Parse()

	ctx := context.Background()
	plat := platform.New()
	dirs, err := plat.DefaultDirs()
	if err != nil {
		log.Fatalf("resolve directories: %v", err)
	}

	st, err := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	if err != nil {
		log.Fatalf("open state store: %v", err)
	}
	defer st.Close()

	vault := secretstore.NewEncryptedFileStore(filepath.Join(dirs.StateDir, "secrets.enc"))
	if pass := os.Getenv("HOMEOPS_PASSPHRASE"); pass != "" {
		if err := vault.Unlock(ctx, pass); err != nil {
			log.Printf("warning: failed to auto-unlock vault from HOMEOPS_PASSPHRASE: %v", err)
		}
	}

	dataRoot := dirs.DataRoot
	if nodeCfg, err := st.GetNodeConfig(ctx); err == nil && nodeCfg.DataRoot != "" {
		dataRoot = nodeCfg.DataRoot
	}

	ingressDir := filepath.Join(dataRoot, "ingress")
	certsDir := filepath.Join(ingressDir, "certs")

	authProv := auth.NewLocalTokenProvider(st, vault)
	builtinCat, err := catalog.NewBuiltinCatalog()
	if err != nil {
		log.Fatalf("load built-in catalog: %v", err)
	}
	catProv := catalog.NewCompositeCatalog(builtinCat, st, filepath.Join(dirs.StateDir, "catalogs"))
	rtProv := runtime.NewDockerComposeProvider(filepath.Join(dataRoot, "apps"))
	podmanProv := runtime.NewPodmanComposeProvider(filepath.Join(dataRoot, "apps"))
	tsProv := remoteaccess.NewTailscaleProvider()
	wgProv := remoteaccess.NewWireGuardProvider()
	caddyProv := ingress.NewCaddyProvider(ingressDir, certsDir)
	traefikProv := ingress.NewTraefikProvider(filepath.Join(ingressDir, "traefik"))
	cloudflaredProv := ingress.NewCloudflareTunnelProvider(ingressDir)
	localCAProv := cert.NewLocalCAProvider(certsDir)
	resticProv := backup.NewResticProvider()
	ntfyProv := notifier.NewNtfyProvider()
	discordProv := notifier.NewDiscordProvider()
	oidcProv := auth.NewOIDCProvider(authProv)
	ollamaProv := ai.NewOllamaProvider()
	openAIProv := ai.NewOpenAICompatibleProvider()
	geminiProv := ai.NewGeminiProvider()
	anthropicProv := ai.NewAnthropicProvider()

	reg := registry.New()
	for _, f := range []registry.Factory{
		func() spi.Provider { return vault },
		func() spi.Provider { return authProv },
		func() spi.Provider { return oidcProv },
		func() spi.Provider { return catProv },
		func() spi.Provider { return rtProv },
		func() spi.Provider { return podmanProv },
		func() spi.Provider { return tsProv },
		func() spi.Provider { return wgProv },
		func() spi.Provider { return caddyProv },
		func() spi.Provider { return traefikProv },
		func() spi.Provider { return cloudflaredProv },
		func() spi.Provider { return localCAProv },
		func() spi.Provider { return cert.NewACMEDNS01Provider(certsDir) },
		func() spi.Provider { return dns.NewCloudflareProvider() },
		func() spi.Provider { return dns.NewRoute53Provider() },
		func() spi.Provider { return resticProv },
		func() spi.Provider { return ntfyProv },
		func() spi.Provider { return discordProv },
		func() spi.Provider { return ollamaProv },
		func() spi.Provider { return openAIProv },
		func() spi.Provider { return geminiProv },
		func() spi.Provider { return anthropicProv },
	} {
		if err := reg.Register(f); err != nil {
			log.Fatalf("register provider: %v", err)
		}
	}

	rec := reconciler.New(tsProv, caddyProv, localCAProv, nil)
	defer rec.CloseBridges()
	if nodeCfg, err := st.GetNodeConfig(ctx); err == nil {
		r := nodeCfg.Routing
		rec.SetDefaults(reconciler.Defaults{
			DefaultAccessMode: r.DefaultAccessMode,
			RemoteAccessID:    r.RemoteAccessID,
			DNSProviderID:     r.DNSProviderID,
			IngressID:         r.IngressID,
			PrivateCertID:     r.PrivateCertID,
			PublicCertID:      r.PublicCertID,
			DefaultBaseDomain: r.DefaultBaseDomain,
			DefaultRouteStyle: r.DefaultRouteStyle,
			PublicIP:          r.PublicIP,
		})
		if r.PublicIP != "" {
			rec.SetPublicIP(r.PublicIP)
		}
	}
	var activeAuth spi.AuthProvider = authProv
	var activeCatalog spi.CatalogSource = catProv
	var activeRuntime spi.RuntimeProvider = rtProv
	var activeIngress spi.IngressProvider = caddyProv
	var activeDNS spi.DNSProvider
	var activeCert spi.CertProvider = localCAProv
	var activeRemote spi.RemoteAccessProvider
	remoteEnabled := false

	if cfgs, err := st.ListProviderConfigs(ctx); err == nil {
		for _, pc := range cfgs {
			if !pc.Enabled {
				continue
			}
			p, err := reg.Create(spi.ProviderCategory(pc.Category), pc.ID)
			if err != nil {
				continue
			}
			_ = p.Configure(ctx, pc.Settings, vault)
			switch spi.ProviderCategory(pc.Category) {
			case spi.CategoryAuth:
				if ap, ok := p.(spi.AuthProvider); ok {
					activeAuth = ap
				}
			case spi.CategoryCatalog:
				if cp, ok := p.(spi.CatalogSource); ok {
					activeCatalog = cp
				}
			case spi.CategoryRuntime:
				if rp, ok := p.(spi.RuntimeProvider); ok {
					activeRuntime = rp
				}
			case spi.CategoryDNS:
				if dp, ok := p.(spi.DNSProvider); ok {
					activeDNS = dp
					bd, _ := pc.Settings["baseDomain"].(string)
					rec.SetDNSProvider(pc.ID, dp, bd, true)
					if bd != "" {
						rec.SetBaseDomain(bd)
					}
				}
			case spi.CategoryCert:
				if cp, ok := p.(spi.CertProvider); ok {
					activeCert = cp
					rec.SetCertProvider(pc.ID, cp, true)
				}
			case spi.CategoryIngress:
				if ip, ok := p.(spi.IngressProvider); ok {
					activeIngress = ip
					rec.SetIngressProvider(pc.ID, ip, true)
				}
			case spi.CategoryRemoteAccess:
				if rp, ok := p.(spi.RemoteAccessProvider); ok {
					if pc.Enabled {
						activeRemote = rp
						remoteEnabled = true
					}
					rec.SetRemoteAccessProvider(pc.ID, rp, true)
				}
			}
		}
	}

	if remoteEnabled && activeRemote != nil {
		expose := true
		if exposer, ok := activeRemote.(spi.RemoteDaemonExposer); ok {
			expose = exposer.ExposeDaemonEnabled()
		}
		remoteStatus := rec.SyncDaemonRemoteBridge(ctx, activeRemote, expose, *addr)
		if remoteStatus.DaemonReachable {
			log.Printf("homeopsd %s remote access ready at %s (%s)", remoteStatus.ProviderName, remoteStatus.DaemonURL, remoteStatus.OverlayIPURL)
		}
	}

	bus := events.NewBus()
	alertDispatcher := alerts.NewDispatcher(bus)
	pluginBridge := plugins.NewBridge(st, vault, bus)
	var activeBackup spi.BackupProvider = resticProv
	var activeAI spi.AIProvider
	if cfgs, err := st.ListProviderConfigs(ctx); err == nil {
		for _, pc := range cfgs {
			if !pc.Enabled {
				continue
			}
			p, err := reg.Create(spi.ProviderCategory(pc.Category), pc.ID)
			if err != nil {
				continue
			}
			_ = p.Configure(ctx, pc.Settings, vault)
			switch spi.ProviderCategory(pc.Category) {
			case spi.CategoryBackup:
				if bp, ok := p.(spi.BackupProvider); ok {
					activeBackup = bp
				}
			case spi.CategoryNotifier:
				if np, ok := p.(spi.NotifierProvider); ok {
					alertDispatcher.SetNotifier(pc.ID, np, true)
				}
			case spi.CategoryAI:
				if ap, ok := p.(spi.AIProvider); ok {
					activeAI = ap
				}
			}
		}
	}

	mgr := orchestrator.NewManager(plat, st, vault, activeCatalog, activeRuntime, bus)
	mgr.SetReconciler(rec)
	backupMgr := backups.NewManager(plat, st, vault, activeBackup, activeRuntime, activeCatalog, bus)

	lastLANIP := syncWiFiLANBridges(ctx, st, rec)

	if activeRemote == nil {
		activeRemote = tsProv
	}

	handler := api.NewServer(api.ServerDeps{
		ListenAddr:   *addr,
		Platform:     plat,
		Store:        st,
		Secrets:      vault,
		Registry:     reg,
		Auth:         activeAuth,
		Catalog:      activeCatalog,
		Runtime:      activeRuntime,
		RemoteAccess: activeRemote,
		Ingress:      activeIngress,
		Cert:         activeCert,
		DNS:          activeDNS,
		Backup:       activeBackup,
		AI:           activeAI,
		Reconciler:   rec,
		Orchestrator: mgr,
		Backups:      backupMgr,
		Alerts:       alertDispatcher,
		Plugins:      pluginBridge,
		Bus:          bus,
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	alertDispatcher.Start(sigCtx)
	pluginBridge.Start(sigCtx)
	backupMgr.StartScheduler(sigCtx, 15*time.Minute)
	go watchLANIPChanges(sigCtx, st, rec, lastLANIP)

	go func() {
		log.Printf("homeopsd %s listening on http://%s (%s)", buildinfo.Version, *addr, plat.PlatformArch())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen error: %v", err)
		}
	}()

	<-sigCtx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func syncWiFiLANBridges(ctx context.Context, st *store.JSONStore, rec *reconciler.Reconciler) string {
	lanIP := rec.DetectLANIP()
	existingApps, err := st.ListApps(ctx)
	if err != nil {
		return lanIP
	}
	for _, a := range existingApps {
		if a.AccessMode != string(spi.AccessWiFiLAN) || a.Status == "stopped" || a.HostPort <= 0 {
			continue
		}
		res, recErr := rec.Reconcile(ctx, reconciler.ReconcileInput{
			AppID:        a.ID,
			AccessMode:   spi.AccessWiFiLAN,
			UpstreamPort: a.HostPort,
		})
		if recErr == nil && res.URL != "" && res.URL != a.URL {
			a.URL = res.URL
			_ = st.SaveApp(ctx, a)
		}
	}
	return lanIP
}

func watchLANIPChanges(ctx context.Context, st *store.JSONStore, rec *reconciler.Reconciler, lastLANIP string) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cur := rec.DetectLANIP()
			if cur != "" && cur != lastLANIP {
				log.Printf("detected LAN IP change (%q -> %q); refreshing Wi-Fi LAN bridges", lastLANIP, cur)
				lastLANIP = syncWiFiLANBridges(ctx, st, rec)
			}
		}
	}
}
