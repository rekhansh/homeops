// Package ai implements AIProvider backends (Ollama, OpenAI-compatible, Gemini, Anthropic)
// for safe, log-backed homelab diagnostics.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

const (
	defaultAITimeout   = 30 * time.Second
	maxAIResponseBytes = 1024 * 1024
)

func doJSONPost(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("AI upstream HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func resolveSecretField(ctx context.Context, cfg map[string]any, secrets spi.SecretReader, field, storeKey string) string {
	if v, ok := cfg[field].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if secrets != nil {
		if v, err := secrets.Get(ctx, storeKey); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// --- 1. Ollama (Local) ---

type OllamaProvider struct {
	mu         sync.RWMutex
	baseURL    string
	model      string
	httpClient *http.Client
}

func NewOllamaProvider() *OllamaProvider {
	return &OllamaProvider{
		baseURL:    "http://127.0.0.1:11434",
		model:      "llama3.2",
		httpClient: &http.Client{Timeout: defaultAITimeout},
	}
}

func (p *OllamaProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "ollama",
		Category:     spi.CategoryAI,
		DisplayName:  "Ollama (Local AI)",
		Version:      "0.1.0",
		Description:  "Private on-node LLM diagnostics via a local or LAN Ollama server.",
		Capabilities: []string{"local", "diagnostics_chat"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"baseUrl":{"type":"string","title":"Ollama Base URL","default":"http://127.0.0.1:11434"},
				"model":{"type":"string","title":"Model Name","default":"llama3.2"}
			}
		}`),
	}
}

func (p *OllamaProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if u, ok := cfg["baseUrl"].(string); ok && strings.TrimSpace(u) != "" {
		p.baseURL = strings.TrimRight(strings.TrimSpace(u), "/")
	}
	if m, ok := cfg["model"].(string); ok && strings.TrimSpace(m) != "" {
		p.model = strings.TrimSpace(m)
	}
	return nil
}

func (p *OllamaProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	baseURL, model, client := p.baseURL, p.model, p.httpClient
	p.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/tags", nil)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "Ollama unreachable: " + err.Error(), CheckedAt: time.Now()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: fmt.Sprintf("Ollama HTTP %d", resp.StatusCode), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: fmt.Sprintf("Ollama ready (%s)", model), CheckedAt: time.Now()}, nil
}

func (p *OllamaProvider) Chat(ctx context.Context, messages []spi.ChatMessage) (spi.ChatMessage, error) {
	p.mu.RLock()
	baseURL, model, client := p.baseURL, p.model, p.httpClient
	p.mu.RUnlock()

	raw, err := doJSONPost(ctx, client, baseURL+"/api/chat", nil, map[string]any{
		"model":    model,
		"messages": messages,
		"stream":   false,
	})
	if err != nil {
		return spi.ChatMessage{}, err
	}
	var out struct {
		Message spi.ChatMessage `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return spi.ChatMessage{}, fmt.Errorf("decode ollama response: %w", err)
	}
	if out.Message.Role == "" {
		out.Message.Role = "assistant"
	}
	return out.Message, nil
}

// --- 2. OpenAI-Compatible ---

type OpenAICompatibleProvider struct {
	mu         sync.RWMutex
	baseURL    string
	model      string
	apiKey     string
	httpClient *http.Client
}

func NewOpenAICompatibleProvider() *OpenAICompatibleProvider {
	return &OpenAICompatibleProvider{
		baseURL:    "https://api.openai.com/v1",
		model:      "gpt-4o-mini",
		httpClient: &http.Client{Timeout: defaultAITimeout},
	}
}

func (p *OpenAICompatibleProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "openai_compatible",
		Category:     spi.CategoryAI,
		DisplayName:  "OpenAI / Compatible API",
		Version:      "0.1.0",
		Description:  "Works with OpenAI, OpenRouter, LiteLLM, vLLM, or LM Studio endpoints.",
		Capabilities: []string{"cloud_or_lan", "diagnostics_chat"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["baseUrl","model"],
			"properties":{
				"baseUrl":{"type":"string","title":"API Base URL","default":"https://api.openai.com/v1"},
				"model":{"type":"string","title":"Model Name","default":"gpt-4o-mini"},
				"apiKey":{"type":"string","title":"API Key","format":"secret"}
			}
		}`),
	}
}

func (p *OpenAICompatibleProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if u, ok := cfg["baseUrl"].(string); ok && strings.TrimSpace(u) != "" {
		p.baseURL = strings.TrimRight(strings.TrimSpace(u), "/")
	}
	if m, ok := cfg["model"].(string); ok && strings.TrimSpace(m) != "" {
		p.model = strings.TrimSpace(m)
	}
	if key := resolveSecretField(ctx, cfg, secrets, "apiKey", "providers.ai.openai_compatible.apiKey"); key != "" {
		p.apiKey = key
	}
	return nil
}

func (p *OpenAICompatibleProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	baseURL, model, apiKey := p.baseURL, p.model, p.apiKey
	p.mu.RUnlock()
	if apiKey == "" && strings.Contains(baseURL, "api.openai.com") {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "apiKey not configured", CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: fmt.Sprintf("configured (%s • %s)", model, baseURL), CheckedAt: time.Now()}, nil
}

func (p *OpenAICompatibleProvider) Chat(ctx context.Context, messages []spi.ChatMessage) (spi.ChatMessage, error) {
	p.mu.RLock()
	baseURL, model, apiKey, client := p.baseURL, p.model, p.apiKey, p.httpClient
	p.mu.RUnlock()

	headers := map[string]string{}
	if apiKey != "" {
		headers["Authorization"] = "Bearer " + apiKey
	}
	raw, err := doJSONPost(ctx, client, baseURL+"/chat/completions", headers, map[string]any{
		"model":    model,
		"messages": messages,
	})
	if err != nil {
		return spi.ChatMessage{}, err
	}
	var out struct {
		Choices []struct {
			Message spi.ChatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return spi.ChatMessage{}, fmt.Errorf("decode openai response: %w", err)
	}
	if len(out.Choices) == 0 {
		return spi.ChatMessage{}, fmt.Errorf("empty choices from AI endpoint")
	}
	msg := out.Choices[0].Message
	if msg.Role == "" {
		msg.Role = "assistant"
	}
	return msg, nil
}

// --- 3. Google Gemini ---

type GeminiProvider struct {
	mu         sync.RWMutex
	baseURL    string
	model      string
	apiKey     string
	httpClient *http.Client
}

func NewGeminiProvider() *GeminiProvider {
	return &GeminiProvider{
		baseURL:    "https://generativelanguage.googleapis.com/v1beta",
		model:      "gemini-2.5-flash",
		httpClient: &http.Client{Timeout: defaultAITimeout},
	}
}

func (p *GeminiProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "gemini",
		Category:     spi.CategoryAI,
		DisplayName:  "Google Gemini",
		Version:      "0.1.0",
		Description:  "Log-backed diagnostics powered by Gemini models.",
		Capabilities: []string{"cloud", "diagnostics_chat"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["apiKey"],
			"properties":{
				"model":{"type":"string","title":"Gemini Model","default":"gemini-2.5-flash"},
				"apiKey":{"type":"string","title":"Gemini API Key","format":"secret"}
			}
		}`),
	}
}

