// Package runtime implements container RuntimeProvider backends.
package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// CommandRunner abstracts subprocess execution for unit testing.
type CommandRunner interface {
	Run(ctx context.Context, dir string, name string, args ...string) ([]byte, error)
	Stream(ctx context.Context, dir string, name string, args ...string) (io.ReadCloser, func() error, error)
}

type osRunner struct{}

func composeEnv() []string {
	env := os.Environ()
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "PODMAN_COMPOSE_WARNING_LOGS=") {
			return env
		}
	}
	return append(env, "PODMAN_COMPOSE_WARNING_LOGS=false")
}

func (osRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = composeEnv()
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	err := cmd.Run()
	if err != nil {
		return combined.Bytes(), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(combined.String()))
	}
	return combined.Bytes(), nil
}

func (osRunner) Stream(ctx context.Context, dir, name string, args ...string) (io.ReadCloser, func() error, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = composeEnv()
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return nil, nil, err
	}
	waitFn := func() error {
		err := cmd.Wait()
		_ = pw.Close()
		return err
	}
	return pr, waitFn, nil
}

// DockerComposeProvider implements spi.RuntimeProvider using Docker Compose v2,
// Podman Compose, podman-compose, or nerdctl Compose.
type DockerComposeProvider struct {
	mu         sync.RWMutex
	appsRoot   string
	binary     string
	cachedFor  string
	cachedBin  string
	cachedArgs []string
	runner     CommandRunner
	lookPath   func(string) (string, error)
	stat       func(string) (os.FileInfo, error)
	getenv     func(string) string
}

// NewDockerComposeProvider creates a Compose runtime rooted at appsRoot (auto-detecting docker/podman).
func NewDockerComposeProvider(appsRoot string) *DockerComposeProvider {
	return &DockerComposeProvider{
		appsRoot: appsRoot,
		binary:   "auto",
		runner:   osRunner{},
		lookPath: exec.LookPath,
		stat:     os.Stat,
		getenv:   os.Getenv,
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *DockerComposeProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "docker_compose",
		Category:     spi.CategoryRuntime,
		DisplayName:  "Docker / Podman Compose",
		Version:      "0.2.0",
		Description:  "Deploys and manages standard compose.yaml stacks via Docker Compose, Podman Compose, podman-compose, or nerdctl.",
		Capabilities: []string{"compose_v2", "podman", "live_logs", "stats", "exec"},
		ConfigSchema: json.RawMessage(`{"type":"object","properties":{"binary":{"type":"string","title":"Container CLI Binary (auto, docker, podman, podman-compose, nerdctl)","default":"auto"}}}`),
	}
}

// Configure updates provider settings.
func (p *DockerComposeProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b, ok := cfg["binary"].(string); ok && strings.TrimSpace(b) != "" {
		p.binary = strings.TrimSpace(b)
		p.cachedFor = ""
		p.cachedBin = ""
		p.cachedArgs = nil
	}
	if root, ok := cfg["appsRoot"].(string); ok && strings.TrimSpace(root) != "" {
		p.appsRoot = strings.TrimSpace(root)
	}
	return nil
}

// HealthCheck verifies that the resolved Compose runtime responds.
func (p *DockerComposeProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	bin, baseArgs := p.composeCommand(ctx)
	args := append(append([]string{}, baseArgs...), "version")
	out, err := p.runner.Run(ctx, "", bin, args...)
	if err != nil {
		msg := err.Error()
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(bin)), ".exe")
		if base == "podman" && (strings.Contains(strings.ToLower(msg), "compose") || strings.Contains(strings.ToLower(msg), "unable to find")) {
			msg += " — Install podman-compose or docker-compose and ensure 'podman machine start' is running."
		}
		return spi.HealthStatus{
			State:     spi.HealthUnhealthy,
			Message:   msg,
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   strings.TrimSpace(string(out)) + " (" + filepath.Base(bin) + ")",
		CheckedAt: time.Now(),
	}, nil
}

// Pull writes stack files and pulls images for the stack.
func (p *DockerComposeProvider) Pull(ctx context.Context, spec spi.StackSpec) error {
	dir, composePath, err := p.materializeStack(spec)
	if err != nil {
		return err
	}
	_, err = p.runCompose(ctx, dir, spec.AppID, composePath, "pull")
	return err
}

