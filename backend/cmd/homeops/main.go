// Command homeops provides the local and remote CLI for managing a homeops node.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/homeops-dev/homeops/internal/buildinfo"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/auth"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	"github.com/homeops-dev/homeops/internal/providers/cert"
	"github.com/homeops-dev/homeops/internal/providers/dns"
	"github.com/homeops-dev/homeops/internal/providers/ingress"
	"github.com/homeops-dev/homeops/internal/providers/registry"
	remoteaccess "github.com/homeops-dev/homeops/internal/providers/remote_access"
	"github.com/homeops-dev/homeops/internal/providers/runtime"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	plat := platform.New()
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "version":
		fmt.Printf("homeops %s (%s)\n", buildinfo.Version, plat.PlatformArch())
	case "preflight":
		runPreflight(plat, args)
	case "init":
		runInit(plat, args)
	case "status":
		runStatus(plat)
	case "providers":
		runProviders(plat)
	case "login":
		runLogin(args)
	case "catalog":
		runCatalog(plat)
	case "apps":
		runAppsList(args)
	case "deploy":
		runDeploy(args)
	case "import-compose":
		runImportCompose(args)
	case "expose-port":
		runExposePort(args)
	case "start", "stop", "restart", "update", "rollback":
		runAppAction(cmd, args)
	case "remove":
		runRemove(args)
	case "dns-zones":
		runDNSZones(args)
	case "network-peers":
		runNetworkPeers(args)
	case "provider-verify":
		runProviderVerify(args)
	case "reset":
		runReset(plat, args)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func runPreflight(plat *platform.Adapter, args []string) {
	fs := flag.NewFlagSet("preflight", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Output report as JSON")
	_ = fs.Parse(args)

	report := plat.Preflight()
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return
	}

	fmt.Printf("Host: %s/%s (container=%v, runtimeReady=%v)\n", report.OS, report.Arch, report.InContainer, report.RuntimeReady)
	for _, c := range report.Checks {
		fmt.Printf("  [%s] %s: %s\n", c.Status, c.Name, c.Detail)
		if c.Remediation != "" {
			fmt.Printf("         -> %s\n", c.Remediation)
		}
	}
}

func runInit(plat *platform.Adapter, args []string) {
	dirs, err := plat.DefaultDirs()
	if err != nil {
		fatal(err)
	}

	fs := flag.NewFlagSet("init", flag.ExitOnError)
	name := fs.String("name", "homelab-node", "Node name")
	dataRoot := fs.String("data-dir", dirs.DataRoot, "Workload data root")
	passphrase := fs.String("passphrase", "", "Vault & admin passphrase (or HOMEOPS_PASSPHRASE)")
	_ = fs.Parse(args)

	pass := nonEmptyStr(*passphrase, os.Getenv("HOMEOPS_PASSPHRASE"))
	if pass == "" {
		fatal(fmt.Errorf("passphrase is required (--passphrase or HOMEOPS_PASSPHRASE)"))
	}

	ctx := context.Background()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(dirs.StateDir, "secrets.enc"))
	if err := vault.Unlock(ctx, pass); err != nil {
		fatal(err)
	}
	st, err := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	if err != nil {
		fatal(err)
	}
	defer st.Close()

	authProv := auth.NewLocalTokenProvider(st, vault)
	if err := authProv.SetAdminPassword(ctx, pass); err != nil {
		fatal(err)
	}

	if err := st.SaveNodeConfig(ctx, store.NodeConfig{
		Initialized: true,
		NodeName:    *name,
		DataRoot:    *dataRoot,
		ConfigDir:   dirs.ConfigDir,
		StateDir:    dirs.StateDir,
	}); err != nil {
		fatal(err)
	}

	fmt.Printf("Initialized node %q (dataRoot=%s, stateDir=%s)\n", *name, *dataRoot, dirs.StateDir)
}

