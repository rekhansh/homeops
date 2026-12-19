package catalog

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

var envPlaceholderRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-[^}]*)?\}`)

// ParseComposeYAML inspects a standard docker-compose.yml and produces a deployable
// CatalogAppDetail draft without altering the user's original Compose logic.
func ParseComposeYAML(appID, rawYAML string) (spi.CatalogAppDetail, error) {
	id := sanitizeID(appID)
	if id == "" {
		return spi.CatalogAppDetail{}, fmt.Errorf("app id is required")
	}
	if strings.TrimSpace(rawYAML) == "" {
		return spi.CatalogAppDetail{}, fmt.Errorf("compose yaml cannot be empty")
	}

	services := extractServices(rawYAML)
	if len(services) == 0 {
		return spi.CatalogAppDetail{}, fmt.Errorf("no services found under 'services:' block")
	}

	envVars := extractPlaceholders(rawYAML)
	props := make(map[string]any, len(envVars))
	for _, key := range envVars {
		props[key] = map[string]any{
			"type":  "string",
			"title": key,
		}
	}

	return spi.CatalogAppDetail{
		CatalogAppSummary: spi.CatalogAppSummary{
			ID:           id,
			Name:         id,
			Version:      "custom",
			Tagline:      fmt.Sprintf("Imported Docker Compose stack (%s)", strings.Join(services, ", ")),
			Category:     "custom",
			Compatible:   true,
			ConfigSchema: map[string]any{"type": "object", "properties": props},
		},
		ComposeTemplate: rawYAML,
	}, nil
}

func extractServices(rawYAML string) []string {
	lines := strings.Split(strings.ReplaceAll(rawYAML, "\r\n", "\n"), "\n")
	inServices := false
	serviceIndent := -1
	var services []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if !inServices {
			if indent == 0 && trimmed == "services:" {
				inServices = true
			}
			continue
		}
		if indent == 0 {
			break
		}
		if serviceIndent == -1 {
			serviceIndent = indent
		}
		if indent == serviceIndent && strings.HasSuffix(trimmed, ":") {
			name := strings.TrimSuffix(trimmed, ":")
			if name != "" {
				services = append(services, name)
			}
		}
	}
	return services
}

func extractPlaceholders(rawYAML string) []string {
	seen := make(map[string]struct{})
	for _, match := range envPlaceholderRe.FindAllStringSubmatch(rawYAML, -1) {
		if len(match) > 1 && match[1] != "APP_DATA_DIR" {
			seen[match[1]] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sanitizeID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
