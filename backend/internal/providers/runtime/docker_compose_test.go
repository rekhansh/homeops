package runtime

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type fakeRunner struct {
	calls [][]string
	out   []byte
	err   error
	logs  string
}

func (f *fakeRunner) Run(_ context.Context, _ string, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.out, f.err
}

func (f *fakeRunner) Stream(_ context.Context, _ string, _ string, _ ...string) (io.ReadCloser, func() error, error) {
	return io.NopCloser(strings.NewReader(f.logs)), func() error { return nil }, nil
}

func TestDockerComposeLifecycleAndParsing(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	fr := &fakeRunner{
		out: []byte(`{"Name":"vaultwarden","Image":"vaultwarden/server:1.32.0","State":"running","Health":"healthy"}` + "\n"),
	}
	p := &DockerComposeProvider{appsRoot: root, binary: "docker", runner: fr}

	spec := spi.StackSpec{
		AppID:      "vaultwarden",
		WorkingDir: filepath.Join(root, "vaultwarden"),
		ComposeYML: "services:\n  vaultwarden:\n    image: vaultwarden/server:1.32.0\n",
		Env:        map[string]string{"ADMIN_TOKEN": "secret123"},
	}

	if err := p.Pull(ctx, spec); err != nil {
		t.Fatalf("Pull() error: %v", err)
	}
	if err := p.Up(ctx, spec); err != nil {
		t.Fatalf("Up() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "vaultwarden", ".env")); err != nil {
		t.Fatalf("expected .env file: %v", err)
	}
	if err := p.Restart(ctx, "vaultwarden"); err != nil {
		t.Fatalf("Restart() error: %v", err)
	}

	status, err := p.Status(ctx, "vaultwarden")
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if status.State != "running" || len(status.Containers) != 1 || status.Containers[0].Health != "healthy" {
		t.Fatalf("unexpected status: %+v", status)
	}

	// JSON array format with partial running -> degraded.
	fr.out = []byte(`[{"Name":"app","State":"running"},{"Name":"db","State":"exited"}]`)
	degraded, err := p.Status(ctx, "vaultwarden")
	if err != nil || degraded.State != "degraded" {
		t.Fatalf("expected degraded status for partial containers, got (%+v, %v)", degraded, err)
	}

	// Podman / docker-compose JSON where Names is a string and container exited non-zero -> error.
	fr.out = []byte(`{"Name":"homeops-filebrowser-filebrowser-1","Names":"homeops-filebrowser-filebrowser-1","Image":"filebrowser/filebrowser:latest","State":"exited","Status":"Exited (1) 2 seconds ago","ExitCode":1}` + "\n")
	crashed, err := p.Status(ctx, "filebrowser")
	if err != nil || crashed.State != "error" || len(crashed.Containers) != 1 || crashed.Containers[0].State != "error" {
		t.Fatalf("expected error status for crashed podman container, got (%+v, %v)", crashed, err)
	}

	// Transient Podman created/starting container -> starting (not stopped/error).
	fr.out = []byte(`[{"Name":"homeops-uptime-kuma-uptime-kuma-1","Image":"louislam/uptime-kuma:2","State":"created","ExitCode":0}]`)
	starting, err := p.Status(ctx, "uptime-kuma")
	if err != nil || starting.State != "starting" || len(starting.Containers) != 1 || starting.Containers[0].State != "starting" {
		t.Fatalf("expected starting status for created container, got (%+v, %v)", starting, err)
	}

	// Stats parsing across GiB and MiB.
	fr.out = []byte("{\"CPUPerc\":\"12.50%\",\"MemUsage\":\"1GiB / 8GiB\"}\n{\"CPUPerc\":\"2.50%\",\"MemUsage\":\"256MiB / 8GiB\"}\n")
	stats, err := p.Stats(ctx, "vaultwarden")
	if err != nil || stats.CPUPercent != 15.0 || stats.MemoryMB != 1280.0 {
		t.Fatalf("unexpected Stats: (%+v, %v)", stats, err)
	}

	// Exec and Down.
	fr.out = []byte("ok")
	out, err := p.Exec(ctx, "vaultwarden", "vaultwarden", []string{"echo", "ok"})
	if err != nil || string(out) != "ok" {
		t.Fatalf("Exec() = (%q, %v)", out, err)
	}
	if err := p.Down(ctx, "vaultwarden"); err != nil {
		t.Fatalf("Down() error: %v", err)
	}

	// HealthCheck failure path.
	fr.err = errors.New("docker daemon not running")
	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthUnhealthy {
		t.Fatalf("expected unhealthy on runner error, got %+v", h)
	}

	// Verify pull/up/restart/down subcommands ran.
	var cmds []string
	for _, c := range fr.calls {
		if slices.Contains(c, "pull") {
			cmds = append(cmds, "pull")
		}
		if slices.Contains(c, "up") {
			cmds = append(cmds, "up")
		}
		if slices.Contains(c, "restart") {
			cmds = append(cmds, "restart")
		}
		if slices.Contains(c, "down") {
			cmds = append(cmds, "down")
		}
	}
	if len(cmds) < 4 {
		t.Fatalf("expected pull/up/restart/down commands, got %v", fr.calls)
	}
}

func TestDockerComposeStreamLogs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fr := &fakeRunner{logs: "\x1b[4m>>>> Executing external compose provider \"C:\\\\docker-compose.exe\". Please see podman-compose(1) for how to disable this message. <<<<\x1b[0m\nline-1\nline-2\n"}
	p := &DockerComposeProvider{appsRoot: t.TempDir(), binary: "docker", runner: fr}

	ch, err := p.StreamLogs(ctx, "vaultwarden", spi.LogOptions{Tail: 50})
	if err != nil {
		t.Fatalf("StreamLogs() error: %v", err)
	}
	var lines []string
	for l := range ch {
		lines = append(lines, l.Line)
	}
	if len(lines) != 2 || lines[0] != "line-1" || lines[1] != "line-2" {
		t.Fatalf("unexpected log lines: %+v", lines)
	}
}