func runStatus(plat *platform.Adapter) {
	dirs, err := plat.DefaultDirs()
	if err != nil {
		fatal(err)
	}
	st, err := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	if err != nil {
		fatal(err)
	}
	defer st.Close()

	cfg, err := st.GetNodeConfig(context.Background())
	if err != nil {
		fatal(err)
	}
	fmt.Printf("Initialized: %v\nNodeName:    %s\nPlatform:    %s\nConfigDir:   %s\nStateDir:    %s\nDataRoot:    %s\n",
		cfg.Initialized, cfg.NodeName, plat.PlatformArch(), dirs.ConfigDir, dirs.StateDir, nonEmptyStr(cfg.DataRoot, dirs.DataRoot))
}

func runProviders(plat *platform.Adapter) {
	dirs, err := plat.DefaultDirs()
	if err != nil {
		fatal(err)
	}
	st, _ := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	vault := secretstore.NewEncryptedFileStore(filepath.Join(dirs.StateDir, "secrets.enc"))
	authProv := auth.NewLocalTokenProvider(st, vault)
	catProv, _ := catalog.NewBuiltinCatalog()
	rtProv := runtime.NewDockerComposeProvider(filepath.Join(dirs.DataRoot, "apps"))

	reg := registry.New()
	_ = reg.Register(func() spi.Provider { return vault })
	_ = reg.Register(func() spi.Provider { return authProv })
	_ = reg.Register(func() spi.Provider { return catProv })
	_ = reg.Register(func() spi.Provider { return rtProv })
	_ = reg.Register(func() spi.Provider { return remoteaccess.NewTailscaleProvider() })
	_ = reg.Register(func() spi.Provider { return ingress.NewCaddyProvider(filepath.Join(dirs.DataRoot, "ingress"), filepath.Join(dirs.DataRoot, "ingress", "certs")) })
	_ = reg.Register(func() spi.Provider { return ingress.NewCloudflareTunnelProvider(filepath.Join(dirs.DataRoot, "ingress")) })
	_ = reg.Register(func() spi.Provider { return cert.NewLocalCAProvider(filepath.Join(dirs.DataRoot, "ingress", "certs")) })
	_ = reg.Register(func() spi.Provider { return cert.NewACMEDNS01Provider(filepath.Join(dirs.DataRoot, "ingress", "certs")) })
	_ = reg.Register(func() spi.Provider { return dns.NewCloudflareProvider() })
	_ = reg.Register(func() spi.Provider { return dns.NewRoute53Provider() })

	for _, m := range reg.ListMeta() {
		fmt.Printf("- [%s] %s (%s v%s)\n", m.Category, m.ID, m.DisplayName, m.Version)
	}
}

func runCatalog(plat *platform.Adapter) {
	catProv, err := catalog.NewBuiltinCatalog()
	if err != nil {
		fatal(err)
	}
	apps, err := catProv.ListApps(context.Background(), plat.PlatformArch())
	if err != nil {
		fatal(err)
	}
	for _, a := range apps {
		fmt.Printf("- %-14s %-16s v%-8s (%s, compatible=%v)\n", a.ID, a.Name, a.Version, a.Category, a.Compatible)
	}
}

func runLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	password := fs.String("password", "", "Admin password (or HOMEOPS_PASSPHRASE)")
	_ = fs.Parse(args)

	pass := nonEmptyStr(*password, os.Getenv("HOMEOPS_PASSPHRASE"))
	if pass == "" {
		fatal(fmt.Errorf("password required (--password or HOMEOPS_PASSPHRASE)"))
	}
	var resp struct {
		Token string `json:"token"`
	}
	callAPI(*server, "", http.MethodPost, "/api/v1/auth/login", map[string]string{"password": pass}, &resp)
	fmt.Println(resp.Token)
}

