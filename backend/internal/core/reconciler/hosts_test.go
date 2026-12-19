package reconciler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostsEntryUpsertInspectAndRemove(t *testing.T) {
	tmp := t.TempDir()
	hostsFile := filepath.Join(tmp, "hosts")
	initial := "127.0.0.1 localhost\r\n::1 localhost\r\n"
	if err := os.WriteFile(hostsFile, []byte(initial), 0o644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	st, err := InspectHostsEntry(hostsFile, "status.home.arpa")
	if err != nil || st.Exists {
		t.Fatalf("expected entry absent initially, got (%+v, %v)", st, err)
	}

	added, err := UpsertHostsEntry(hostsFile, "127.0.0.1", "status.home.arpa", "uptime-kuma")
	if err != nil || !added.Exists || added.IP != "127.0.0.1" {
		t.Fatalf("UpsertHostsEntry() = (%+v, %v)", added, err)
	}

	// Updating IP replaces previous line rather than duplicating.
	updated, err := UpsertHostsEntry(hostsFile, "192.168.1.11", "status.home.arpa", "uptime-kuma")
	if err != nil || !updated.Exists || updated.IP != "192.168.1.11" {
		t.Fatalf("UpsertHostsEntry(update) = (%+v, %v)", updated, err)
	}
	raw, _ := os.ReadFile(hostsFile)
	if strings.Count(string(raw), "status.home.arpa") != 1 || !strings.Contains(string(raw), "127.0.0.1 localhost") {
		t.Fatalf("expected exactly one managed line preserving localhost, got:\n%s", string(raw))
	}

	removed, err := RemoveHostsEntry(hostsFile, "status.home.arpa", "uptime-kuma")
	if err != nil || removed.Exists {
		t.Fatalf("RemoveHostsEntry() = (%+v, %v)", removed, err)
	}
	rawAfter, _ := os.ReadFile(hostsFile)
	if strings.Contains(string(rawAfter), "status.home.arpa") || !strings.Contains(string(rawAfter), "127.0.0.1 localhost") {
		t.Fatalf("expected managed entry removed and localhost preserved, got:\n%s", string(rawAfter))
	}

	if got := hostsPathForOS("windows", `D:\Win`); got != filepath.Join(`D:\Win`, "System32", "drivers", "etc", "hosts") {
		t.Fatalf("unexpected windows hosts path: %q", got)
	}
	if got := hostsPathForOS("linux", ""); got != "/etc/hosts" {
		t.Fatalf("unexpected linux hosts path: %q", got)
	}
}
