package remoteaccess

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type fakeTailscaleRunner struct {
	calls [][]string
	out   []byte
	err   error
}

func (f *fakeTailscaleRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.out, f.err
}

type fakeServiceRunner struct {
	calls [][]string
	out   []byte
	err   error
}

func (f *fakeServiceRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.out, f.err
}

type sequenceTailscaleRunner struct {
	calls   [][]string
	results []struct {
		out []byte
		err error
	}
}

func (f *sequenceTailscaleRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	index := len(f.calls) - 1
	if index >= len(f.results) {
		index = len(f.results) - 1
	}
	return f.results[index].out, f.results[index].err
}

type fakeSecrets map[string]string

func (f fakeSecrets) Get(_ context.Context, key string) (string, error) {
	return f[key], nil
}

func TestTailscaleIdentityPeersAndLifecycle(t *testing.T) {
	ctx := context.Background()
	sample := `{
		"BackendState": "Running",
		"Self": {
			"ID": "self-1",
			"HostName": "desk-lab",
			"DNSName": "desk-lab.tail123.ts.net.",
			"TailscaleIPs": ["100.64.0.10"],
			"Online": true
		},
		"Peer": {
			"nodekey:abc": {
				"ID": "peer-1",
				"HostName": "pixel-9",
				"DNSName": "pixel-9.tail123.ts.net.",
				"TailscaleIPs": ["100.64.0.22"],
				"OS": "android",
				"Online": true
			}
		}
	}`

	fr := &fakeTailscaleRunner{out: []byte(sample)}
	p := &TailscaleProvider{binary: "tailscale", runner: fr}

	if err := p.Configure(ctx, map[string]any{"exposeDaemon": true}, fakeSecrets{
		"providers.remote_access.tailscale.authKey": "tskey-auth-123",
	}); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}

	if err := p.Connect(ctx); err != nil {
		t.Fatalf("Connect() error: %v", err)
	}
	if !slices.Contains(fr.calls[len(fr.calls)-1], "--authkey=tskey-auth-123") {
		t.Fatalf("expected --authkey passed to tailscale up, got %v", fr.calls[len(fr.calls)-1])
	}

	id, err := p.NodeIdentity(ctx)
	if err != nil || id.IP != "100.64.0.10" || id.Hostname != "desk-lab.tail123.ts.net" || !id.Online {
		t.Fatalf("unexpected identity: (%+v, %v)", id, err)
	}

	peers, err := p.ListPeers(ctx)
	if err != nil || len(peers) != 1 || peers[0].Hostname != "pixel-9.tail123.ts.net" {
		t.Fatalf("unexpected peers: (%+v, %v)", peers, err)
	}

	if err := p.ExposeService(ctx, "vaultwarden", 8081, spi.AccessTailscalePrivate); err != nil {
		t.Fatalf("ExposeService() error: %v", err)
	}
	if !slices.Contains(fr.calls[len(fr.calls)-1], "serve") {
		t.Fatalf("expected tailscale serve call, got %v", fr.calls[len(fr.calls)-1])
	}

	if err := p.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect() error: %v", err)
	}
	if got := fr.calls[len(fr.calls)-1]; !slices.Equal(got, []string{"tailscale", "down"}) {
		t.Fatalf("Disconnect() command = %v, want tailscale down", got)
	}
	if err := p.Logout(ctx); err != nil {
		t.Fatalf("Logout() error: %v", err)
	}
	if got := fr.calls[len(fr.calls)-1]; !slices.Equal(got, []string{"tailscale", "logout"}) {
		t.Fatalf("Logout() command = %v, want tailscale logout", got)
	}
	if authURL, err := p.AuthURL(ctx); err != nil || authURL != "" {
		t.Fatalf("AuthURL() after logout = (%q, %v), want no stale sign-in URL", authURL, err)
	}

	// Logged out / AuthURL path -> HealthDegraded.
	fr.out = []byte(`{"BackendState":"NeedsLogin","AuthURL":"https://login.tailscale.com/a/xyz","Self":{"Online":false}}`)
	if url, err := p.AuthURL(ctx); err != nil || url == "" {
		t.Fatalf("expected AuthURL, got (%q, %v)", url, err)
	}
	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health when logged out, got %+v", h)
	}
}

func TestTailscaleBinaryFallbackPathsAndMissingCLIMessage(t *testing.T) {
	if !slices.Contains(defaultTailscalePaths("windows"), `C:\Program Files\Tailscale\tailscale.exe`) {
		t.Fatalf("expected Windows default path to include Program Files Tailscale")
	}
	if !slices.Contains(defaultTailscalePaths("darwin"), "/Applications/Tailscale.app/Contents/MacOS/Tailscale") {
		t.Fatalf("expected macOS app bundle CLI path in defaults")
	}
	fr := &fakeTailscaleRunner{err: exec.ErrNotFound}
	p := &TailscaleProvider{binary: "tailscale", runner: fr}
	h, err := p.HealthCheck(context.Background())
	if err != nil {
		t.Fatalf("HealthCheck returned error: %v", err)
	}
	if h.State != spi.HealthUnhealthy || !strings.Contains(h.Message, "tailscale CLI not found") {
		t.Fatalf("expected friendly missing-CLI message, got %+v", h)
	}
}