func runAppsList(args []string) {
	fs := flag.NewFlagSet("apps", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	_ = fs.Parse(args)

	var resp struct {
		Apps []store.AppRecord `json:"apps"`
	}
	callAPI(*server, *token, http.MethodGet, "/api/v1/apps", nil, &resp)
	if len(resp.Apps) == 0 {
		fmt.Println("No apps deployed.")
		return
	}
	for _, a := range resp.Apps {
		fmt.Printf("- %-16s %-10s (%s) %s\n", a.ID, a.Status, a.AccessMode, a.WorkingDir)
	}
}

func runDeploy(args []string) {
	fs := flag.NewFlagSet("deploy", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	name := fs.String("name", "", "Custom app ID override")
	access := fs.String("access", "lan_only", "Access mode (lan_only|tailscale_private|public)")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("usage: homeops deploy <catalog-id>"))
	}

	payload := map[string]any{
		"catalogId":  fs.Arg(0),
		"appId":      *name,
		"accessMode": *access,
	}
	var out store.AppRecord
	callAPI(*server, *token, http.MethodPost, "/api/v1/apps", payload, &out)
	fmt.Printf("Deployed %s (status=%s, dir=%s)\n", out.ID, out.Status, out.WorkingDir)
}

func runImportCompose(args []string) {
	fs := flag.NewFlagSet("import-compose", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	name := fs.String("name", "", "App ID")
	file := fs.String("file", "", "Path to docker-compose.yml")
	_ = fs.Parse(args)
	if *name == "" || *file == "" {
		fatal(fmt.Errorf("usage: homeops import-compose --name <id> --file <compose.yml>"))
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		fatal(err)
	}
	payload := map[string]any{
		"appId":       *name,
		"composeYaml": string(raw),
	}
	var out store.AppRecord
	callAPI(*server, *token, http.MethodPost, "/api/v1/apps", payload, &out)
	fmt.Printf("Imported & deployed %s (status=%s)\n", out.ID, out.Status)
}

func runExposePort(args []string) {
	fs := flag.NewFlagSet("expose-port", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	port := fs.Int("port", 0, "Local host port to expose (1-65535)")
	name := fs.String("name", "", "Display name for the service")
	id := fs.String("id", "", "App ID override")
	access := fs.String("access", "", "Access mode (no_domain|wifi_lan|lan_only|tailscale_private|public)")
	subdomain := fs.String("subdomain", "", "Optional subdomain")
	pathPrefix := fs.String("path-prefix", "", "Optional path prefix (e.g. /myapp)")
	baseDomain := fs.String("base-domain", "", "Optional base domain override")
	_ = fs.Parse(args)
	if *port <= 0 || *port > 65535 {
		fatal(fmt.Errorf("usage: homeops expose-port --port <1-65535> [--name <name>] [--id <id>] [--access <mode>]"))
	}
	payload := map[string]any{
		"sourceType": "host_port",
		"hostPort":   *port,
	}
	if *id != "" {
		payload["appId"] = *id
	}
	if *name != "" {
		payload["name"] = *name
	}
	if *access != "" {
		payload["accessMode"] = *access
	}
	if *subdomain != "" {
		payload["subdomain"] = *subdomain
	}
	if *pathPrefix != "" {
		payload["pathPrefix"] = *pathPrefix
	}
	if *baseDomain != "" {
		payload["baseDomain"] = *baseDomain
	}
	var out store.AppRecord
	callAPI(*server, *token, http.MethodPost, "/api/v1/apps", payload, &out)
	fmt.Printf("Exposed local port %d as %s (status=%s, url=%s)\n", out.HostPort, out.ID, out.Status, out.URL)
}

func runAppAction(action string, args []string) {
	fs := flag.NewFlagSet(action, flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("usage: homeops %s <app-id>", action))
	}
	var out store.AppRecord
	callAPI(*server, *token, http.MethodPost, "/api/v1/apps/"+fs.Arg(0)+"/actions", map[string]string{"action": action}, &out)
	fmt.Printf("%s -> %s (status=%s)\n", out.ID, action, out.Status)
}

func runRemove(args []string) {
	fs := flag.NewFlagSet("remove", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	purge := fs.Bool("purge", false, "Delete persistent app data directory")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("usage: homeops remove <app-id> [--purge]"))
	}
	path := fmt.Sprintf("/api/v1/apps/%s?purgeData=%v", fs.Arg(0), *purge)
	callAPI(*server, *token, http.MethodDelete, path, nil, nil)
	fmt.Printf("Removed %s\n", fs.Arg(0))
}

