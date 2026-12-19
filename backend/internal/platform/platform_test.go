package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeFileInfo struct{ os.FileInfo }

func TestTranslateHostPathInContainer(t *testing.T) {
	a := &Adapter{
		goos:   "linux",
		goarch: "amd64",
		getenv: func(k string) string {
			switch k {
			case "HOMEOPS_IN_CONTAINER":
				return "true"
			case "HOMEOPS_DATA_DIR":
				return "/data"
			case "HOMEOPS_HOST_DATA_DIR":
				return "/srv/homeops"
			default:
				return ""
			}
		},
		stat: func(string) (os.FileInfo, error) { return nil, errors.New("not found") },
	}

	if got, want := a.TranslateHostPath("/data/apps/vaultwarden/data"), "/srv/homeops/apps/vaultwarden/data"; got != want {
		t.Fatalf("TranslateHostPath() = %q, want %q", got, want)
	}
	if got, want := a.TranslateHostPath("/data"), "/srv/homeops"; got != want {
		t.Fatalf("TranslateHostPath(/data) = %q, want %q", got, want)
	}
	if got, want := a.TranslateHostPath("/other/path"), "/other/path"; got != want {
		t.Fatalf("TranslateHostPath(/other/path) = %q, want %q", got, want)
	}
}

func TestDefaultDirsByOSAndOverrides(t *testing.T) {
	mac := &Adapter{
		goos:        "darwin",
		goarch:      "arm64",
		getenv:      func(string) string { return "" },
		userHomeDir: func() (string, error) { return "/Users/alex", nil },
		stat:        func(string) (os.FileInfo, error) { return nil, errors.New("not found") },
	}
	dirs, err := mac.DefaultDirs()
	if err != nil || filepath.ToSlash(dirs.DataRoot) != "/Users/alex/homeops-data" {
		t.Fatalf("unexpected darwin dirs: (%+v, %v)", dirs, err)
	}

	win := &Adapter{
		goos:   "windows",
		goarch: "amd64",
		getenv: func(k string) string {
			if k == "APPDATA" {
				return `C:\Users\alex\AppData\Roaming`
			}
			if k == "LOCALAPPDATA" {
				return `C:\Users\alex\AppData\Local`
			}
			if k == "HOMEOPS_DATA_DIR" {
				return `D:\homelab`
			}
			return ""
		},
		userHomeDir: func() (string, error) { return `C:\Users\alex`, nil },
		stat:        func(string) (os.FileInfo, error) { return nil, errors.New("not found") },
	}
	wDirs, err := win.DefaultDirs()
	if err != nil || wDirs.DataRoot != `D:\homelab` || !strings.Contains(wDirs.ConfigDir, "homeops") {
		t.Fatalf("unexpected windows dirs: (%+v, %v)", wDirs, err)
	}
}

func TestPreflightContainerAndFailureRemediation(t *testing.T) {
	a := &Adapter{
		goos:   "linux",
		goarch: "arm64",
		getenv: func(k string) string {
			switch k {
			case "HOMEOPS_IN_CONTAINER":
				return "true"
			case "HOMEOPS_HOST_DATA_DIR":
				return "/srv/homeops"
			default:
				return ""
			}
		},
		stat: func(string) (os.FileInfo, error) { return nil, errors.New("not found") },
		lookPath: func(bin string) (string, error) {
			if bin == "docker" {
				return "/usr/bin/docker", nil
			}
			return "", errors.New("not found")
		},
	}

	rep := a.Preflight()
	if !rep.InContainer || !rep.RuntimeReady || rep.HostDataDir != "/srv/homeops" {
		t.Fatalf("unexpected preflight report: %+v", rep)
	}
	if len(rep.Checks) < 4 {
		t.Fatalf("expected 4 preflight checks, got %d", len(rep.Checks))
	}

	// Missing runtime should set RuntimeReady=false and emit remediation.
	noRuntime := &Adapter{
		goos:     "windows",
		goarch:   "amd64",
		getenv:   func(string) string { return "" },
		stat:     func(string) (os.FileInfo, error) { return nil, errors.New("not found") },
		lookPath: func(string) (string, error) { return "", errors.New("not found") },
	}
	failRep := noRuntime.Preflight()
	if failRep.RuntimeReady {
		t.Fatalf("expected RuntimeReady=false when docker/podman absent")
	}
	var sawRemediation bool
	for _, c := range failRep.Checks {
		if c.Name == "container_runtime" && c.Status == "fail" && strings.Contains(c.Remediation, "Docker Desktop") {
			sawRemediation = true
		}
	}
	if !sawRemediation {
		t.Fatalf("expected Windows remediation message, got %+v", failRep.Checks)
	}
}

func TestDetectContainerSocket(t *testing.T) {
	a := &Adapter{
		goos:        "darwin",
		goarch:      "arm64",
		getenv:      func(string) string { return "" },
		userHomeDir: func() (string, error) { return "/Users/alex", nil },
		stat: func(p string) (os.FileInfo, error) {
			if strings.Contains(p, ".orbstack") {
				return fakeFileInfo{}, nil
			}
			return nil, errors.New("not found")
		},
	}
	if sock := a.DetectContainerSocket(); !strings.Contains(sock, ".orbstack") {
		t.Fatalf("expected OrbStack socket, got %q", sock)
	}

	winPodman := &Adapter{
		goos:     "windows",
		goarch:   "amd64",
		getenv:   func(string) string { return "" },
		lookPath: func(string) (string, error) { return "", errors.New("not in PATH") },
		stat: func(p string) (os.FileInfo, error) {
			if strings.Contains(p, "podman.exe") || strings.Contains(p, "podman-machine-default") {
				return fakeFileInfo{}, nil
			}
			return nil, errors.New("not found")
		},
	}
	if rep := winPodman.Preflight(); !rep.RuntimeReady {
		t.Fatalf("expected Windows Podman fallback detection to set RuntimeReady=true, got %+v", rep)
	}

	winTailscale := &Adapter{
		goos:     "windows",
		goarch:   "amd64",
		getenv:   func(string) string { return "" },
		lookPath: func(string) (string, error) { return "", errors.New("not in PATH") },
		stat: func(p string) (os.FileInfo, error) {
			if p == `C:\Program Files\Tailscale\tailscale.exe` {
				return fakeFileInfo{}, nil
			}
			return nil, errors.New("not found")
		},
	}
	tsRep := winTailscale.Preflight()
	foundTS := false
	for _, c := range tsRep.Checks {
		if c.Name == "remote_access_tailscale" && c.Status == "pass" && strings.Contains(c.Detail, `C:\Program Files\Tailscale\tailscale.exe`) {
			foundTS = true
		}
	}
	if !foundTS {
		t.Fatalf("expected Windows Tailscale fallback check to pass, got %+v", tsRep.Checks)
	}
}
