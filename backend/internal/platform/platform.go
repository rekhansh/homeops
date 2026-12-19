// Package platform abstracts OS-specific paths, container socket discovery,
// and host path translation across Linux, Raspberry Pi, macOS, Windows, and Docker Compose mode.
package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Dirs holds resolved storage directories for the control plane and workloads.
type Dirs struct {
	ConfigDir string `json:"configDir"`
	StateDir  string `json:"stateDir"`
	DataRoot  string `json:"dataRoot"`
}

// PreflightCheck describes a single host readiness check.
type PreflightCheck struct {
	Name        string `json:"name"`
	Status      string `json:"status"` // pass | warn | fail
	Detail      string `json:"detail"`
	Remediation string `json:"remediation,omitempty"`
}

// PreflightReport summarizes host OS, container runtime, and mesh readiness.
type PreflightReport struct {
	OS            string           `json:"os"`
	Arch          string           `json:"arch"`
	InContainer   bool             `json:"inContainer"`
	RuntimeReady  bool             `json:"runtimeReady"`
	RuntimeSocket string           `json:"runtimeSocket,omitempty"`
	HostDataDir   string           `json:"hostDataDir,omitempty"`
	GPUVendors    []string         `json:"gpuVendors,omitempty"`
	Checks        []PreflightCheck `json:"checks"`
}

// Adapter provides OS-aware paths and environment inspection.
type Adapter struct {
	goos         string
	goarch       string
	getenv       func(string) string
	userHomeDir  func() (string, error)
	stat         func(string) (os.FileInfo, error)
	lookPath     func(string) (string, error)
}

// New returns an OS platform adapter for the current host.
func New() *Adapter {
	return &Adapter{
		goos:        runtime.GOOS,
		goarch:      runtime.GOARCH,
		getenv:      os.Getenv,
		userHomeDir: os.UserHomeDir,
		stat:        os.Stat,
		lookPath:    exec.LookPath,
	}
}

// OS returns the runtime operating system identifier.
func (a *Adapter) OS() string { return a.goos }

// Arch returns the runtime CPU architecture identifier.
func (a *Adapter) Arch() string { return a.goarch }

// PlatformArch returns "<os>/<arch>" for catalog compatibility matching.
func (a *Adapter) PlatformArch() string { return a.goos + "/" + a.goarch }

// InContainer reports whether homeopsd is running inside a container.
func (a *Adapter) InContainer() bool {
	if strings.EqualFold(strings.TrimSpace(a.getenv("HOMEOPS_IN_CONTAINER")), "true") {
		return true
	}
	if _, err := a.stat("/.dockerenv"); err == nil {
		return true
	}
	return false
}

