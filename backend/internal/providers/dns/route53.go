package dns

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

const defaultRoute53Endpoint = "https://route53.amazonaws.com"

// Route53Provider implements spi.DNSProvider using pure-Go AWS SigV4 requests.
type Route53Provider struct {
	mu              sync.RWMutex
	endpoint        string
	accessKeyID     string
	secretAccessKey string
	sessionToken    string
	client          *http.Client
	now             func() time.Time
}

// NewRoute53Provider creates an AWS Route53 DNSProvider.
func NewRoute53Provider() *Route53Provider {
	return &Route53Provider{
		endpoint: defaultRoute53Endpoint,
		client:   &http.Client{Timeout: 20 * time.Second},
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *Route53Provider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "route53",
		Category:     spi.CategoryDNS,
		DisplayName:  "AWS Route 53",
		Version:      "0.1.0",
		Description:  "Manages AWS Route 53 hosted zones, DNS records, and ACME DNS-01 challenges.",
		Capabilities: []string{"dns_records", "dns01", "wildcard_tls"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"required": ["accessKeyId", "secretAccessKey"],
			"properties": {
				"accessKeyId": { "type": "string", "title": "AWS Access Key ID", "format": "secret" },
				"secretAccessKey": { "type": "string", "title": "AWS Secret Access Key", "format": "secret" },
				"sessionToken": { "type": "string", "title": "AWS Session Token (Optional)", "format": "secret" },
				"baseDomain": { "type": "string", "title": "Default Base Domain (e.g. home.example.com)" }
			}
		}`),
	}
}

// Configure updates AWS credentials and optional endpoint override.
func (p *Route53Provider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ep, ok := cfg["endpoint"].(string); ok && strings.TrimSpace(ep) != "" {
		p.endpoint = strings.TrimRight(strings.TrimSpace(ep), "/")
	}
	p.accessKeyID = readConfigOrSecret(ctx, cfg, secrets, "accessKeyId", "providers.dns.route53.accessKeyId", p.accessKeyID)
	p.secretAccessKey = readConfigOrSecret(ctx, cfg, secrets, "secretAccessKey", "providers.dns.route53.secretAccessKey", p.secretAccessKey)
	p.sessionToken = readConfigOrSecret(ctx, cfg, secrets, "sessionToken", "providers.dns.route53.sessionToken", p.sessionToken)
	return nil
}

// HealthCheck verifies AWS Route53 access by listing hosted zones.
func (p *Route53Provider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	ep, ak, sk, _ := p.creds()
	_ = ep
	if ak == "" || sk == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "AWS credentials not configured", CheckedAt: time.Now()}, nil
	}
	zones, err := p.ListZones(ctx)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   fmt.Sprintf("route53 connected (%d hosted zones)", len(zones)),
		CheckedAt: time.Now(),
	}, nil
}

type listHostedZonesResponse struct {
	HostedZones []struct {
		ID   string `xml:"Id"`
		Name string `xml:"Name"`
	} `xml:"HostedZones>HostedZone"`
}

// ListZones returns available Route53 hosted zones.
func (p *Route53Provider) ListZones(ctx context.Context) ([]spi.DNSZone, error) {
	raw, err := p.doSigned(ctx, http.MethodGet, "/2013-04-01/hostedzone", nil)
	if err != nil {
		return nil, err
	}
	var parsed listHostedZonesResponse
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse route53 hosted zones: %w", err)
	}
	zones := make([]spi.DNSZone, 0, len(parsed.HostedZones))
	for _, z := range parsed.HostedZones {
		id := strings.TrimPrefix(z.ID, "/hostedzone/")
		zones = append(zones, spi.DNSZone{
			ID:   id,
			Name: strings.TrimSuffix(z.Name, "."),
		})
	}
	return zones, nil
}

// UpsertRecord creates or updates a resource record set in Route53.
func (p *Route53Provider) UpsertRecord(ctx context.Context, zone string, record spi.DNSRecord) error {
	return p.changeRecord(ctx, zone, "UPSERT", record)
}

// DeleteRecord removes a resource record set; recordID may be "<TYPE>:<NAME>:<VALUE>" or record name.
func (p *Route53Provider) DeleteRecord(ctx context.Context, zone, recordID string) error {
	parts := strings.SplitN(recordID, ":", 3)
	if len(parts) != 3 {
		return fmt.Errorf("route53 DeleteRecord expects recordID format TYPE:NAME:VALUE")
	}
	return p.changeRecord(ctx, zone, "DELETE", spi.DNSRecord{
		Type:  parts[0],
		Name:  parts[1],
		Value: parts[2],
		TTL:   60,
	})
}

// PresentTXT sets an ACME DNS-01 TXT record in Route53.
func (p *Route53Provider) PresentTXT(ctx context.Context, domain, value string) error {
	z, err := p.findZone(ctx, domain)
	if err != nil {
		return err
	}
	return p.UpsertRecord(ctx, z.ID, spi.DNSRecord{
		Type:  "TXT",
		Name:  "_acme-challenge." + strings.TrimSuffix(domain, "."),
		Value: `"` + strings.Trim(value, `"`) + `"`,
		TTL:   60,
	})
}

// CleanTXT deletes the ACME DNS-01 TXT record in Route53.
func (p *Route53Provider) CleanTXT(ctx context.Context, domain, value string) error {
	z, err := p.findZone(ctx, domain)
	if err != nil {
		return err
	}
	return p.changeRecord(ctx, z.ID, "DELETE", spi.DNSRecord{
		Type:  "TXT",
		Name:  "_acme-challenge." + strings.TrimSuffix(domain, "."),
		Value: `"` + strings.Trim(value, `"`) + `"`,
		TTL:   60,
	})
}