// Up writes stack files and starts containers in detached mode.
func (p *DockerComposeProvider) Up(ctx context.Context, spec spi.StackSpec) error {
	dir, composePath, err := p.materializeStack(spec)
	if err != nil {
		return err
	}
	_, err = p.runCompose(ctx, dir, spec.AppID, composePath, "up", "-d", "--remove-orphans")
	return err
}

// Down stops and removes stack containers while keeping persistent data volumes.
func (p *DockerComposeProvider) Down(ctx context.Context, appID string) error {
	dir, composePath := p.appPaths(appID)
	_, err := p.runCompose(ctx, dir, appID, composePath, "down")
	return err
}

// Restart restarts all containers in the app stack.
func (p *DockerComposeProvider) Restart(ctx context.Context, appID string) error {
	dir, composePath := p.appPaths(appID)
	_, err := p.runCompose(ctx, dir, appID, composePath, "restart")
	return err
}

type flexStringSlice []string

func (s *flexStringSlice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '"' {
		var single string
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return err
		}
		if single != "" {
			*s = []string{single}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return err
	}
	*s = list
	return nil
}

type composePSRow struct {
	Name     string          `json:"Name"`
	Names    flexStringSlice `json:"Names"`
	Image    string          `json:"Image"`
	State    string          `json:"State"`
	Status   string          `json:"Status"`
	Health   string          `json:"Health"`
	ExitCode int             `json:"ExitCode"`
}

// Status returns container status for appID.
func (p *DockerComposeProvider) Status(ctx context.Context, appID string) (spi.AppStatus, error) {
	dir, composePath := p.appPaths(appID)
	bin, _ := p.composeCommand(ctx)
	var (
		out []byte
		err error
	)
	if strings.TrimSuffix(strings.ToLower(filepath.Base(bin)), ".exe") == "podman" {
		// Query podman ps directly by compose project label to avoid slower external docker-compose.exe round-trips.
		out, err = p.runner.Run(ctx, dir, bin, "ps", "--all", "--filter", "label=com.docker.compose.project="+projectName(appID), "--format", "json")
		if err != nil {
			out, err = p.runCompose(ctx, dir, appID, composePath, "ps", "--all", "--format", "json")
		}
	} else {
		out, err = p.runCompose(ctx, dir, appID, composePath, "ps", "--all", "--format", "json")
	}
	if err != nil {
		return spi.AppStatus{}, err
	}

	rows, err := parseComposePS(out)
	if err != nil {
		return spi.AppStatus{}, err
	}

	containers := make([]spi.ContainerInfo, 0, len(rows))
	overall := "stopped"
	runningCount := 0
	startingCount := 0
	errorCount := 0
	for _, r := range rows {
		name := r.Name
		if name == "" && len(r.Names) > 0 {
			name = r.Names[0]
		}
		state := strings.TrimSpace(r.State)
		lowerStatus := strings.ToLower(strings.TrimSpace(r.Status))
		if state == "" && r.Status != "" {
			if strings.HasPrefix(lowerStatus, "up") {
				state = "running"
			} else {
				state = "stopped"
			}
		}
		lowerState := strings.ToLower(state)
		isTransientStart := lowerState == "created" ||
			lowerState == "configured" ||
			lowerState == "initializing" ||
			lowerState == "starting"
		isCrashLoop := lowerState == "restarting" ||
			lowerState == "dead" ||
			strings.Contains(lowerStatus, "restarting") ||
			r.ExitCode != 0 ||
			(strings.Contains(lowerStatus, "exited (") && !strings.Contains(lowerStatus, "exited (0)"))
		if isCrashLoop && !strings.EqualFold(state, "running") {
			state = "error"
			errorCount++
		} else if isCrashLoop && strings.Contains(lowerStatus, "restarting") {
			state = "error"
			errorCount++
		} else if isTransientStart {
			state = "starting"
			startingCount++
		}
		containers = append(containers, spi.ContainerInfo{
			Name:   name,
			Image:  r.Image,
			State:  state,
			Health: r.Health,
		})
		if strings.EqualFold(state, "running") {
			runningCount++
		}
	}
	if len(containers) > 0 {
		if runningCount == len(containers) {
			overall = "running"
		} else if runningCount > 0 {
			overall = "degraded"
		} else if startingCount > 0 {
			overall = "starting"
		} else if errorCount > 0 {
			overall = "error"
		}
	}
	return spi.AppStatus{
		AppID:      appID,
		State:      overall,
		Containers: containers,
	}, nil
}

