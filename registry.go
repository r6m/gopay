package gopay

import (
	"fmt"
	"strings"
	"sync"
)

var defaultRegistry = newRegistry()

type registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func newRegistry() *registry {
	return &registry{
		providers: make(map[string]Provider),
	}
}

// UseProviders registers providers in a global thread-safe registry.
//
// It panics when a provider is nil, has an empty name, or is registered twice.
func UseProviders(providers ...Provider) {
	defaultRegistry.use(providers...)
}

// GetProvider returns a provider by its registered name.
func GetProvider(name string) (Provider, error) {
	return defaultRegistry.get(name)
}

func (r *registry) use(providers ...Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, p := range providers {
		if p == nil {
			panic("gopay: cannot register nil provider")
		}
		name := normalizeName(p.Name())
		if name == "" {
			panic("gopay: provider name cannot be empty")
		}
		if _, exists := r.providers[name]; exists {
			panic(fmt.Sprintf("gopay: provider %q already registered", name))
		}
		r.providers[name] = p
	}
}

func (r *registry) get(name string) (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	normalizedName := normalizeName(name)
	p, ok := r.providers[normalizedName]
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", name, ErrProviderNotFound)
	}
	return p, nil
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