func (p *GeminiProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m, ok := cfg["model"].(string); ok && strings.TrimSpace(m) != "" {
		p.model = strings.TrimSpace(m)
	}
	if key := resolveSecretField(ctx, cfg, secrets, "apiKey", "providers.ai.gemini.apiKey"); key != "" {
		p.apiKey = key
	}
	return nil
}

func (p *GeminiProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	model, apiKey := p.model, p.apiKey
	p.mu.RUnlock()
	if apiKey == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "Gemini apiKey not configured", CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: fmt.Sprintf("Gemini ready (%s)", model), CheckedAt: time.Now()}, nil
}

func (p *GeminiProvider) Chat(ctx context.Context, messages []spi.ChatMessage) (spi.ChatMessage, error) {
	p.mu.RLock()
	baseURL, model, apiKey, client := p.baseURL, p.model, p.apiKey, p.httpClient
	p.mu.RUnlock()
	if apiKey == "" {
		return spi.ChatMessage{}, fmt.Errorf("gemini apiKey is not configured")
	}

	var sysParts []string
	var contents []map[string]any
	for _, m := range messages {
		if strings.EqualFold(m.Role, "system") {
			sysParts = append(sysParts, m.Content)
			continue
		}
		role := "user"
		if strings.EqualFold(m.Role, "assistant") || strings.EqualFold(m.Role, "model") {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]string{{"text": m.Content}},
		})
	}
	reqBody := map[string]any{"contents": contents}
	if len(sysParts) > 0 {
		reqBody["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": strings.Join(sysParts, "\n")}},
		}
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", baseURL, model, apiKey)
	raw, err := doJSONPost(ctx, client, endpoint, nil, reqBody)
	if err != nil {
		return spi.ChatMessage{}, err
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return spi.ChatMessage{}, fmt.Errorf("decode gemini response: %w", err)
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return spi.ChatMessage{}, fmt.Errorf("empty response from Gemini")
	}
	return spi.ChatMessage{Role: "assistant", Content: out.Candidates[0].Content.Parts[0].Text}, nil
}

