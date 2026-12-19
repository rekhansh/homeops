package catalog

import (
	"context"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

func TestBuiltinCatalogArchFilteringAndLookup(t *testing.T) {
	ctx := context.Background()
	cat, err := NewBuiltinCatalog()
	if err != nil {
		t.Fatalf("NewBuiltinCatalog() error: %v", err)
	}

	if h, _ := cat.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy catalog, got %+v", h)
	}
	if err := cat.Sync(ctx); err != nil {
		t.Fatalf("Sync() error: %v", err)
	}

	apps, err := cat.ListApps(ctx, "linux/arm64")
	if err != nil {
		t.Fatalf("ListApps() error: %v", err)
	}
	if len(apps) < 15 {
		t.Fatalf("expected at least 15 built-in apps, got %d", len(apps))
	}
	byID := map[string]spi.CatalogAppSummary{}
	for _, a := range apps {
		byID[a.ID] = a
		if !a.Compatible {
			t.Fatalf("expected %s to be compatible with linux/arm64", a.ID)
		}
	}
	for _, want := range []string{
		"immich", "jellyfin", "home-assistant", "adguard-home", "paperless-ngx", "ollama-webui",
		"portainer", "gitea", "nextcloud", "n8n", "grafana", "syncthing",
	} {
		if _, ok := byID[want]; !ok {
			t.Fatalf("expected Phase 5 catalog app %q", want)
		}
	}
	if jf := byID["jellyfin"]; jf.Requirements == nil || jf.Requirements.GPU != "optional" {
		t.Fatalf("expected optional GPU requirement on jellyfin, got %+v", jf.Requirements)
	}
	if im := byID["immich"]; len(im.BackupHooks) == 0 {
		t.Fatalf("expected backupHooks on immich")
	}

	// Windows and macOS hosts run Linux containers and must match linux/<arch>.
	for _, host := range []string{"windows/amd64", "darwin/arm64"} {
		hostApps, err := cat.ListApps(ctx, host)
		if err != nil {
			t.Fatalf("ListApps(%s) error: %v", host, err)
		}
		for _, a := range hostApps {
			if !a.Compatible {
				t.Fatalf("expected %s to be compatible on %s", a.ID, host)
			}
		}
	}

	// filebrowser does not declare linux/armv7, so Compatible should be false on armv7.
	armv7Apps, err := cat.ListApps(ctx, "linux/armv7")
	if err != nil {
		t.Fatalf("ListApps(armv7) error: %v", err)
	}
	for _, a := range armv7Apps {
		if a.ID == "filebrowser" && a.Compatible {
			t.Fatalf("expected filebrowser to be marked incompatible on linux/armv7")
		}
	}

	vw, err := cat.GetApp(ctx, "vaultwarden", "")
	if err != nil || vw.ComposeTemplate == "" {
		t.Fatalf("GetApp(vaultwarden) = (%+v, %v)", vw, err)
	}
	if _, err := cat.GetApp(ctx, "does-not-exist", ""); err == nil {
		t.Fatalf("expected error for unknown catalog app")
	}
}

func TestParseComposeYAMLAndErrors(t *testing.T) {
	raw := `
services:
  web:
    image: nginx:alpine
    ports:
      - "${HTTP_PORT:-8080}:80"
    volumes:
      - ${APP_DATA_DIR}:/usr/share/nginx/html
`
	detail, err := ParseComposeYAML("My Web", raw)
	if err != nil {
		t.Fatalf("ParseComposeYAML() error: %v", err)
	}
	if detail.ID != "my-web" {
		t.Fatalf("expected sanitized ID 'my-web', got %q", detail.ID)
	}
	props, ok := detail.ConfigSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("expected schema properties map")
	}
	if _, exists := props["HTTP_PORT"]; !exists {
		t.Fatalf("expected HTTP_PORT extracted into ConfigSchema")
	}
	if _, exists := props["APP_DATA_DIR"]; exists {
		t.Fatalf("APP_DATA_DIR should be managed by homeops, not exposed as raw env")
	}

	if _, err := ParseComposeYAML("", raw); err == nil {
		t.Fatalf("expected error on empty appID")
	}
	if _, err := ParseComposeYAML("bad", "version: '3'"); err == nil {
		t.Fatalf("expected error when services: block is missing")
	}
}
