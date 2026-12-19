// Package registry provides thread-safe registration and discovery for homeops providers.
package registry

import (
	"fmt"
	"sort"
	"sync"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// Factory instantiates a concrete provider implementation.
type Factory func() spi.Provider

// Registry stores provider factories indexed by category and provider ID.
type Registry struct {
	mu        sync.RWMutex
	factories map[spi.ProviderCategory]map[string]Factory
}

// New creates an empty provider registry.
func New() *Registry {
	return &Registry{
		factories: make(map[spi.ProviderCategory]map[string]Factory),
	}
}

// Register adds a provider factory under its declared category and ID.
func (r *Registry) Register(factory Factory) error {
	if factory == nil {
		return fmt.Errorf("provider factory cannot be nil")
	}
	instance := factory()
	meta := instance.Meta()
	if meta.Category == "" || meta.ID == "" {
		return fmt.Errorf("provider metadata must define non-empty category and id")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.factories[meta.Category] == nil {
		r.factories[meta.Category] = make(map[string]Factory)
	}
	if _, exists := r.factories[meta.Category][meta.ID]; exists {
		return fmt.Errorf("provider %s/%s already registered", meta.Category, meta.ID)
	}
	r.factories[meta.Category][meta.ID] = factory
	return nil
}

// Create instantiates a registered provider by category and ID.
func (r *Registry) Create(category spi.ProviderCategory, id string) (spi.Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	catMap := r.factories[category]
	factory, ok := catMap[id]
	if !ok {
		return nil, fmt.Errorf("provider %s/%s not found", category, id)
	}
	return factory(), nil
}

// ListMeta returns sorted metadata descriptors for all registered providers.
func (r *Registry) ListMeta() []spi.ProviderMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []spi.ProviderMeta
	for _, catMap := range r.factories {
		for _, factory := range catMap {
			out = append(out, factory().Meta())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].ID < out[j].ID
	})
	return out
}