func runDNSZones(args []string) {
	fs := flag.NewFlagSet("dns-zones", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	_ = fs.Parse(args)

	var resp struct {
		Zones []spi.DNSZone `json:"zones"`
	}
	callAPI(*server, *token, http.MethodGet, "/api/v1/dns/zones", nil, &resp)
	for _, z := range resp.Zones {
		fmt.Printf("- %s (%s)\n", z.Name, z.ID)
	}
}

func runNetworkPeers(args []string) {
	fs := flag.NewFlagSet("network-peers", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	_ = fs.Parse(args)

	var resp struct {
		Identity spi.NodeIdentity `json:"identity"`
		Peers    []spi.PeerInfo   `json:"peers"`
	}
	callAPI(*server, *token, http.MethodGet, "/api/v1/network/peers", nil, &resp)
	fmt.Printf("Self: %s (%s, online=%v)\n", resp.Identity.Hostname, resp.Identity.IP, resp.Identity.Online)
	for _, p := range resp.Peers {
		fmt.Printf("  - %s (%s, online=%v)\n", p.Hostname, p.OS, p.Online)
	}
}

func runProviderVerify(args []string) {
	fs := flag.NewFlagSet("provider-verify", flag.ExitOnError)
	server := fs.String("server", apiBaseURL(), "homeopsd base URL")
	token := fs.String("token", os.Getenv("HOMEOPS_TOKEN"), "Bearer token")
	_ = fs.Parse(args)
	if fs.NArg() < 2 {
		fatal(fmt.Errorf("usage: homeops provider-verify <category> <id>"))
	}
	var out spi.HealthStatus
	path := fmt.Sprintf("/api/v1/providers/%s/%s/verify", fs.Arg(0), fs.Arg(1))
	callAPI(*server, *token, http.MethodPost, path, nil, &out)
	fmt.Printf("%s/%s: %s (%s)\n", fs.Arg(0), fs.Arg(1), out.State, out.Message)
}

type resetOptions struct {
	Scope   string
	DataDir string
	Yes     bool
}

func runReset(plat *platform.Adapter, args []string) {
	dirs, err := plat.DefaultDirs()
	if err != nil {
		fatal(err)
	}
	fs := flag.NewFlagSet("reset", flag.ExitOnError)
	scope := fs.String("scope", "auth", "Reset scope: auth (passphrase/vault), state (state.json + vault), or all-data (full factory reset)")
	dataDir := fs.String("data-dir", "", "Override workload data root to remove in all-data scope")
	yes := fs.Bool("yes", false, "Confirm destructive reset (omit for dry-run preview)")
	_ = fs.Parse(args)

	summary, err := executeReset(dirs, resetOptions{
		Scope:   *scope,
		DataDir: *dataDir,
		Yes:     *yes,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Println(summary)
}

func executeReset(dirs platform.Dirs, opts resetOptions) (string, error) {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope == "" {
		scope = "auth"
	}
	if scope != "auth" && scope != "state" && scope != "all-data" {
		return "", fmt.Errorf("invalid --scope %q (must be auth, state, or all-data)", opts.Scope)
	}

	statePath := filepath.Join(dirs.StateDir, "state.json")
	vaultPath := filepath.Join(dirs.StateDir, "secrets.enc")

	dataRoot := strings.TrimSpace(opts.DataDir)
	if dataRoot == "" {
		dataRoot = dirs.DataRoot
		if st, err := store.OpenJSON(statePath); err == nil {
			if cfg, err := st.GetNodeConfig(context.Background()); err == nil && cfg.DataRoot != "" {
				dataRoot = cfg.DataRoot
			}
			_ = st.Close()
		}
	}

	if !opts.Yes {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("Dry-run preview (pass --yes to execute, scope=%s):\n", scope))
		b.WriteString("  - Remove vault: " + vaultPath + "\n")
		if scope == "auth" {
			b.WriteString("  - Clear auth credentials and set initialized=false in: " + statePath + "\n")
		} else {
			b.WriteString("  - Remove state file: " + statePath + "\n")
		}
		if scope == "all-data" {
			b.WriteString("  - Remove config dir: " + dirs.ConfigDir + "\n")
			b.WriteString("  - Remove workload data root: " + dataRoot + "\n")
		}
		return strings.TrimRight(b.String(), "\n"), nil
	}

	if err := removeIfExists(vaultPath); err != nil {
		return "", err
	}

	switch scope {
	case "auth":
		if _, err := os.Stat(statePath); err == nil {
			ctx := context.Background()
			st, err := store.OpenJSON(statePath)
			if err != nil {
				return "", err
			}
			cfg, _ := st.GetNodeConfig(ctx)
			cfg.Initialized = false
			if err := st.SaveNodeConfig(ctx, cfg); err != nil {
				return "", err
			}
			if err := st.SaveAuthState(ctx, store.AuthState{}); err != nil {
				return "", err
			}
			_ = st.Close()
		}
		return "Auth & vault reset complete (app data preserved). Restart homeopsd and run onboarding or `homeops init`.", nil

	case "state":
		if err := removeIfExists(statePath); err != nil {
			return "", err
		}
		return "Control-plane state and vault removed (workload data preserved).", nil

	case "all-data":
		if err := removeIfExists(statePath); err != nil {
			return "", err
		}
		for _, dir := range []string{dirs.ConfigDir, dirs.StateDir, dataRoot} {
			if strings.TrimSpace(dir) != "" {
				if err := os.RemoveAll(dir); err != nil {
					return "", fmt.Errorf("remove %s: %w", dir, err)
				}
			}
		}
		return "Full factory reset complete (state, vault, config, and workload data removed).", nil
	}
	return "", nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func callAPI(baseURL, token, method, path string, body any, out any) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			fatal(err)
		}
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, strings.TrimRight(baseURL, "/")+path, bodyReader)
	if err != nil {
		fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fatal(fmt.Errorf("API %s %s failed (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw))))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			fatal(err)
		}
	}
}

func apiBaseURL() string {
	return nonEmptyStr(os.Getenv("HOMEOPS_URL"), "http://127.0.0.1:8080")
}

func nonEmptyStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func printUsage() {
	fmt.Println(`homeops CLI

Usage:
  homeops version                               Print version and host OS/arch
  homeops preflight                             Run OS, container socket, and Tailscale checks
  homeops init                                  Initialize node config and encrypted secret vault
  homeops status                                Show current node configuration and storage paths
  homeops providers                             List registered providers
  homeops catalog                               List built-in catalog apps and arch compatibility
  homeops login                                 Authenticate against homeopsd and print JWT
  homeops deploy <catalog-id>                   Deploy an app from the catalog via homeopsd
  homeops import-compose --name <id> --file ... Import and deploy a docker-compose.yml
  homeops expose-port --port <port> [flags]     Expose a custom local port on this PC
  homeops apps                                  List deployed apps
  homeops start|stop|restart|update|rollback <id>
  homeops remove <id> [--purge]                 Stop and remove an app
  homeops dns-zones                             List zones from active DNS provider
  homeops network-peers                         List tailnet node identity and peers
  homeops provider-verify <category> <id>       Run health check on a provider
  homeops reset [--scope auth|state|all-data]   Reset password/vault, state, or all data (--yes to execute)`)
}
