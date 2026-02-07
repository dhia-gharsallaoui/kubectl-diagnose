package hypothesis

import "sync"

// Registry is a thread-safe store of hypotheses.
type Registry struct {
	mu         sync.RWMutex
	hypotheses map[string]Hypothesis
	order      []string // insertion order
}

// NewRegistry creates an empty hypothesis registry.
func NewRegistry() *Registry {
	return &Registry{
		hypotheses: make(map[string]Hypothesis),
	}
}

// Register adds a hypothesis to the registry. If a hypothesis with the same
// ID already exists, it is overwritten.
func (r *Registry) Register(h Hypothesis) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.hypotheses[h.ID()]; !exists {
		r.order = append(r.order, h.ID())
	}
	r.hypotheses[h.ID()] = h
}

// Get returns a hypothesis by ID, or nil if not found.
func (r *Registry) Get(id string) Hypothesis {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hypotheses[id]
}

// All returns all registered hypotheses in insertion order.
func (r *Registry) All() []Hypothesis {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Hypothesis, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.hypotheses[id])
	}
	return out
}

// Len returns the number of registered hypotheses.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.hypotheses)
}