func TestTailscaleAuthURLFallsBackToConnectOutput(t *testing.T) {
	const loginURL = "https://login.tailscale.com/a/xyz"
	fr := &fakeTailscaleRunner{
		out: []byte("To authenticate, visit:\n\t" + loginURL + "\n"),
		err: errors.New("login required"),
	}
	p := &TailscaleProvider{binary: "tailscale", runner: fr}

	if err := p.Connect(context.Background()); err == nil {
		t.Fatal("expected tailscale up to report that login is required")
	}
	got, err := p.AuthURL(context.Background())
	if err != nil || got != loginURL {
		t.Fatalf("AuthURL() = (%q, %v), want (%q, nil)", got, err, loginURL)
	}
}

func TestTailscaleAuthURLExplainsBackendStatesWithoutLoginURL(t *testing.T) {
	tests := []struct {
		name            string
		state           string
		wantMessage     string
		wantHealthState spi.HealthState
		wantHealthMsg   string
	}{
		{
			name:            "login needed",
			state:           "NeedsLogin",
			wantMessage:     "needs sign-in",
			wantHealthState: spi.HealthDegraded,
			wantHealthMsg:   "needs sign-in",
		},
		{
			name:            "admin approval needed",
			state:           "NeedsMachineAuth",
			wantMessage:     "needs approval",
			wantHealthState: spi.HealthDegraded,
			wantHealthMsg:   "needs approval",
		},
		{
			name:            "service stopped",
			state:           "Stopped",
			wantMessage:     "is stopped but its service is responding",
			wantHealthState: spi.HealthDegraded,
			wantHealthMsg:   "stopped or has no active connection",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fr := &fakeTailscaleRunner{
				out: []byte(`{"BackendState":"` + tt.state + `","Self":{"Online":false}}`),
			}
			p := &TailscaleProvider{binary: "tailscale", runner: fr}
			if url, err := p.AuthURL(context.Background()); url != "" || err == nil || !strings.Contains(err.Error(), tt.wantMessage) {
				t.Fatalf("AuthURL() = (%q, %v), want an error containing %q", url, err, tt.wantMessage)
			}
			health, err := p.HealthCheck(context.Background())
			if err != nil || health.State != tt.wantHealthState || !strings.Contains(health.Message, tt.wantHealthMsg) {
				t.Fatalf("HealthCheck() = (%+v, %v), want state %q and message containing %q", health, err, tt.wantHealthState, tt.wantHealthMsg)
			}
		})
	}
}

func TestTailscaleServiceStartCommands(t *testing.T) {
	tests := []struct {
		goos string
		name string
		args []string
	}{
		{goos: "windows", name: "sc.exe", args: []string{"start", "Tailscale"}},
		{goos: "linux", name: "systemctl", args: []string{"start", "tailscaled"}},
		{goos: "darwin", name: "open", args: []string{"-a", "Tailscale"}},
	}
	for _, tt := range tests {
		name, args, err := tailscaleServiceStartCommand(tt.goos)
		if err != nil || name != tt.name || !slices.Equal(args, tt.args) {
			t.Errorf("tailscaleServiceStartCommand(%q) = (%q, %v, %v)", tt.goos, name, args, err)
		}
	}
	if _, _, err := tailscaleServiceStartCommand("freebsd"); err == nil {
		t.Fatal("expected unsupported operating system error")
	}
}

func TestTailscaleStartServiceStartsAndWaitsForDaemon(t *testing.T) {
	t.Setenv("HOMEOPS_IN_CONTAINER", "false")
	runner := &sequenceTailscaleRunner{
		results: []struct {
			out []byte
			err error
		}{
			{err: errors.New("tailscale daemon is not responding")},
			{out: []byte(`{"BackendState":"Stopped","Self":{"Online":false}}`)},
		},
	}
	serviceRunner := &fakeServiceRunner{}
	p := &TailscaleProvider{
		binary:        "tailscale",
		runner:        runner,
		serviceRunner: serviceRunner,
	}
	if err := p.StartService(context.Background()); err != nil {
		t.Fatalf("StartService() error: %v", err)
	}
	wantName, wantArgs, err := tailscaleServiceStartCommand(runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if len(serviceRunner.calls) != 1 || serviceRunner.calls[0][0] != wantName ||
		!slices.Equal(serviceRunner.calls[0][1:], wantArgs) {
		t.Fatalf("unexpected service manager call: %v", serviceRunner.calls)
	}
}

func TestTailscaleStartServiceDoesNotRestartResponsiveStoppedBackend(t *testing.T) {
	p := &TailscaleProvider{
		binary: "tailscale",
		runner: &fakeTailscaleRunner{
			out: []byte(`{"BackendState":"Stopped","Self":{"Online":false}}`),
		},
		serviceRunner: &fakeServiceRunner{},
	}
	if err := p.StartService(context.Background()); err != nil {
		t.Fatalf("StartService() error: %v", err)
	}
	if calls := p.serviceRunner.(*fakeServiceRunner).calls; len(calls) != 0 {
		t.Fatalf("service manager should not start when Tailscale responds: %v", calls)
	}
}
