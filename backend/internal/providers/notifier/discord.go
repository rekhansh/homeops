package notifier

import (
	"bytes"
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

// DiscordProvider implements spi.NotifierProvider using Discord incoming webhooks.
type DiscordProvider struct {
	mu         sync.RWMutex
	webhookURL string
	username   string
	httpClient *http.Client
}

// NewDiscordProvider creates a Discord webhook NotifierProvider.
func NewDiscordProvider() *DiscordProvider {
	return &DiscordProvider{
		username:   "HomeOps",
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *DiscordProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "discord",
		Category:     spi.CategoryNotifier,
		DisplayName:  "Discord Webhook Alerts",
		Version:      "0.1.0",
		Description:  "Sends rich severity-colored operational alerts to a Discord channel webhook.",
		Capabilities: []string{"webhooks", "embeds"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["webhookUrl"],
			"properties":{
				"webhookUrl":{"type":"string","title":"Discord Webhook URL","format":"secret"},
				"username":{"type":"string","title":"Bot Display Name","default":"HomeOps"}
			}
		}`),
	}
}

// Configure updates Discord webhook URL and display username.
func (p *DiscordProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if name, ok := cfg["username"].(string); ok && strings.TrimSpace(name) != "" {
		p.username = strings.TrimSpace(name)
	}
	if rawURL, ok := cfg["webhookUrl"].(string); ok && strings.TrimSpace(rawURL) != "" {
		p.webhookURL = strings.TrimSpace(rawURL)
	} else if secrets != nil {
		if secURL, err := secrets.Get(ctx, "providers.notifier.discord.webhookUrl"); err == nil {
			p.webhookURL = strings.TrimSpace(secURL)
		}
	}
	return nil
}

// HealthCheck verifies webhook URL presence and syntax.
func (p *DiscordProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	webhookURL := p.webhookURL
	p.mu.RUnlock()

	if webhookURL == "" {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "discord webhookUrl not configured",
			CheckedAt: time.Now(),
		}, nil
	}
	if _, err := url.ParseRequestURI(webhookURL); err != nil {
		return spi.HealthStatus{
			State:     spi.HealthUnhealthy,
			Message:   fmt.Sprintf("invalid webhookUrl: %v", err),
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   "discord webhook configured",
		CheckedAt: time.Now(),
	}, nil
}

// Send dispatches an embed notification to Discord.
func (p *DiscordProvider) Send(ctx context.Context, msg spi.Notification) error {
	p.mu.RLock()
	webhookURL, username, client := p.webhookURL, p.username, p.httpClient
	p.mu.RUnlock()

	if webhookURL == "" {
		return fmt.Errorf("discord webhookUrl is not configured")
	}

	embed := map[string]any{
		"title":       msg.Title,
		"description": msg.Body,
		"color":       discordColor(msg.Severity),
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
	}
	if msg.ActionURL != "" {
		embed["url"] = msg.ActionURL
	}
	payload, _ := json.Marshal(map[string]any{
		"username": username,
		"embeds":   []map[string]any{embed},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("discord HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func discordColor(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical":
		return 0xEF4444
	case "warning":
		return 0xF59E0B
	default:
		return 0x38BDF8
	}
}
