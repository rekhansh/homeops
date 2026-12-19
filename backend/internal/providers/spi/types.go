// Package spi defines the Service Provider Interfaces and metadata contracts
// implemented by all pluggable infrastructure providers in homeops.
package spi

import (
	"context"
	"encoding/json"
	"time"
)

// ProviderCategory identifies the infrastructure layer a provider belongs to.
type ProviderCategory string

const (
	CategoryRuntime      ProviderCategory = "runtime"
	CategoryRemoteAccess ProviderCategory = "remote_access"
	CategoryIngress      ProviderCategory = "ingress"
	CategoryCert         ProviderCategory = "cert"
	CategoryDNS          ProviderCategory = "dns"
	CategoryCatalog      ProviderCategory = "catalog"
	CategoryBackup       ProviderCategory = "backup"
	CategoryNotifier     ProviderCategory = "notifier"
	CategoryAuth         ProviderCategory = "auth"
	CategorySecretStore  ProviderCategory = "secret_store"
	CategoryAI           ProviderCategory = "ai"
)

// ProviderMeta describes a provider's identity, capabilities, and JSON Schema config form.
type ProviderMeta struct {
	ID           string           `json:"id"`
	Category     ProviderCategory `json:"category"`
	DisplayName  string           `json:"displayName"`
	Version      string           `json:"version"`
	Description  string           `json:"description,omitempty"`
	Capabilities []string         `json:"capabilities,omitempty"`
	ConfigSchema json.RawMessage  `json:"configSchema"`
}

// HealthState represents the health level returned by Provider.HealthCheck.
type HealthState string

const (
	HealthHealthy   HealthState = "healthy"
	HealthDegraded  HealthState = "degraded"
	HealthUnhealthy HealthState = "unhealthy"
)

// HealthStatus reports live provider readiness and diagnostic details.
type HealthStatus struct {
	State           HealthState `json:"state"`
	Message         string      `json:"message,omitempty"`
	CheckedAt       time.Time   `json:"checkedAt"`
	StatusCode      string      `json:"statusCode,omitempty"`
	NextSteps       []string    `json:"nextSteps,omitempty"`
	CopyableCommand string      `json:"copyableCommand,omitempty"`
	CopyableLabel   string      `json:"copyableLabel,omitempty"`
}

// SecretReader provides scoped read access to decrypted provider credentials.
type SecretReader interface {
	Get(ctx context.Context, key string) (string, error)
}

// Provider is the base contract implemented by every homeops provider.
type Provider interface {
	Meta() ProviderMeta
	Configure(ctx context.Context, cfg map[string]any, secrets SecretReader) error
	HealthCheck(ctx context.Context) (HealthStatus, error)
}
