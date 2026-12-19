// Package notifier implements NotifierProvider alert channels (ntfy, Discord).
package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// NtfyProvider implements spi.NotifierProvider using an ntfy server topic.
type NtfyProvider struct {
	mu         sync.RWMutex
	serverURL  string
	topic      string
	token      string
	httpClient *http.Client
}

// NewNtfyProvider creates an ntfy NotifierProvider.
func NewNtfyProvider() *NtfyProvider {
	return &NtfyProvider{
		serverURL:  "https://ntfy.sh",
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *NtfyProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "ntfy",
		Category:     spi.CategoryNotifier,
		DisplayName:  "ntfy Push Notifications",
		Version:      "0.1.0",
		Description:  "Instant mobile and desktop push alerts via ntfy.sh or a self-hosted ntfy server.",
		Capabilities: []string{"push", "priority_levels", "action_urls"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["topic"],
			"properties":{
				"serverUrl":{"type":"string","title":"ntfy Server URL","default":"https://ntfy.sh"},
				"topic":{"type":"string","title":"Topic Name"},
				"accessToken":{"type":"string","title":"Access Token (optional)","format":"secret"}
			}
		}`),
	}
}

// Configure updates ntfy server, topic, and optional bearer token.
func (p *NtfyProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if rawURL, ok := cfg["serverUrl"].(string); ok && strings.TrimSpace(rawURL) != "" {
		p.serverURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	}
	if topic, ok := cfg["topic"].(string); ok {
		p.topic = strings.Trim(strings.TrimSpace(topic), "/")
	}
	if tok, ok := cfg["accessToken"].(string); ok && strings.TrimSpace(tok) != "" {
		p.token = strings.TrimSpace(tok)
	} else if secrets != nil {
		if secTok, err := secrets.Get(ctx, "providers.notifier.ntfy.accessToken"); err == nil {
			p.token = strings.TrimSpace(secTok)
		}
	}
	return nil
}

// HealthCheck reports whether topic and server URL are configured.
func (p *NtfyProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	serverURL, topic := p.serverURL, p.topic
	p.mu.RUnlock()

	if topic == "" {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "ntfy topic not configured",
			CheckedAt: time.Now(),
		}, nil
	}
	if _, err := url.ParseRequestURI(serverURL); err != nil {
		return spi.HealthStatus{
			State:     spi.HealthUnhealthy,
			Message:   fmt.Sprintf("invalid serverUrl: %v", err),
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   fmt.Sprintf("ready (%s/%s)", serverURL, topic),
		CheckedAt: time.Now(),
	}, nil
}

// Send dispatches a notification to the configured ntfy topic.
func (p *NtfyProvider) Send(ctx context.Context, msg spi.Notification) error {
	p.mu.RLock()
	serverURL, topic, token, client := p.serverURL, p.topic, p.token, p.httpClient
	p.mu.RUnlock()

	if topic == "" {
		return fmt.Errorf("ntfy topic is not configured")
	}
	endpoint := strings.TrimRight(serverURL, "/") + "/" + strings.TrimLeft(topic, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(msg.Body))
	if err != nil {
		return err
	}
	if msg.Title != "" {
		req.Header.Set("Title", msg.Title)
	}
	req.Header.Set("Priority", ntfyPriority(msg.Severity))
	req.Header.Set("Tags", ntfyTags(msg.Severity))
	if msg.ActionURL != "" {
		req.Header.Set("Click", msg.ActionURL)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("ntfy HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func ntfyPriority(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical":
		return "5"
	case "warning":
		return "4"
	default:
		return "3"
	}
}

func ntfyTags(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical":
		return "rotating_light,homeops"
	case "warning":
		return "warning,homeops"
	default:
		return "white_check_mark,homeops"
	}
}