type changeRRSetRequest struct {
	XMLName     xml.Name `xml:"ChangeResourceRecordSetsRequest"`
	Xmlns       string   `xml:"xmlns,attr"`
	ChangeBatch struct {
		Changes []struct {
			Action            string `xml:"Action"`
			ResourceRecordSet struct {
				Name            string `xml:"Name"`
				Type            string `xml:"Type"`
				TTL             int    `xml:"TTL"`
				ResourceRecords struct {
					ResourceRecord []struct {
						Value string `xml:"Value"`
					} `xml:"ResourceRecord"`
				} `xml:"ResourceRecords"`
			} `xml:"ResourceRecordSet"`
		} `xml:"Changes>Change"`
	} `xml:"ChangeBatch"`
}

func (p *Route53Provider) changeRecord(ctx context.Context, zone, action string, record spi.DNSRecord) error {
	zoneID, zoneName, err := p.resolveZone(ctx, zone)
	if err != nil {
		return err
	}
	fqdn := normalizeFQDN(record.Name, zoneName) + "."
	ttl := record.TTL
	if ttl <= 0 {
		ttl = 120
	}
	val := record.Value
	if strings.EqualFold(record.Type, "TXT") && !strings.HasPrefix(val, `"`) {
		val = `"` + val + `"`
	}

	var req changeRRSetRequest
	req.Xmlns = "https://route53.amazonaws.com/doc/2013-04-01/"
	req.ChangeBatch.Changes = make([]struct {
		Action            string `xml:"Action"`
		ResourceRecordSet struct {
			Name            string `xml:"Name"`
			Type            string `xml:"Type"`
			TTL             int    `xml:"TTL"`
			ResourceRecords struct {
				ResourceRecord []struct {
					Value string `xml:"Value"`
				} `xml:"ResourceRecord"`
			} `xml:"ResourceRecords"`
		} `xml:"ResourceRecordSet"`
	}, 1)
	req.ChangeBatch.Changes[0].Action = action
	req.ChangeBatch.Changes[0].ResourceRecordSet.Name = fqdn
	req.ChangeBatch.Changes[0].ResourceRecordSet.Type = strings.ToUpper(record.Type)
	req.ChangeBatch.Changes[0].ResourceRecordSet.TTL = ttl
	req.ChangeBatch.Changes[0].ResourceRecordSet.ResourceRecords.ResourceRecord = []struct {
		Value string `xml:"Value"`
	}{{Value: val}}

	body, err := xml.Marshal(req)
	if err != nil {
		return err
	}
	_, err = p.doSigned(ctx, http.MethodPost, fmt.Sprintf("/2013-04-01/hostedzone/%s/rrset", zoneID), body)
	return err
}

func (p *Route53Provider) resolveZone(ctx context.Context, zone string) (string, string, error) {
	zones, err := p.ListZones(ctx)
	if err != nil {
		return "", "", err
	}
	clean := strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(zone), "."), "/hostedzone/")
	for _, z := range zones {
		if z.ID == clean || strings.EqualFold(z.Name, clean) {
			return z.ID, z.Name, nil
		}
	}
	return "", "", fmt.Errorf("route53 hosted zone %q not found", zone)
}

func (p *Route53Provider) findZone(ctx context.Context, domain string) (spi.DNSZone, error) {
	zones, err := p.ListZones(ctx)
	if err != nil {
		return spi.DNSZone{}, err
	}
	return matchLongestZone(domain, zones)
}

func (p *Route53Provider) creds() (string, string, string, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.endpoint, p.accessKeyID, p.secretAccessKey, p.sessionToken
}

func (p *Route53Provider) doSigned(ctx context.Context, method, reqPath string, payload []byte) ([]byte, error) {
	endpoint, ak, sk, sess := p.creds()
	if ak == "" || sk == "" {
		return nil, fmt.Errorf("route53 AWS credentials not configured")
	}
	u, err := url.Parse(endpoint + reqPath)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	if len(payload) > 0 {
		req.Header.Set("Content-Type", "application/xml")
	}

	signAWSV4(req, payload, ak, sk, sess, "us-east-1", "route53", p.now())

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("route53 %s %s (%d): %s", method, reqPath, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func signAWSV4(req *http.Request, payload []byte, accessKey, secretKey, sessionToken, region, service string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	payloadHash := sha256Hex(payload)

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if sessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", sessionToken)
	}

	headerKeys := make([]string, 0, len(req.Header))
	canonMap := make(map[string]string, len(req.Header))
	for k, vals := range req.Header {
		lk := strings.ToLower(k)
		headerKeys = append(headerKeys, lk)
		canonMap[lk] = strings.TrimSpace(strings.Join(vals, ","))
	}
	sort.Strings(headerKeys)

	var canonHeaders strings.Builder
	for _, k := range headerKeys {
		canonHeaders.WriteString(k)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(canonMap[k])
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonicalReq := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, sig,
	))
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func readConfigOrSecret(ctx context.Context, cfg map[string]any, secrets spi.SecretReader, cfgKey, secretKey, fallback string) string {
	if v, ok := cfg[cfgKey].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if secrets != nil {
		if sv, err := secrets.Get(ctx, secretKey); err == nil && sv != "" {
			return sv
		}
	}
	return fallback
}