// DefaultDirs computes ConfigDir, StateDir, and DataRoot using OS conventions and env overrides.
func (a *Adapter) DefaultDirs() (Dirs, error) {
	home, err := a.userHomeDir()
	if err != nil && !a.InContainer() {
		return Dirs{}, fmt.Errorf("resolve user home dir: %w", err)
	}

	var d Dirs
	if a.InContainer() {
		base := nonEmpty(a.getenv("HOMEOPS_DATA_DIR"), "/data")
		d = Dirs{
			ConfigDir: filepath.Join(base, "config"),
			StateDir:  filepath.Join(base, "state"),
			DataRoot:  base,
		}
	} else {
		switch a.goos {
		case "darwin":
			appSupport := filepath.Join(home, "Library", "Application Support", "homeops")
			d = Dirs{
				ConfigDir: filepath.Join(appSupport, "config"),
				StateDir:  filepath.Join(appSupport, "state"),
				DataRoot:  filepath.Join(home, "homeops-data"),
			}
		case "windows":
			appData := nonEmpty(a.getenv("APPDATA"), filepath.Join(home, "AppData", "Roaming"))
			localAppData := nonEmpty(a.getenv("LOCALAPPDATA"), filepath.Join(home, "AppData", "Local"))
			d = Dirs{
				ConfigDir: filepath.Join(appData, "homeops", "config"),
				StateDir:  filepath.Join(localAppData, "homeops", "state"),
				DataRoot:  filepath.Join(home, "homeops"),
			}
		default:
			xdgConfig := nonEmpty(a.getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
			xdgState := nonEmpty(a.getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share"))
			d = Dirs{
				ConfigDir: filepath.Join(xdgConfig, "homeops"),
				StateDir:  filepath.Join(xdgState, "homeops"),
				DataRoot:  filepath.Join(home, "homeops-data"),
			}
		}
	}

	if v := strings.TrimSpace(a.getenv("HOMEOPS_CONFIG_DIR")); v != "" {
		d.ConfigDir = v
	}
	if v := strings.TrimSpace(a.getenv("HOMEOPS_STATE_DIR")); v != "" {
		d.StateDir = v
	}
	if v := strings.TrimSpace(a.getenv("HOMEOPS_DATA_DIR")); v != "" && !a.InContainer() {
		d.DataRoot = v
	}
	return d, nil
}

// TranslateHostPath converts an internal container path under HOMEOPS_DATA_DIR to
// HOMEOPS_HOST_DATA_DIR when running in Docker Compose sibling-container mode.
func (a *Adapter) TranslateHostPath(p string) string {
	if !a.InContainer() {
		return p
	}
	containerRoot := filepath.Clean(nonEmpty(a.getenv("HOMEOPS_DATA_DIR"), "/data"))
	hostRoot := strings.TrimSpace(a.getenv("HOMEOPS_HOST_DATA_DIR"))
	if hostRoot == "" {
		return p
	}
	cleanP := filepath.Clean(p)
	if cleanP == containerRoot {
		return hostRoot
	}
	prefix := containerRoot + string(filepath.Separator)
	if strings.HasPrefix(cleanP, prefix) {
		rel := strings.TrimPrefix(cleanP, prefix)
		return strings.TrimRight(hostRoot, `/\`) + "/" + filepath.ToSlash(rel)
	}
	return p
}

// DetectContainerSocket locates an active Docker or Podman socket if present.
func (a *Adapter) DetectContainerSocket() string {
	if v := strings.TrimSpace(a.getenv("DOCKER_HOST")); v != "" {
		return v
	}

	var candidates []string
	switch a.goos {
	case "windows":
		candidates = []string{
			`\\.\pipe\docker_engine`,
			`\\.\pipe\podman-machine-default`,
		}
	case "darwin":
		if home, err := a.userHomeDir(); err == nil {
			candidates = append(candidates,
				filepath.Join(home, ".docker", "run", "docker.sock"),
				filepath.Join(home, ".orbstack", "run", "docker.sock"),
				filepath.Join(home, ".colima", "default", "docker.sock"),
			)
		}
		candidates = append(candidates, "/var/run/docker.sock")
	default:
		candidates = []string{
			"/var/run/docker.sock",
			"/run/podman/podman.sock",
		}
		if xdg := strings.TrimSpace(a.getenv("XDG_RUNTIME_DIR")); xdg != "" {
			candidates = append(candidates,
				filepath.Join(xdg, "docker.sock"),
				filepath.Join(xdg, "podman", "podman.sock"),
			)
		}
	}

	for _, c := range candidates {
		if _, err := a.stat(c); err == nil {
			return c
		}
	}
	return ""
}

func (a *Adapter) findCLI(name string) (string, bool) {
	if p, err := a.lookPath(name); err == nil && strings.TrimSpace(p) != "" {
		return p, true
	}
	var extra []string
	switch a.goos {
	case "windows":
		switch name {
		case "docker":
			extra = []string{`C:\Program Files\Docker\Docker\resources\bin\docker.exe`}
		case "podman":
			extra = []string{`C:\Program Files\RedHat\Podman\podman.exe`}
			if local := strings.TrimSpace(a.getenv("LOCALAPPDATA")); local != "" {
				extra = append(extra, filepath.Join(local, "Programs", "Podman", "podman.exe"))
			}
		case "tailscale":
			extra = []string{
				`C:\Program Files\Tailscale\tailscale.exe`,
				`C:\Program Files (x86)\Tailscale\tailscale.exe`,
			}
			if local := strings.TrimSpace(a.getenv("LOCALAPPDATA")); local != "" {
				extra = append(extra, filepath.Join(local, "Tailscale", "tailscale.exe"))
			}
		}
	case "darwin":
		extra = []string{"/opt/homebrew/bin/" + name, "/usr/local/bin/" + name}
		if name == "tailscale" {
			extra = append(extra, "/Applications/Tailscale.app/Contents/MacOS/Tailscale")
		}
	default:
		extra = []string{"/usr/bin/" + name, "/usr/local/bin/" + name}
	}
	for _, c := range extra {
		if _, err := a.stat(c); err == nil {
			return c, true
		}
	}
	return "", false
}

// Preflight inspects the host environment and returns actionable readiness checks.
func (a *Adapter) Preflight() PreflightReport {
	inContainer := a.InContainer()
	sock := a.DetectContainerSocket()
	dockerCLI, hasDocker := a.findCLI("docker")
	podmanCLI, hasPodman := a.findCLI("podman")

	runtimeReady := sock != "" || hasDocker || hasPodman
	checks := []PreflightCheck{
		{
			Name:   "os_arch",
			Status: "pass",
			Detail: fmt.Sprintf("Detected %s/%s (container=%v)", a.goos, a.goarch, inContainer),
		},
	}

	if runtimeReady {
		detail := "Container runtime detected"
		if sock != "" {
			detail += " (socket: " + sock + ")"
		} else if hasDocker {
			detail += " (cli: " + dockerCLI + ")"
		} else if hasPodman {
			detail += " (cli: " + podmanCLI + ")"
		}
		checks = append(checks, PreflightCheck{
			Name:   "container_runtime",
			Status: "pass",
			Detail: detail,
		})
	} else {
		checks = append(checks, PreflightCheck{
			Name:        "container_runtime",
			Status:      "fail",
			Detail:      "No Docker or Podman socket/CLI detected",
			Remediation: a.runtimeRemediation(),
		})
	}

	if inContainer {
		hostData := strings.TrimSpace(a.getenv("HOMEOPS_HOST_DATA_DIR"))
		if hostData == "" {
			checks = append(checks, PreflightCheck{
				Name:        "container_host_data_dir",
				Status:      "warn",
				Detail:      "HOMEOPS_HOST_DATA_DIR is not set; sibling container bind mounts may fail",
				Remediation: "Set HOMEOPS_HOST_DATA_DIR to the host directory mapped to /data",
			})
		} else {
			checks = append(checks, PreflightCheck{
				Name:   "container_host_data_dir",
				Status: "pass",
				Detail: "Host data dir mapped to " + hostData,
			})
		}
	}

	if tsPath, ok := a.findCLI("tailscale"); ok {
		checks = append(checks, PreflightCheck{
			Name:   "remote_access_tailscale",
			Status: "pass",
			Detail: "Tailscale CLI found at " + tsPath,
		})
	} else {
		checks = append(checks, PreflightCheck{
			Name:        "remote_access_tailscale",
			Status:      "warn",
			Detail:      "Tailscale CLI not found (optional; LAN-only mode still works)",
			Remediation: "Install Tailscale to enable private remote and mobile access",
		})
	}

	gpuVendors := a.DetectGPU()
	return PreflightReport{
		OS:            a.goos,
		Arch:          a.goarch,
		InContainer:   inContainer,
		RuntimeReady:  runtimeReady,
		RuntimeSocket: sock,
		HostDataDir:   strings.TrimSpace(a.getenv("HOMEOPS_HOST_DATA_DIR")),
		GPUVendors:    gpuVendors,
		Checks:        checks,
	}
}

// DetectGPU inspects host graphics devices for optional Jellyfin/Ollama/Immich hardware acceleration.
func (a *Adapter) DetectGPU() []string {
	var vendors []string
	if _, ok := a.findCLI("nvidia-smi"); ok {
		vendors = append(vendors, "nvidia")
	}
	if _, err := a.stat("/dev/dri"); err == nil {
		vendors = append(vendors, "intel_quicksync", "amd")
	}
	return vendors
}

func (a *Adapter) runtimeRemediation() string {
	switch a.goos {
	case "windows":
		return "Install and start Docker Desktop (or run homeops inside WSL2 with Docker Engine)."
	case "darwin":
		return "Install and start Docker Desktop, OrbStack, or Colima."
	default:
		return "Install Docker Engine or Podman and ensure the daemon socket is accessible."
	}
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
