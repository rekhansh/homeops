// Package dns implements DNSProvider backends for public and split-horizon DNS.
package dns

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

const defaultCloudflareBaseURL = "https://api.cloudflare.com/client/v4"

// CloudflareProvider implements spi.DNSProvider against the Cloudflare v4 REST API.
type CloudflareProvider struct {
	mu       sync.RWMutex
	baseURL  string
	apiToken string
	client   *http.Client
}

// NewCloudflareProvider creates a Cloudflare DNSProvider.
func NewCloudflareProvider() *CloudflareProvider {
	return &CloudflareProvider{
		baseURL: defaultCloudflareBaseURL,
		client:  &http.Client{Timeout: 20 * time.Second},
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *CloudflareProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "cloudflare",
		Category:     spi.CategoryDNS,
		DisplayName:  "Cloudflare DNS",
		Version:      "0.1.0",
		Description:  "Manages Cloudflare DNS records and ACME DNS-01 TXT challenges.",
		Capabilities: []string{"dns_records", "dns01", "wildcard_tls"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"required": ["apiToken"],
			"properties": {
				"apiToken": { "type": "string", "title": "API Token (Zone:Read, DNS:Edit)", "format": "secret" },
				"baseDomain": { "type": "string", "title": "Default Base Domain (e.g. home.example.com)" }
			}
		}`),
	}
}

// Configure updates Cloudflare credentials and optional base URL override.
func (p *CloudflareProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if u, ok := cfg["baseUrl"].(string); ok && strings.TrimSpace(u) != "" {
		p.baseURL = strings.TrimRight(strings.TrimSpace(u), "/")
	}
	if tok, ok := cfg["apiToken"].(string); ok && strings.TrimSpace(tok) != "" {
		p.apiToken = strings.TrimSpace(tok)
	} else if secrets != nil {
		if secretTok, err := secrets.Get(ctx, "providers.dns.cloudflare.apiToken"); err == nil && secretTok != "" {
			p.apiToken = secretTok
		}
	}
	return nil
}

// HealthCheck verifies the Cloudflare API token.
func (p *CloudflareProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	if _, tok := p.creds(); tok == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "apiToken not configured", CheckedAt: time.Now()}, nil
	}
	var res struct {
		Success bool `json:"success"`
	}
	if err := p.doJSON(ctx, http.MethodGet, "/user/tokens/verify", nil, &res); err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "cloudflare token verified", CheckedAt: time.Now()}, nil
}

// ListZones returns active Cloudflare DNS zones.
func (p *CloudflareProvider) ListZones(ctx context.Context) ([]spi.DNSZone, error) {
	var res struct {
		Result []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"result"`
	}
	if err := p.doJSON(ctx, http.MethodGet, "/zones?status=active&per_page=50", nil, &res); err != nil {
		return nil, err
	}
	zones := make([]spi.DNSZone, 0, len(res.Result))
	for _, z := range res.Result {
		zones = append(zones, spi.DNSZone{ID: z.ID, Name: z.Name})
	}
	return zones, nil
}

// UpsertRecord creates or updates a DNS record in the matching Cloudflare zone.
func (p *CloudflareProvider) UpsertRecord(ctx context.Context, zone string, record spi.DNSRecord) error {
	zoneID, zoneName, err := p.resolveZone(ctx, zone)
	if err != nil {
		return err
	}
	fqdn := normalizeFQDN(record.Name, zoneName)
	ttl := record.TTL
	if ttl <= 0 {
		ttl = 120
	}

	var existing struct {
		Result []struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	q := fmt.Sprintf("/zones/%s/dns_records?type=%s&name=%s", zoneID, url.QueryEscape(record.Type), url.QueryEscape(fqdn))
	if err := p.doJSON(ctx, http.MethodGet, q, nil, &existing); err != nil {
		return err
	}

	payload := map[string]any{
		"type":    strings.ToUpper(record.Type),
		"name":    fqdn,
		"content": record.Value,
		"ttl":     ttl,
	}
	if strings.EqualFold(record.Type, "CNAME") && strings.HasSuffix(strings.ToLower(strings.TrimSuffix(record.Value, ".")), ".cfargotunnel.com") {
		payload["proxied"] = true
	}
	if len(existing.Result) > 0 {
		path := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, existing.Result[0].ID)
		return p.doJSON(ctx, http.MethodPut, path, payload, nil)
	}
	path := fmt.Sprintf("/zones/%s/dns_records", zoneID)
	return p.doJSON(ctx, http.MethodPost, path, payload, nil)
}