type composeStatsRow struct {
	CPUPerc    string `json:"CPUPerc"`
	CPUPercent string `json:"cpu_percent"`
	CPU        string `json:"CPU"`
	MemUsage   string `json:"MemUsage"`
	Mem        string `json:"mem_usage"`
}

// Stats returns aggregate CPU and memory metrics for appID.
func (p *DockerComposeProvider) Stats(ctx context.Context, appID string) (spi.AppStats, error) {
	dir, composePath := p.appPaths(appID)
	out, err := p.runCompose(ctx, dir, appID, composePath, "stats", "--no-stream", "--format", "json")
	if err != nil {
		return spi.AppStats{}, err
	}

	rows := parseComposeJSONLines[composeStatsRow](out)
	var totalCPU, totalMem float64
	for _, r := range rows {
		cpuStr := r.CPUPerc
		if cpuStr == "" {
			cpuStr = r.CPUPercent
		}
		if cpuStr == "" {
			cpuStr = r.CPU
		}
		memStr := r.MemUsage
		if memStr == "" {
			memStr = r.Mem
		}
		totalCPU += parsePercent(cpuStr)
		totalMem += parseMemMB(memStr)
	}
	return spi.AppStats{
		AppID:      appID,
		CPUPercent: totalCPU,
		MemoryMB:   totalMem,
	}, nil
}

// StreamLogs streams container stdout/stderr lines until ctx is cancelled or EOF.
func (p *DockerComposeProvider) StreamLogs(ctx context.Context, appID string, opts spi.LogOptions) (<-chan spi.LogLine, error) {
	dir, composePath := p.appPaths(appID)
	bin, baseArgs := p.composeCommand(ctx)

	args := append(append([]string{}, baseArgs...), "-p", projectName(appID), "-f", composePath, "logs", "--timestamps")
	if opts.Tail > 0 {
		args = append(args, "--tail", strconv.Itoa(opts.Tail))
	}
	if opts.Follow {
		args = append(args, "--follow")
	}
	if strings.TrimSpace(opts.Service) != "" {
		args = append(args, strings.TrimSpace(opts.Service))
	}

	rc, waitFn, err := p.runner.Stream(ctx, dir, bin, args...)
	if err != nil {
		return nil, err
	}

	ch := make(chan spi.LogLine, 64)
	go func() {
		defer close(ch)
		defer func() { _ = rc.Close() }()
		if waitFn != nil {
			go func() { _ = waitFn() }()
		}

		scanner := bufio.NewScanner(rc)
		scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if isPodmanComposeNotice(line) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case ch <- spi.LogLine{
				Service:   opts.Service,
				Line:      line,
				Timestamp: time.Now().UTC(),
			}:
			}
		}
	}()
	return ch, nil
}

func isPodmanComposeNotice(line string) bool {
	return strings.Contains(line, "Executing external compose provider") &&
		strings.Contains(line, "podman-compose")
}

// Exec runs a maintenance command inside a running service container.
func (p *DockerComposeProvider) Exec(ctx context.Context, appID, service string, cmd []string) ([]byte, error) {
	if service == "" || len(cmd) == 0 {
		return nil, fmt.Errorf("service and command are required")
	}
	dir, composePath := p.appPaths(appID)
	args := append([]string{"exec", "-T", service}, cmd...)
	return p.runCompose(ctx, dir, appID, composePath, args...)
}

func (p *DockerComposeProvider) runCompose(ctx context.Context, dir, appID, composePath string, subArgs ...string) ([]byte, error) {
	bin, baseArgs := p.composeCommand(ctx)
	args := make([]string, 0, len(baseArgs)+4+len(subArgs))
	args = append(args, baseArgs...)
	args = append(args, "-p", projectName(appID), "-f", composePath)
	args = append(args, subArgs...)
	return p.runner.Run(ctx, dir, bin, args...)
}

