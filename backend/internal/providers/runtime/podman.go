package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// PodmanComposeProvider implements spi.RuntimeProvider using rootless Podman / podman-compose.
type PodmanComposeProvider struct {
	*DockerComposeProvider
}

// NewPodmanComposeProvider constructs a Podman Compose RuntimeProvider rooted at appsRoot.
func NewPodmanComposeProvider(appsRoot string) *PodmanComposeProvider {
	base := NewDockerComposeProvider(appsRoot)
	base.binary = "podman"
	return &PodmanComposeProvider{DockerComposeProvider: base}
}

// Meta returns provider metadata and JSON Schema for Podman.
func (p *PodmanComposeProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "podman",
		Category:     spi.CategoryRuntime,
		DisplayName:  "Podman Rootless Compose",
		Version:      "0.1.0",
		Description:  "Deploys Compose stacks daemonlessly using rootless Podman (`podman compose` / `podman-compose`).",
		Capabilities: []string{"rootless", "compose", "live_logs", "stats", "exec"},
		ConfigSchema: json.RawMessage(`{"type":"object","properties":{"binary":{"type":"string","title":"Podman Binary (podman or podman-compose)","default":"podman"}}}`),
	}
}

// Configure updates Podman binary preference while keeping Podman as default.
func (p *PodmanComposeProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	if err := p.DockerComposeProvider.Configure(ctx, cfg, secrets); err != nil {
		return err
	}
	p.mu.Lock()
	if p.binary == "" || p.binary == "auto" {
		p.binary = "podman"
	}
	p.mu.Unlock()
	return nil
}

// HealthCheck verifies Podman CLI availability.
func (p *PodmanComposeProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	if path, err := p.lookPath("podman"); err == nil && strings.TrimSpace(path) != "" {
		return spi.HealthStatus{
			State:     spi.HealthHealthy,
			Message:   "podman CLI ready (" + path + ")",
			CheckedAt: time.Now(),
		}, nil
	}
	if path, err := p.lookPath("podman-compose"); err == nil && strings.TrimSpace(path) != "" {
		return spi.HealthStatus{
			State:     spi.HealthHealthy,
			Message:   "podman-compose ready (" + path + ")",
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthDegraded,
		Message:   "podman / podman-compose CLI not installed on host PATH",
		CheckedAt: time.Now(),
	}, nil
}
