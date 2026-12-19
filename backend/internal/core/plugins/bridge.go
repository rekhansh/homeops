// Package plugins implements the Tier 3 out-of-process plugin bridge (JSON-RPC over stdio)
// and EventBus webhook subscriptions with optional HMAC-SHA256 signing.
package plugins

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

// ProcessRunner invokes out-of-process JSON-RPC plugin commands.
type ProcessRunner interface {
	Call(ctx context.Context, command string, args []string, stdinJSON []byte) ([]byte, error)
}

type osProcessRunner struct{}

func (osProcessRunner) Call(ctx context.Context, command string, args []string, stdinJSON []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stdin = bytes.NewReader(stdinJSON)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("%s: %w (%s)", command, err, strings.TrimSpace(out.String()))
	}
	return out.Bytes(), nil
}

// RegisterRequest creates or updates a Tier 3 plugin or EventBus webhook subscription.
type RegisterRequest struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"` // webhook | process
	URL     string   `json:"url,omitempty"`
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	Events  []string `json:"events,omitempty"`
	Secret  string   `json:"secret,omitempty"`
	Enabled bool     `json:"enabled"`
}

// Bridge manages Tier 3 out-of-process plugins and EventBus webhook dispatch.
type Bridge struct {
	store      store.Store
	secrets    spi.SecretStore
	bus        *events.Bus
	httpClient *http.Client
	procRunner ProcessRunner
}

// NewBridge constructs a Tier 3 plugin Bridge.
func NewBridge(st store.Store, sec spi.SecretStore, bus *events.Bus) *Bridge {
	return &Bridge{
		store:      st,
		secrets:    sec,
		bus:        bus,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		procRunner: osProcessRunner{},
	}
}

// Start subscribes to EventBus and dispatches matching events to enabled plugins/webhooks.
func (b *Bridge) Start(ctx context.Context) {
	if b.bus == nil {
		return
	}
	ch, unsub := b.bus.Subscribe(64)
	go func() {
		defer unsub()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				_ = b.DispatchEvent(ctx, ev)
			}
		}
	}()
}

// Register saves a Tier 3 plugin or webhook and stores any signing secret encrypted.
func (b *Bridge) Register(ctx context.Context, req RegisterRequest) (store.ExternalPlugin, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "webhook"
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = slugify(req.Name)
	}
	if id == "" {
		return store.ExternalPlugin{}, fmt.Errorf("plugin id or name is required")
	}
	if kind == "webhook" && strings.TrimSpace(req.URL) == "" {
		return store.ExternalPlugin{}, fmt.Errorf("webhook url is required")
	}
	if kind == "process" && strings.TrimSpace(req.Command) == "" {
		return store.ExternalPlugin{}, fmt.Errorf("process command is required")
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = id
	}
	plug := store.ExternalPlugin{
		ID:      id,
		Name:    name,
		Kind:    kind,
		URL:     strings.TrimSpace(req.URL),
		Command: strings.TrimSpace(req.Command),
		Args:    req.Args,
		Events:  req.Events,
		Enabled: req.Enabled,
	}
	if strings.TrimSpace(req.Secret) != "" && b.secrets != nil {
		if err := b.secrets.Set(ctx, pluginSecretKey(id), strings.TrimSpace(req.Secret)); err != nil {
			return store.ExternalPlugin{}, err
		}
	}
	if err := b.store.SavePlugin(ctx, plug); err != nil {
		return store.ExternalPlugin{}, err
	}
	return plug, nil
}

// Ping verifies an external plugin process (JSON-RPC health) or webhook endpoint.
func (b *Bridge) Ping(ctx context.Context, id string) (store.ExternalPlugin, error) {
	plug, err := b.findPlugin(ctx, id)
	if err != nil {
		return store.ExternalPlugin{}, err
	}

	var pingErr error
	switch plug.Kind {
	case "process":
		rpcReq, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "health",
		})
		_, pingErr = b.procRunner.Call(ctx, plug.Command, plug.Args, rpcReq)
	case "webhook":
		pingErr = b.sendWebhook(ctx, plug, events.Event{
			Type:      "plugin.ping",
			Status:    "ok",
			Message:   "homeops plugin ping",
			Timestamp: time.Now().UTC(),
		})
	default:
		pingErr = fmt.Errorf("unsupported plugin kind %q", plug.Kind)
	}

	plug.LastPingAt = time.Now().UTC()
	if pingErr != nil {
		plug.LastStatus = "error"
		plug.LastError = pingErr.Error()
		_ = b.store.SavePlugin(ctx, plug)
		return plug, pingErr
	}
	plug.LastStatus = "healthy"
	plug.LastError = ""
	_ = b.store.SavePlugin(ctx, plug)
	return plug, nil
}

// DispatchEvent delivers ev to all enabled plugins subscribed to ev.Type (or all events when Events is empty).
func (b *Bridge) DispatchEvent(ctx context.Context, ev events.Event) error {
	if b.store == nil {
		return nil
	}
	list, err := b.store.ListPlugins(ctx)
	if err != nil {
		return err
	}
	for _, plug := range list {
		if !plug.Enabled {
			continue
		}
		if len(plug.Events) > 0 && !slices.Contains(plug.Events, "*") && !slices.Contains(plug.Events, ev.Type) {
			continue
		}
		switch plug.Kind {
		case "webhook":
			_ = b.sendWebhook(ctx, plug, ev)
		case "process":
			rpcReq, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"method":  "event",
				"params":  ev,
			})
			_, _ = b.procRunner.Call(ctx, plug.Command, plug.Args, rpcReq)
		}
	}
	return nil
}

func (b *Bridge) sendWebhook(ctx context.Context, plug store.ExternalPlugin, ev events.Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, plug.URL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-HomeOps-Event", ev.Type)

	if b.secrets != nil {
		if secret, serr := b.secrets.Get(ctx, pluginSecretKey(plug.ID)); serr == nil && secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(payload)
			req.Header.Set("X-HomeOps-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return nil
}

func (b *Bridge) findPlugin(ctx context.Context, id string) (store.ExternalPlugin, error) {
	list, err := b.store.ListPlugins(ctx)
	if err != nil {
		return store.ExternalPlugin{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return store.ExternalPlugin{}, store.ErrNotFound
}

func pluginSecretKey(id string) string {
	return "plugins." + id + ".secret"
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