func (p *DockerComposeProvider) composeCommand(ctx context.Context) (string, []string) {
	configured, _ := p.settings()
	trimmed := strings.TrimSpace(configured)
	cacheKey := trimmed
	if cacheKey == "" {
		cacheKey = "auto"
	}

	p.mu.RLock()
	if p.cachedFor == cacheKey && p.cachedBin != "" {
		bin := p.cachedBin
		args := append([]string(nil), p.cachedArgs...)
		p.mu.RUnlock()
		return bin, args
	}
	p.mu.RUnlock()

	cacheAndReturn := func(bin string, args []string) (string, []string) {
		p.mu.Lock()
		p.cachedFor = cacheKey
		p.cachedBin = bin
		p.cachedArgs = append([]string(nil), args...)
		p.mu.Unlock()
		return bin, args
	}

	if trimmed != "" && !strings.EqualFold(trimmed, "auto") {
		if resolved, ok := p.findBinary(trimmed); ok {
			return cacheAndReturn(resolved, baseSubcommandForBinary(resolved))
		}
		return trimmed, baseSubcommandForBinary(trimmed)
	}

	if dockerBin, ok := p.findBinary("docker"); ok {
		return cacheAndReturn(dockerBin, []string{"compose"})
	}
	if podmanBin, ok := p.findBinary("podman"); ok {
		if _, err := p.runner.Run(ctx, "", podmanBin, "compose", "version"); err == nil {
			return cacheAndReturn(podmanBin, []string{"compose"})
		}
		if podmanCompose, hasPC := p.findBinary("podman-compose"); hasPC {
			return cacheAndReturn(podmanCompose, nil)
		}
		return podmanBin, []string{"compose"}
	}
	if podmanCompose, ok := p.findBinary("podman-compose"); ok {
		return cacheAndReturn(podmanCompose, nil)
	}
	if nerdctlBin, ok := p.findBinary("nerdctl"); ok {
		return cacheAndReturn(nerdctlBin, []string{"compose"})
	}
	return "docker", []string{"compose"}
}

func baseSubcommandForBinary(bin string) []string {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(bin)), ".exe")
	switch base {
	case "podman-compose", "docker-compose":
		return nil
	default:
		return []string{"compose"}
	}
}

