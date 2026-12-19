package reconciler

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// HostsEntryStatus describes whether hostname currently resolves to an entry in the OS hosts file.
type HostsEntryStatus struct {
	HostsPath string `json:"hostsPath"`
	Hostname  string `json:"hostname"`
	Exists    bool   `json:"exists"`
	IP        string `json:"ip,omitempty"`
}

// HostsManager abstracts OS hosts file inspection and updates.
type HostsManager interface {
	Path() string
	Inspect(hostname string) (HostsEntryStatus, error)
	Upsert(ip, hostname, appID string) (HostsEntryStatus, error)
	Remove(hostname, appID string) (HostsEntryStatus, error)
}

// OSHostsManager manages HomeOps-tagged entries inside an OS hosts file.
type OSHostsManager struct {
	path string
}

// NewOSHostsManager returns a HostsManager targeting path (or DefaultHostsPath when empty).
func NewOSHostsManager(path string) *OSHostsManager {
	return &OSHostsManager{path: strings.TrimSpace(path)}
}

func (m *OSHostsManager) Path() string {
	if m != nil && m.path != "" {
		return m.path
	}
	return DefaultHostsPath()
}

func (m *OSHostsManager) Inspect(hostname string) (HostsEntryStatus, error) {
	return InspectHostsEntry(m.Path(), hostname)
}

func (m *OSHostsManager) Upsert(ip, hostname, appID string) (HostsEntryStatus, error) {
	return UpsertHostsEntry(m.Path(), ip, hostname, appID)
}

func (m *OSHostsManager) Remove(hostname, appID string) (HostsEntryStatus, error) {
	return RemoveHostsEntry(m.Path(), hostname, appID)
}

// DefaultHostsPath returns the OS hosts file path.
func DefaultHostsPath() string {
	return hostsPathForOS(runtime.GOOS, os.Getenv("SystemRoot"))
}

func hostsPathForOS(goos, systemRoot string) string {
	if goos == "windows" {
		root := strings.TrimSpace(systemRoot)
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// InspectHostsEntry checks whether hostname appears in hostsPath.
func InspectHostsEntry(hostsPath, hostname string) (HostsEntryStatus, error) {
	cleanHost, err := sanitizeHostname(hostname)
	if err != nil {
		return HostsEntryStatus{HostsPath: hostsPath, Hostname: hostname}, err
	}
	raw, err := os.ReadFile(hostsPath)
	if err != nil {
		return HostsEntryStatus{HostsPath: hostsPath, Hostname: cleanHost}, err
	}
	for _, line := range splitLines(string(raw)) {
		if ip, matched := lineMatchesHostname(line, cleanHost); matched {
			return HostsEntryStatus{
				HostsPath: hostsPath,
				Hostname:  cleanHost,
				Exists:    true,
				IP:        ip,
			}, nil
		}
	}
	return HostsEntryStatus{HostsPath: hostsPath, Hostname: cleanHost, Exists: false}, nil
}

// UpsertHostsEntry adds or updates a HomeOps-managed host mapping in hostsPath.
func UpsertHostsEntry(hostsPath, ip, hostname, appID string) (HostsEntryStatus, error) {
	cleanHost, err := sanitizeHostname(hostname)
	if err != nil {
		return HostsEntryStatus{}, err
	}
	cleanIP := strings.TrimSpace(ip)
	if net.ParseIP(cleanIP) == nil {
		return HostsEntryStatus{}, fmt.Errorf("invalid IP address %q", ip)
	}
	tag := hostsTag(appID, cleanHost)

	rawBytes, err := os.ReadFile(hostsPath)
	if err != nil {
		return HostsEntryStatus{}, wrapHostsPermError(hostsPath, err)
	}
	raw := string(rawBytes)
	newline := "\n"
	if strings.Contains(raw, "\r\n") {
		newline = "\r\n"
	}

	lines := splitLines(raw)
	kept := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		if isManagedMatch(line, tag, cleanHost) {
			continue
		}
		kept = append(kept, line)
	}
	kept = append(kept, fmt.Sprintf("%s %s %s", cleanIP, cleanHost, tag))

	out := strings.Join(kept, newline)
	if !strings.HasSuffix(out, newline) {
		out += newline
	}
	if err := os.WriteFile(hostsPath, []byte(out), 0o644); err != nil {
		return HostsEntryStatus{}, wrapHostsPermError(hostsPath, err)
	}
	return HostsEntryStatus{
		HostsPath: hostsPath,
		Hostname:  cleanHost,
		Exists:    true,
		IP:        cleanIP,
	}, nil
}

// RemoveHostsEntry removes HomeOps-managed or exact hostname lines from hostsPath.
func RemoveHostsEntry(hostsPath, hostname, appID string) (HostsEntryStatus, error) {
	cleanHost, err := sanitizeHostname(hostname)
	if err != nil {
		return HostsEntryStatus{}, err
	}
	tag := hostsTag(appID, cleanHost)

	rawBytes, err := os.ReadFile(hostsPath)
	if err != nil {
		return HostsEntryStatus{}, wrapHostsPermError(hostsPath, err)
	}
	raw := string(rawBytes)
	newline := "\n"
	if strings.Contains(raw, "\r\n") {
		newline = "\r\n"
	}

	lines := splitLines(raw)
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if isManagedMatch(line, tag, cleanHost) {
			continue
		}
		kept = append(kept, line)
	}
	out := strings.Join(kept, newline)
	if out != "" && !strings.HasSuffix(out, newline) {
		out += newline
	}
	if err := os.WriteFile(hostsPath, []byte(out), 0o644); err != nil {
		return HostsEntryStatus{}, wrapHostsPermError(hostsPath, err)
	}
	return InspectHostsEntry(hostsPath, cleanHost)
}

func hostsTag(appID, hostname string) string {
	id := strings.TrimSpace(appID)
	if id == "" {
		id = hostname
	}
	return "# homeops:" + id
}

func sanitizeHostname(hostname string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(hostname))
	if h == "" || strings.ContainsAny(h, " \t\r\n#/") {
		return "", fmt.Errorf("invalid hostname %q", hostname)
	}
	return h, nil
}

func splitLines(raw string) []string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func lineMatchesHostname(line, cleanHost string) (string, bool) {
	noComment := line
	if idx := strings.IndexByte(noComment, '#'); idx >= 0 {
		noComment = noComment[:idx]
	}
	fields := strings.Fields(noComment)
	if len(fields) < 2 {
		return "", false
	}
	for _, f := range fields[1:] {
		if strings.EqualFold(f, cleanHost) {
			return fields[0], true
		}
	}
	return "", false
}

func isManagedMatch(line, tag, cleanHost string) bool {
	if strings.Contains(line, tag) {
		return true
	}
	noComment := line
	if idx := strings.IndexByte(noComment, '#'); idx >= 0 {
		noComment = noComment[:idx]
	}
	fields := strings.Fields(noComment)
	return len(fields) == 2 && strings.EqualFold(fields[1], cleanHost)
}

func wrapHostsPermError(hostsPath string, err error) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("permission denied editing %s — run homeopsd as Administrator/root or copy and run the command in an elevated terminal: %w", hostsPath, err)
	}
	return err
}
