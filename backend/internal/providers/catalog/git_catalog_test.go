package catalog

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/homeops-dev/homeops/internal/store"
)

type fakeGitRunner struct{}

func (fakeGitRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	// Simulate git clone <...> <destDir> by writing two external apps into destDir.
	if len(args) >= 2 && args[0] == "clone" {
		destDir := args[len(args)-1]
		_ = os.MkdirAll(filepath.Join(destDir, ".git"), 0o755)
		app1 := filepath.Join(destDir, "apps", "memos")
		_ = os.MkdirAll(app1, 0o755)
		_ = os.WriteFile(filepath.Join(app1, "manifest.json"), []byte(`{
			"id":"memos","name":"Memos","version":"0.23.0","tagline":"Lightweight note taking",
			"category":"productivity","architectures":["linux/amd64","linux/arm64"],"defaultPort":5230
		}`), 0o644)
		_ = os.WriteFile(filepath.Join(app1, "compose.template.yaml"), []byte("services:\n  memos:\n    image: neosmemo/memos:0.23.0\n    ports:\n      - \"${PORT:-5230}:5230\"\n"), 0o644)

		// Second app uses compatibility adapter (docker-compose.yml only, no manifest.json).
		app2 := filepath.Join(destDir, "apps", "whoami")
		_ = os.MkdirAll(app2, 0o755)
		_ = os.WriteFile(filepath.Join(app2, "docker-compose.yml"), []byte("services:\n  whoami:\n    image: traefik/whoami\n    ports:\n      - \"8089:80\"\n"), 0o644)
	}
	return []byte("ok"), nil
}

func TestCompositeCatalogGitSyncAndCompatibilityAdapter(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	builtin, err := NewBuiltinCatalog()
	if err != nil {
		t.Fatalf("NewBuiltinCatalog() error: %v", err)
	}

	comp := NewCompositeCatalog(builtin, st, filepath.Join(tmp, "catalogs"))
	comp.git = fakeGitRunner{}

	src, err := comp.AddAndSyncSource(ctx, store.ExternalCatalogSource{
		Name: "Community Homelab",
		URL:  "https://github.com/example/homeops-community-catalog.git",
	})
	if err != nil {
		t.Fatalf("AddAndSyncSource() error: %v", err)
	}
	if src.AppCount != 2 || src.LastError != "" {
		t.Fatalf("expected 2 synced apps, got %+v", src)
	}

	apps, err := comp.ListApps(ctx, "linux/arm64")
	if err != nil {
		t.Fatalf("ListApps() error: %v", err)
	}
	foundMemos, foundWhoami := false, false
	for _, a := range apps {
		if a.ID == "memos" {
			foundMemos = true
		}
		if a.ID == "whoami" {
			foundWhoami = true
		}
	}
	if !foundMemos || !foundWhoami {
		t.Fatalf("expected memos and whoami in composite catalog (memos=%v whoami=%v)", foundMemos, foundWhoami)
	}

	if err := comp.DeleteSource(ctx, src.ID); err != nil {
		t.Fatalf("DeleteSource() error: %v", err)
	}
	if _, err := comp.GetApp(ctx, "memos", ""); err == nil {
		t.Fatalf("expected memos removed after DeleteSource")
	}
}