func TestAutoDetectsPodmanAndPodmanCompose(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// 1. Podman with `podman compose version` succeeding.
	frPodman := &fakeRunner{
		out: []byte(`[{"Names":["homeops-filebrowser-1"],"Image":"filebrowser/filebrowser:latest","Status":"Up 10 seconds"}]`),
	}
	p := &DockerComposeProvider{
		appsRoot: root,
		binary:   "auto",
		runner:   frPodman,
		lookPath: func(name string) (string, error) {
			if name == "podman" {
				return `C:\Program Files\RedHat\Podman\podman.exe`, nil
			}
			return "", errors.New("not found")
		},
		stat:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		getenv: func(string) string { return "" },
	}

	spec := spi.StackSpec{
		AppID:      "filebrowser",
		WorkingDir: filepath.Join(root, "filebrowser"),
		ComposeYML: "services:\n  web:\n    image: filebrowser/filebrowser:latest\n",
	}
	if err := p.Pull(ctx, spec); err != nil {
		t.Fatalf("Pull() with podman auto error: %v", err)
	}
	if len(frPodman.calls) < 2 || !strings.Contains(frPodman.calls[1][0], "podman") || frPodman.calls[1][1] != "compose" {
		t.Fatalf("expected podman compose call, got %v", frPodman.calls)
	}
	st, err := p.Status(ctx, "filebrowser")
	if err != nil || st.State != "running" || len(st.Containers) != 1 || st.Containers[0].Name != "homeops-filebrowser-1" {
		t.Fatalf("unexpected Podman status parsing: (%+v, %v)", st, err)
	}

	// 2. Standalone podman-compose without `"compose"` subcommand when configured explicitly.
	frPC := &fakeRunner{}
	p2 := &DockerComposeProvider{
		appsRoot: root,
		binary:   "podman-compose",
		runner:   frPC,
		lookPath: func(name string) (string, error) {
			if name == "podman-compose" {
				return "/usr/bin/podman-compose", nil
			}
			return "", errors.New("not found")
		},
		stat:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		getenv: func(string) string { return "" },
	}
	if err := p2.Up(ctx, spec); err != nil {
		t.Fatalf("Up() with podman-compose error: %v", err)
	}
	if len(frPC.calls) != 1 || frPC.calls[0][0] != "/usr/bin/podman-compose" || frPC.calls[0][1] != "-p" {
		t.Fatalf("expected podman-compose without 'compose' subcommand, got %v", frPC.calls)
	}

	// 3. Bind-mount subdirectories (${APP_DATA_DIR}/srv etc.) are pre-created for Podman.
	fbRoot := t.TempDir()
	fbDataDir := filepath.Join(fbRoot, "filebrowser", "data")
	fbSpec := spi.StackSpec{
		AppID:      "filebrowser",
		WorkingDir: filepath.Join(fbRoot, "filebrowser"),
		Env:        map[string]string{"APP_DATA_DIR": fbDataDir},
		ComposeYML: "services:\n  filebrowser:\n    image: filebrowser/filebrowser:latest\n    volumes:\n      - ${APP_DATA_DIR}/srv:/srv\n      - ${APP_DATA_DIR}/database:/database\n      - ${APP_DATA_DIR}/config:/config\n      - ./extra-dir:/extra\n      - ./app.conf:/etc/app.conf\n",
	}
	fbProv := NewDockerComposeProvider(fbRoot)
	fbProv.runner = &fakeRunner{}
	fbProv.lookPath = func(string) (string, error) { return "podman", nil }
	fbProv.stat = os.Stat
	if err := fbProv.Up(ctx, fbSpec); err != nil {
		t.Fatalf("Up() with bind subdirs error: %v", err)
	}
	for _, sub := range []string{
		filepath.Join(fbDataDir, "srv"),
		filepath.Join(fbDataDir, "database"),
		filepath.Join(fbDataDir, "config"),
		filepath.Join(fbSpec.WorkingDir, "extra-dir"),
	} {
		if info, err := os.Stat(sub); err != nil || !info.IsDir() {
			t.Fatalf("expected bind mount directory %q to be created, got err=%v", sub, err)
		}
	}
	if _, err := os.Stat(filepath.Join(fbSpec.WorkingDir, "app.conf")); err == nil {
		t.Fatalf("expected file-like mount app.conf not to be created as directory")
	}
}