// --- 4. Anthropic ---

type AnthropicProvider struct {
	mu         sync.RWMutex
	baseURL    string
	model      string
	apiKey     string
	httpClient *http.Client
}

func NewAnthropicProvider() *AnthropicProvider {
	return &AnthropicProvider{
		baseURL:    "https://api.anthropic.com/v1",
		model:      "claude-3-5-sonnet-latest",
		httpClient: &http.Client{Timeout: defaultAITimeout},
	}
}

func (p *AnthropicProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "anthropic",
		Category:     spi.CategoryAI,
		DisplayName:  "Anthropic Claude",
		Version:      "0.1.0",
		Description:  "Log-backed diagnostics powered by Anthropic Claude models.",
		Capabilities: []string{"cloud", "diagnostics_chat"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["apiKey"],
			"properties":{
				"model":{"type":"string","title":"Claude Model","default":"claude-3-5-sonnet-latest"},
				"apiKey":{"type":"string","title":"Anthropic API Key","format":"secret"}
			}
		}`),
	}
}

func (p *AnthropicProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m, ok := cfg["model"].(string); ok && strings.TrimSpace(m) != "" {
		p.model = strings.TrimSpace(m)
	}
	if key := resolveSecretField(ctx, cfg, secrets, "apiKey", "providers.ai.anthropic.apiKey"); key != "" {
		p.apiKey = key
	}
	return nil
}

func (p *AnthropicProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	model, apiKey := p.model, p.apiKey
	p.mu.RUnlock()
	if apiKey == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "Anthropic apiKey not configured", CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: fmt.Sprintf("Anthropic ready (%s)", model), CheckedAt: time.Now()}, nil
}

func (p *AnthropicProvider) Chat(ctx context.Context, messages []spi.ChatMessage) (spi.ChatMessage, error) {
	p.mu.RLock()
	baseURL, model, apiKey, client := p.baseURL, p.model, p.apiKey, p.httpClient
	p.mu.RUnlock()
	if apiKey == "" {
		return spi.ChatMessage{}, fmt.Errorf("anthropic apiKey is not configured")
	}

	var sysParts []string
	var turns []spi.ChatMessage
	for _, m := range messages {
		if strings.EqualFold(m.Role, "system") {
			sysParts = append(sysParts, m.Content)
			continue
		}
		turns = append(turns, m)
	}
	reqBody := map[string]any{
		"model":      model,
		"max_tokens": 1024,
		"messages":   turns,
	}
	if len(sysParts) > 0 {
		reqBody["system"] = strings.Join(sysParts, "\n")
	}

	raw, err := doJSONPost(ctx, client, baseURL+"/messages", map[string]string{
		"x-api-key":         apiKey,
		"anthropic-version": "2023-06-01",
	}, reqBody)
	if err != nil {
		return spi.ChatMessage{}, err
	}
	var out struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return spi.ChatMessage{}, fmt.Errorf("decode anthropic response: %w", err)
	}
	if len(out.Content) == 0 {
		return spi.ChatMessage{}, fmt.Errorf("empty response from Anthropic")
	}
	return spi.ChatMessage{Role: "assistant", Content: out.Content[0].Text}, nil
}
