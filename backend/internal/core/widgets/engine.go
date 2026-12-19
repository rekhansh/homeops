// Package widgets implements the declarative dashboard widget registry and server-side telemetry poller.
package widgets

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

const (
	maxResponseBytes = 512 * 1024
	httpPollTimeout  = 3 * time.Second
	maxHistoryPoints = 24
)

// WidgetFieldValue represents one evaluated field on a dashboard widget.
type WidgetFieldValue struct {
	Label  string  `json:"label"`
	Value  string  `json:"value"`
	Raw    any     `json:"raw,omitempty"`
	Ratio  float64 `json:"ratio,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Format string  `json:"format,omitempty"`
}

// WidgetPayload is the normalized data returned by GET /api/v1/widgets/data.
type WidgetPayload struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Type        string             `json:"type"`
	Span        string             `json:"span"`
	Order       int                `json:"order"`
	Enabled     bool               `json:"enabled"`
	Builtin     bool               `json:"builtin"`
	Status      string             `json:"status"` // ok | degraded | error
	Error       string             `json:"error,omitempty"`
	Source      store.WidgetSourceSpec `json:"source"`
	Fields      []WidgetFieldValue `json:"fields,omitempty"`
	Series      []float64          `json:"series,omitempty"`
	Items       []map[string]any   `json:"items,omitempty"`
	RefreshedAt time.Time          `json:"refreshedAt"`
}

// Deps supplies control-plane dependencies to the widget engine.
type Deps struct {
	Platform     *platform.Adapter
	Store        store.Store
	Secrets      spi.SecretStore
	RemoteAccess func() spi.RemoteAccessProvider
	StartedAt    time.Time
	HTTPClient   *http.Client
}

// Engine evaluates built-in and custom declarative widgets server-side.
type Engine struct {
	deps Deps

	mu        sync.Mutex
	memSeries []float64
	appSeries []float64
}

// NewEngine constructs a widget engine.
func NewEngine(deps Deps) *Engine {
	if deps.StartedAt.IsZero() {
		deps.StartedAt = time.Now().UTC()
	}
	if deps.HTTPClient == nil {
		deps.HTTPClient = &http.Client{Timeout: httpPollTimeout}
	}
	return &Engine{deps: deps}
}

// DefaultSpecs returns the built-in declarative dashboard widgets.
func DefaultSpecs() []store.WidgetSpec {
	return []store.WidgetSpec{
		{
			ID:                 "host-resources",
			Title:              "Host & Daemon Gauges",
			Type:               "gauge_row",
			Span:               "2x1",
			Order:              1,
			Enabled:            true,
			RefreshIntervalSec: 15,
			Source:             store.WidgetSourceSpec{Kind: "system_metric", Query: "host_gauges"},
		},
		{
			ID:                 "daemon-history",
			Title:              "Daemon Memory Trend",
			Type:               "sparkline_chart",
			Span:               "2x1",
			Order:              2,
			Enabled:            true,
			RefreshIntervalSec: 15,
			Source:             store.WidgetSourceSpec{Kind: "system_metric", Query: "mem_alloc_mb"},
		},
		{
			ID:                 "pinned-services",
			Title:              "Managed Workloads",
			Type:               "service_list",
			Span:               "2x1",
			Order:              3,
			Enabled:            true,
			RefreshIntervalSec: 15,
			Source:             store.WidgetSourceSpec{Kind: "app_runtime", Query: "apps"},
		},
		{
			ID:                 "tailnet-peers",
			Title:              "Mesh & Tailscale Peers",
			Type:               "peer_list",
			Span:               "2x1",
			Order:              4,
			Enabled:            true,
			RefreshIntervalSec: 30,
			Source:             store.WidgetSourceSpec{Kind: "app_runtime", Query: "peers"},
		},
		{
			ID:                 "quick-actions",
			Title:              "Quick Control Actions",
			Type:               "action_bar",
			Span:               "4x1",
			Order:              5,
			Enabled:            true,
			RefreshIntervalSec: 60,
			Source:             store.WidgetSourceSpec{Kind: "system_metric", Query: "actions"},
		},
	}
}

// ListSpecs returns merged built-in and custom widget specifications sorted by order.
func (e *Engine) ListSpecs(ctx context.Context) ([]store.WidgetSpec, map[string]bool, error) {
	defaults := DefaultSpecs()
	builtinIDs := make(map[string]bool, len(defaults))
	merged := make(map[string]store.WidgetSpec, len(defaults))
	for _, spec := range defaults {
		builtinIDs[spec.ID] = true
		merged[spec.ID] = spec
	}

	if e.deps.Store != nil {
		custom, err := e.deps.Store.ListWidgets(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, spec := range custom {
			if spec.Span == "" {
				spec.Span = "1x1"
			}
			merged[spec.ID] = spec
		}
	}

	out := make([]store.WidgetSpec, 0, len(merged))
	for _, spec := range merged {
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out, builtinIDs, nil
}

// EvaluateAll evaluates all enabled widgets concurrently and returns normalized payloads.
func (e *Engine) EvaluateAll(ctx context.Context, includeDisabled bool) ([]WidgetPayload, error) {
	specs, builtinIDs, err := e.ListSpecs(ctx)
	if err != nil {
		return nil, err
	}

	var active []store.WidgetSpec
	for _, spec := range specs {
		if spec.Enabled || includeDisabled {
			active = append(active, spec)
		}
	}

	results := make([]WidgetPayload, len(active))
	var wg sync.WaitGroup
	for i, spec := range active {
		wg.Add(1)
		go func(idx int, sp store.WidgetSpec) {
			defer wg.Done()
			results[idx] = e.evaluateOne(ctx, sp, builtinIDs[sp.ID])
		}(i, spec)
	}
	wg.Wait()
	return results, nil
}

func (e *Engine) evaluateOne(ctx context.Context, spec store.WidgetSpec, isBuiltin bool) WidgetPayload {
	span := spec.Span
	if span == "" {
		span = "1x1"
	}
	out := WidgetPayload{
		ID:          spec.ID,
		Title:       spec.Title,
		Type:        spec.Type,
		Span:        span,
		Order:       spec.Order,
		Enabled:     spec.Enabled,
		Builtin:     isBuiltin,
		Status:      "ok",
		Source:      spec.Source,
		RefreshedAt: time.Now().UTC(),
	}

	switch strings.ToLower(strings.TrimSpace(spec.Source.Kind)) {
	case "system_metric", "":
		e.evalSystemMetric(ctx, spec, &out)
	case "app_runtime":
		e.evalAppRuntime(ctx, spec, &out)
	case "http_json":
		e.evalHTTPJSON(ctx, spec, &out)
	case "prometheus":
		e.evalPrometheus(ctx, spec, &out)
	default:
		out.Status = "error"
		out.Error = fmt.Sprintf("unsupported widget source kind %q", spec.Source.Kind)
	}
	return out
}

func (e *Engine) evalSystemMetric(ctx context.Context, spec store.WidgetSpec, out *WidgetPayload) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	memMB := float64(mem.Alloc) / (1024 * 1024)
	heapSysMB := float64(mem.Sys) / (1024 * 1024)
	goroutines := runtime.NumGoroutine()
	uptimeSec := int64(time.Since(e.deps.StartedAt).Seconds())

	var apps []store.AppRecord
	if e.deps.Store != nil {
		apps, _ = e.deps.Store.ListApps(ctx)
	}
	running := 0
	failed := 0
	for _, a := range apps {
		switch strings.ToLower(a.Status) {
		case "running", "healthy":
			running++
		case "error", "failed":
			failed++
		}
	}

	e.mu.Lock()
	e.memSeries = appendBounded(e.memSeries, round2(memMB), maxHistoryPoints)
	e.appSeries = appendBounded(e.appSeries, float64(running), maxHistoryPoints)
	memHist := append([]float64(nil), e.memSeries...)
	appHist := append([]float64(nil), e.appSeries...)
	e.mu.Unlock()

	if len(spec.Fields) > 0 {
		metricsMap := map[string]any{
			"uptime_sec":   uptimeSec,
			"goroutines":   goroutines,
			"mem_alloc_mb": round2(memMB),
			"mem_sys_mb":   round2(heapSysMB),
			"apps_total":   len(apps),
			"apps_running": running,
			"apps_failed":  failed,
		}
		for _, f := range spec.Fields {
			key := strings.TrimSpace(f.Metric)
			if key == "" {
				key = strings.TrimPrefix(strings.TrimSpace(f.JSONPath), "$.")
			}
			val, ok := metricsMap[key]
			if !ok {
				out.Fields = append(out.Fields, WidgetFieldValue{Label: f.Label, Value: "-", Format: f.Format, Unit: f.Unit})
				continue
			}
			out.Fields = append(out.Fields, WidgetFieldValue{
				Label:  f.Label,
				Value:  formatValue(val, f.Format, f.Unit),
				Raw:    val,
				Format: f.Format,
				Unit:   f.Unit,
			})
		}
		return
	}

	switch spec.Source.Query {
	case "mem_alloc_mb":
		out.Series = memHist
		out.Fields = []WidgetFieldValue{
			{Label: "Current Heap", Value: fmt.Sprintf("%.1f MB", memMB), Raw: round2(memMB), Unit: "MB", Format: "number"},
			{Label: "Samples", Value: fmt.Sprintf("%d", len(memHist)), Raw: len(memHist), Format: "number"},
		}
	case "running_apps":
		out.Series = appHist
		out.Fields = []WidgetFieldValue{
			{Label: "Running", Value: fmt.Sprintf("%d", running), Raw: running, Format: "number"},
		}
	case "actions":
		out.Items = []map[string]any{
			{"id": "refresh", "label": "Refresh Node", "icon": "refresh"},
			{"id": "deploy_app", "label": "Deploy App", "icon": "add"},
			{"id": "pair_device", "label": "Pair Device", "icon": "qr_code"},
			{"id": "providers", "label": "Providers", "icon": "hub"},
		}
	default:
		heapRatio := 0.0
		if heapSysMB > 0 {
			heapRatio = clamp01(memMB / heapSysMB)
		}
		appRatio := 0.0
		if len(apps) > 0 {
			appRatio = clamp01(float64(running) / float64(len(apps)))
		}
		goroutineRatio := clamp01(float64(goroutines) / 200.0)
		out.Fields = []WidgetFieldValue{
			{Label: "Daemon Heap", Value: fmt.Sprintf("%.1f / %.1f MB", memMB, heapSysMB), Raw: round2(memMB), Ratio: heapRatio, Unit: "MB", Format: "number"},
			{Label: "Active Stacks", Value: fmt.Sprintf("%d / %d running", running, len(apps)), Raw: running, Ratio: appRatio, Format: "number"},
			{Label: "Goroutines", Value: fmt.Sprintf("%d active", goroutines), Raw: goroutines, Ratio: goroutineRatio, Format: "number"},
			{Label: "Daemon Uptime", Value: formatDuration(uptimeSec), Raw: uptimeSec, Ratio: 1.0, Format: "duration"},
		}
	}
}

func (e *Engine) evalAppRuntime(ctx context.Context, spec store.WidgetSpec, out *WidgetPayload) {
	if strings.EqualFold(spec.Source.Query, "peers") || spec.Type == "peer_list" {
		var remote spi.RemoteAccessProvider
		if e.deps.RemoteAccess != nil {
			remote = e.deps.RemoteAccess()
		}
		if remote == nil {
			out.Status = "degraded"
			out.Fields = []WidgetFieldValue{{Label: "Remote Access", Value: "Not configured"}}
			return
		}
		id, idErr := remote.NodeIdentity(ctx)
		peers, peerErr := remote.ListPeers(ctx)
		if idErr != nil && peerErr != nil {
			out.Status = "degraded"
			out.Fields = []WidgetFieldValue{{Label: "Remote Access", Value: "Offline"}}
			return
		}
		onlinePeers := 0
		for _, p := range peers {
			ip := ""
			if len(p.IPs) > 0 {
				ip = p.IPs[0]
			}
			item := map[string]any{
				"id":       p.ID,
				"hostname": p.Hostname,
				"ip":       ip,
				"ips":      p.IPs,
				"os":       p.OS,
				"online":   p.Online,
			}
			if p.Online {
				onlinePeers++
			}
			out.Items = append(out.Items, item)
		}
		out.Fields = []WidgetFieldValue{
			{Label: "Node IP", Value: fallbackStr(id.IP, "disconnected")},
			{Label: "Hostname", Value: fallbackStr(id.Hostname, "-")},
			{Label: "Peers Online", Value: fmt.Sprintf("%d / %d", onlinePeers, len(peers)), Raw: onlinePeers},
		}
		return
	}

	var apps []store.AppRecord
	if e.deps.Store != nil {
		apps, _ = e.deps.Store.ListApps(ctx)
	}
	running := 0
	for _, a := range apps {
		if strings.EqualFold(a.Status, "running") {
			running++
		}
		out.Items = append(out.Items, map[string]any{
			"id":         a.ID,
			"name":       fallbackStr(a.Name, a.ID),
			"status":     a.Status,
			"accessMode": a.AccessMode,
			"url":        a.URL,
			"hostPort":   a.HostPort,
		})
	}
	out.Fields = []WidgetFieldValue{
		{Label: "Total Apps", Value: fmt.Sprintf("%d", len(apps)), Raw: len(apps), Format: "number"},
		{Label: "Running", Value: fmt.Sprintf("%d", running), Raw: running, Format: "number"},
	}
}

func (e *Engine) evalHTTPJSON(ctx context.Context, spec store.WidgetSpec, out *WidgetPayload) {
	targetURL, err := e.resolveTargetURL(ctx, spec.Source)
	if err != nil {
		out.Status = "error"
		out.Error = err.Error()
		return
	}
	body, err := e.fetchURL(ctx, targetURL, spec.Source.AuthSecretRef)
	if err != nil {
		out.Status = "error"
		out.Error = err.Error()
		return
	}

	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		out.Status = "error"
		out.Error = fmt.Sprintf("decode JSON: %v", err)
		return
	}

	for _, f := range spec.Fields {
		path := f.JSONPath
		if path == "" {
			path = f.Metric
		}
		val, found := evalSimpleJSONPath(parsed, path)
		if !found {
			out.Fields = append(out.Fields, WidgetFieldValue{
				Label:  f.Label,
				Value:  "-",
				Format: f.Format,
				Unit:   f.Unit,
			})
			continue
		}
		var ratio float64
		if num, ok := asFloat64(val); ok && strings.EqualFold(f.Format, "percent") {
			if num > 1 {
				ratio = clamp01(num / 100.0)
			} else {
				ratio = clamp01(num)
			}
		}
		out.Fields = append(out.Fields, WidgetFieldValue{
			Label:  f.Label,
			Value:  formatValue(val, f.Format, f.Unit),
			Raw:    val,
			Ratio:  ratio,
			Format: f.Format,
			Unit:   f.Unit,
		})
	}
}

func (e *Engine) evalPrometheus(ctx context.Context, spec store.WidgetSpec, out *WidgetPayload) {
	targetURL, err := e.resolveTargetURL(ctx, spec.Source)
	if err != nil {
		out.Status = "error"
		out.Error = err.Error()
		return
	}
	body, err := e.fetchURL(ctx, targetURL, spec.Source.AuthSecretRef)
	if err != nil {
		out.Status = "error"
		out.Error = err.Error()
		return
	}

	samples := parsePrometheusText(string(body))
	for _, f := range spec.Fields {
		metricKey := strings.TrimSpace(f.Metric)
		if metricKey == "" {
			metricKey = strings.TrimSpace(f.JSONPath)
		}
		val, found := lookupPrometheusSample(samples, metricKey)
		if !found {
			out.Fields = append(out.Fields, WidgetFieldValue{
				Label:  f.Label,
				Value:  "-",
				Format: f.Format,
				Unit:   f.Unit,
			})
			continue
		}
		out.Fields = append(out.Fields, WidgetFieldValue{
			Label:  f.Label,
			Value:  formatValue(val, f.Format, f.Unit),
			Raw:    val,
			Format: f.Format,
			Unit:   f.Unit,
		})
	}
}

func (e *Engine) resolveTargetURL(ctx context.Context, src store.WidgetSourceSpec) (string, error) {
	rawURL := strings.TrimSpace(src.URL)
	if rawURL == "" {
		return "", fmt.Errorf("widget source url is required")
	}

	if src.AppID != "" && e.deps.Store != nil {
		if app, err := e.deps.Store.GetApp(ctx, src.AppID); err == nil {
			host := "127.0.0.1"
			port := ""
			if app.HostPort > 0 {
				port = strconv.Itoa(app.HostPort)
			}
			if parsed, perr := url.Parse(app.URL); perr == nil && parsed.Hostname() != "" {
				host = parsed.Hostname()
				if port == "" && parsed.Port() != "" {
					port = parsed.Port()
				}
			}
			rawURL = strings.ReplaceAll(rawURL, "{{app.host}}", host)
			if port != "" {
				rawURL = strings.ReplaceAll(rawURL, "{{app.port}}", port)
			}
		}
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid http(s) widget URL %q", rawURL)
	}
	return parsed.String(), nil
}

func (e *Engine) fetchURL(ctx context.Context, targetURL, secretRef string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, httpPollTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.8")

	if secretRef != "" && e.deps.Secrets != nil {
		if secVal, serr := e.deps.Secrets.Get(reqCtx, secretRef); serr == nil && strings.TrimSpace(secVal) != "" {
			if strings.Contains(secVal, " ") {
				req.Header.Set("Authorization", secVal)
			} else {
				req.Header.Set("Authorization", "Bearer "+secVal)
			}
		}
	}

	resp, err := e.deps.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// evalSimpleJSONPath resolves paths like $.a.b[0].c or a.b.c over decoded JSON.
func evalSimpleJSONPath(root any, path string) (any, bool) {
	p := strings.TrimSpace(path)
	if p == "" {
		return nil, false
	}
	p = strings.TrimPrefix(p, "$")
	p = strings.TrimPrefix(p, ".")
	if p == "" {
		return root, true
	}

	cur := root
	for _, seg := range strings.Split(p, ".") {
		if seg == "" {
			continue
		}
		key := seg
		idx := -1
		if open := strings.IndexByte(seg, '['); open >= 0 && strings.HasSuffix(seg, "]") {
			key = seg[:open]
			idxStr := seg[open+1 : len(seg)-1]
			parsedIdx, err := strconv.Atoi(idxStr)
			if err != nil || parsedIdx < 0 {
				return nil, false
			}
			idx = parsedIdx
		}
		if key != "" {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			val, exists := m[key]
			if !exists {
				return nil, false
			}
			cur = val
		}
		if idx >= 0 {
			arr, ok := cur.([]any)
			if !ok || idx >= len(arr) {
				return nil, false
			}
			cur = arr[idx]
		}
	}
	return cur, true
}

func parsePrometheusText(raw string) map[string]float64 {
	out := make(map[string]float64)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		nameAndLabels := fields[0]
		out[nameAndLabels] = val
		if brace := strings.IndexByte(nameAndLabels, '{'); brace > 0 {
			base := nameAndLabels[:brace]
			if _, exists := out[base]; !exists {
				out[base] = val
			}
		}
	}
	return out
}

func lookupPrometheusSample(samples map[string]float64, metric string) (float64, bool) {
	if val, ok := samples[metric]; ok {
		return val, true
	}
	for k, v := range samples {
		if strings.HasPrefix(k, metric+"{") {
			return v, true
		}
	}
	return 0, false
}

func formatValue(val any, format, unit string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "percent":
		if num, ok := asFloat64(val); ok {
			if num <= 1.0 && num >= 0 {
				num *= 100
			}
			return fmt.Sprintf("%.1f%%", num)
		}
	case "bytes":
		if num, ok := asFloat64(val); ok {
			return formatBytes(num)
		}
	case "duration":
		if num, ok := asFloat64(val); ok {
			return formatDuration(int64(num))
		}
	case "number":
		if num, ok := asFloat64(val); ok {
			var s string
			if num == float64(int64(num)) {
				s = fmt.Sprintf("%d", int64(num))
			} else {
				s = fmt.Sprintf("%.2f", num)
			}
			if unit != "" {
				return s + " " + unit
			}
			return s
		}
	}
	s := fmt.Sprintf("%v", val)
	if unit != "" {
		return s + " " + unit
	}
	return s
}

func formatBytes(b float64) string {
	const kb = 1024.0
	const mb = kb * 1024
	const gb = mb * 1024
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", b/gb)
	case b >= mb:
		return fmt.Sprintf("%.1f MB", b/mb)
	case b >= kb:
		return fmt.Sprintf("%.1f KB", b/kb)
	default:
		return fmt.Sprintf("%.0f B", b)
	}
}

func formatDuration(sec int64) string {
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%dm %ds", sec/60, sec%60)
	}
	return fmt.Sprintf("%dh %dm", sec/3600, (sec%3600)/60)
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func appendBounded(slice []float64, val float64, max int) []float64 {
	slice = append(slice, val)
	if len(slice) > max {
		slice = slice[len(slice)-max:]
	}
	return slice
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func fallbackStr(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}