// DeleteRecord removes a record by ID or name from zone.
func (p *CloudflareProvider) DeleteRecord(ctx context.Context, zone, recordID string) error {
	zoneID, zoneName, err := p.resolveZone(ctx, zone)
	if err != nil {
		return err
	}
	if strings.Contains(recordID, ".") {
		fqdn := normalizeFQDN(recordID, zoneName)
		q := fmt.Sprintf("/zones/%s/dns_records?name=%s", zoneID, url.QueryEscape(fqdn))
		var existing struct {
			Result []struct {
				ID string `json:"id"`
			} `json:"result"`
		}
		if err := p.doJSON(ctx, http.MethodGet, q, nil, &existing); err != nil {
			return err
		}
		for _, rec := range existing.Result {
			path := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, rec.ID)
			if err := p.doJSON(ctx, http.MethodDelete, path, nil, nil); err != nil {
				return err
			}
		}
		return nil
	}
	path := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, recordID)
	return p.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

// PresentTXT creates the ACME DNS-01 _acme-challenge TXT record.
func (p *CloudflareProvider) PresentTXT(ctx context.Context, domain, value string) error {
	z, err := p.findZoneForDomain(ctx, domain)
	if err != nil {
		return err
	}
	return p.UpsertRecord(ctx, z.ID, spi.DNSRecord{
		Type:  "TXT",
		Name:  "_acme-challenge." + strings.TrimSuffix(domain, "."),
		Value: value,
		TTL:   60,
	})
}

// CleanTXT removes the ACME DNS-01 _acme-challenge TXT record.
func (p *CloudflareProvider) CleanTXT(ctx context.Context, domain, _ string) error {
	z, err := p.findZoneForDomain(ctx, domain)
	if err != nil {
		return err
	}
	fqdn := "_acme-challenge." + strings.TrimSuffix(domain, ".")
	var existing struct {
		Result []struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	q := fmt.Sprintf("/zones/%s/dns_records?type=TXT&name=%s", z.ID, url.QueryEscape(fqdn))
	if err := p.doJSON(ctx, http.MethodGet, q, nil, &existing); err != nil {
		return err
	}
	for _, r := range existing.Result {
		if err := p.DeleteRecord(ctx, z.ID, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (p *CloudflareProvider) resolveZone(ctx context.Context, zone string) (string, string, error) {
	zones, err := p.ListZones(ctx)
	if err != nil {
		return "", "", err
	}
	clean := strings.TrimSuffix(strings.TrimSpace(zone), ".")
	for _, z := range zones {
		if z.ID == clean || strings.EqualFold(z.Name, clean) {
			return z.ID, z.Name, nil
		}
	}
	if matched, err := matchLongestZone(clean, zones); err == nil {
		return matched.ID, matched.Name, nil
	}
	return "", "", fmt.Errorf("cloudflare zone %q not found", zone)
}

func (p *CloudflareProvider) findZoneForDomain(ctx context.Context, domain string) (spi.DNSZone, error) {
	zones, err := p.ListZones(ctx)
	if err != nil {
		return spi.DNSZone{}, err
	}
	return matchLongestZone(domain, zones)
}

func (p *CloudflareProvider) creds() (string, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.baseURL, p.apiToken
}

func (p *CloudflareProvider) doJSON(ctx context.Context, method, path string, body any, out any) error {
	baseURL, token := p.creds()
	if token == "" {
		return fmt.Errorf("cloudflare apiToken not configured")
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("cloudflare %s %s (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var envelope struct {
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && !envelope.Success && len(envelope.Errors) > 0 {
		return fmt.Errorf("cloudflare error: %s", envelope.Errors[0].Message)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func normalizeFQDN(name, zoneName string) string {
	clean := strings.TrimSuffix(strings.TrimSpace(name), ".")
	zone := strings.TrimSuffix(strings.TrimSpace(zoneName), ".")
	if clean == "" || clean == "@" {
		return zone
	}
	if strings.HasSuffix(strings.ToLower(clean), "."+strings.ToLower(zone)) || strings.EqualFold(clean, zone) {
		return clean
	}
	return clean + "." + zone
}

func matchLongestZone(domain string, zones []spi.DNSZone) (spi.DNSZone, error) {
	clean := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	var best spi.DNSZone
	for _, z := range zones {
		zName := strings.ToLower(strings.TrimSuffix(z.Name, "."))
		if clean == zName || strings.HasSuffix(clean, "."+zName) {
			if len(zName) > len(best.Name) {
				best = z
			}
		}
	}
	if best.ID == "" {
		return spi.DNSZone{}, fmt.Errorf("no matching DNS zone found for %q", domain)
	}
	return best, nil
}