func (p *DockerComposeProvider) findBinary(name string) (string, bool) {
	lookFn := p.lookPath
	if lookFn == nil {
		lookFn = exec.LookPath
	}
	if resolved, err := lookFn(name); err == nil && strings.TrimSpace(resolved) != "" {
		return resolved, true
	}
	// If configured as a full path, return early via stat check.
	statFn := p.stat
	if statFn == nil {
		statFn = os.Stat
	}
	getenvFn := p.getenv
	if getenvFn == nil {
		getenvFn = os.Getenv
	}
	var candidates []string
	if strings.ContainsAny(name, `/\`) {
		candidates = []string{name}
	} else {
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
		switch base {
		case "docker":
			candidates = []string{
				`C:\Program Files\Docker\Docker\resources\bin\docker.exe`,
				"/usr/bin/docker",
				"/usr/local/bin/docker",
				"/opt/homebrew/bin/docker",
			}
		case "podman":
			candidates = []string{
				`C:\Program Files\RedHat\Podman\podman.exe`,
				"/usr/bin/podman",
				"/usr/local/bin/podman",
				"/opt/homebrew/bin/podman",
			}
			if local := strings.TrimSpace(getenvFn("LOCALAPPDATA")); local != "" {
				candidates = append(candidates, filepath.Join(local, "Programs", "Podman", "podman.exe"))
			}
		case "podman-compose":
			candidates = []string{
				`C:\Program Files\RedHat\Podman\podman-compose.exe`,
				"/usr/bin/podman-compose",
				"/usr/local/bin/podman-compose",
			}
		case "nerdctl":
			candidates = []string{
				"/usr/bin/nerdctl",
				"/usr/local/bin/nerdctl",
			}
		}
	}
	for _, c := range candidates {
		if _, err := statFn(c); err == nil {
			return c, true
		}
	}
	return "", false
}

func (p *DockerComposeProvider) settings() (string, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.binary, p.appsRoot
}

func (p *DockerComposeProvider) appPaths(appID string) (string, string) {
	_, root := p.settings()
	dir := filepath.Join(root, appID)
	return dir, filepath.Join(dir, "compose.yaml")
}

func (p *DockerComposeProvider) materializeStack(spec spi.StackSpec) (string, string, error) {
	dir := spec.WorkingDir
	if dir == "" {
		dir, _ = p.appPaths(spec.AppID)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("create stack dir: %w", err)
	}
	composePath := filepath.Join(dir, "compose.yaml")
	if err := os.WriteFile(composePath, []byte(spec.ComposeYML), 0o644); err != nil {
		return "", "", fmt.Errorf("write compose.yaml: %w", err)
	}
	if err := writeEnvFile(filepath.Join(dir, ".env"), spec.Env); err != nil {
		return "", "", err
	}
	ensureComposeBindDirs(dir, spec.ComposeYML, spec.Env)
	return dir, composePath, nil
}

// ensureComposeBindDirs pre-creates host bind-mount directories referenced via
// ${APP_DATA_DIR}/... or ./... in compose.yaml so Podman (which does not auto-create
// missing host mount paths like Docker does) can start containers cleanly.
func ensureComposeBindDirs(stackDir, composeYAML string, env map[string]string) {
	appDataDir := strings.TrimSpace(env["APP_DATA_DIR"])
	if appDataDir == "" {
		appDataDir = filepath.Join(stackDir, "data")
	}

	for _, line := range strings.Split(composeYAML, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		trimmed = strings.Trim(trimmed, `"'`)

		var rel string
		var base string
		switch {
		case strings.HasPrefix(trimmed, "${APP_DATA_DIR}/"):
			rest := strings.TrimPrefix(trimmed, "${APP_DATA_DIR}/")
			hostPart := splitComposeMountHostPart(rest)
			base = appDataDir
			rel = hostPart
		case strings.HasPrefix(trimmed, "$APP_DATA_DIR/"):
			rest := strings.TrimPrefix(trimmed, "$APP_DATA_DIR/")
			hostPart := splitComposeMountHostPart(rest)
			base = appDataDir
			rel = hostPart
		case strings.HasPrefix(trimmed, "./"):
			rest := strings.TrimPrefix(trimmed, "./")
			hostPart := splitComposeMountHostPart(rest)
			base = stackDir
			rel = hostPart
		default:
			continue
		}

		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if cleanRel == "." || cleanRel == "" || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			continue
		}
		// Skip file-like bind mounts (e.g. ./config.yml:/etc/app/config.yml) so we never create a directory for a config file.
		if strings.Contains(filepath.Base(cleanRel), ".") {
			continue
		}
		target := filepath.Join(base, cleanRel)
		if _, err := os.Stat(target); err == nil {
			continue
		}
		_ = os.MkdirAll(target, 0o755)
	}
}

func splitComposeMountHostPart(afterPrefix string) string {
	idx := strings.IndexByte(afterPrefix, ':')
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(afterPrefix[:idx])
}

func writeEnvFile(path string, env map[string]string) error {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		val := strings.ReplaceAll(env[k], "\n", "")
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(val)
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func projectName(appID string) string {
	return "homeops-" + appID
}

func parseComposePS(raw []byte) ([]composePSRow, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var rows []composePSRow
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	return parseComposeJSONLines[composePSRow](trimmed), nil
}

func parseComposeJSONLines[T any](raw []byte) []T {
	var out []T
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var item T
		if err := json.Unmarshal(line, &item); err == nil {
			out = append(out, item)
		}
	}
	return out
}

func parsePercent(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func parseMemMB(s string) float64 {
	parts := strings.Split(s, "/")
	if len(parts) == 0 {
		return 0
	}
	tok := strings.TrimSpace(parts[0])
	mult := 1.0
	switch {
	case strings.HasSuffix(tok, "GiB"):
		tok = strings.TrimSuffix(tok, "GiB")
		mult = 1024.0
	case strings.HasSuffix(tok, "MiB"):
		tok = strings.TrimSuffix(tok, "MiB")
	case strings.HasSuffix(tok, "KiB"):
		tok = strings.TrimSuffix(tok, "KiB")
		mult = 1.0 / 1024.0
	case strings.HasSuffix(tok, "GB"):
		tok = strings.TrimSuffix(tok, "GB")
		mult = 1000.0
	case strings.HasSuffix(tok, "MB"):
		tok = strings.TrimSuffix(tok, "MB")
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(tok), 64)
	return v * mult
}
