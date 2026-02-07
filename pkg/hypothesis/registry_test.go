package hypothesis

import (
	"context"
	"sync"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// stubHypothesis is a minimal hypothesis for testing the registry.
type stubHypothesis struct {
	id   string
	name string
}

func (s *stubHypothesis) ID() string                           { return s.id }
func (s *stubHypothesis) Name() string                         { return s.name }
func (s *stubHypothesis) Description() string                  { return "stub" }
func (s *stubHypothesis) RequiredSignals() []SignalRequirement { return nil }
func (s *stubHypothesis) Evaluate(_ context.Context, _ *evidence.EvidenceBag) (*EvaluationResult, error) {
	return &EvaluationResult{HypothesisID: s.id, Score: 0.5, Confidence: ConfidenceMedium}, nil
}

func TestRegistry_RegisterAndGet(t *testing.T) {
	r := NewRegistry()
	h := &stubHypothesis{id: "cpu-throttle", name: "CPU Throttling"}
	r.Register(h)

	got := r.Get("cpu-throttle")
	if got == nil {
		t.Fatal("expected hypothesis, got nil")
	}
	if got.ID() != "cpu-throttle" {
		t.Errorf("ID() = %q; want cpu-throttle", got.ID())
	}
}

func TestRegistry_GetNotFound(t *testing.T) {
	r := NewRegistry()
	if r.Get("nonexistent") != nil {
		t.Error("expected nil for nonexistent hypothesis")
	}
}

func TestRegistry_All_InsertionOrder(t *testing.T) {
	r := NewRegistry()
	r.Register(&stubHypothesis{id: "a", name: "A"})
	r.Register(&stubHypothesis{id: "b", name: "B"})
	r.Register(&stubHypothesis{id: "c", name: "C"})

	all := r.All()
	if len(all) != 3 {
		t.Fatalf("expected 3 hypotheses; got %d", len(all))
	}
	if all[0].ID() != "a" || all[1].ID() != "b" || all[2].ID() != "c" {
		t.Errorf("unexpected order: %s, %s, %s", all[0].ID(), all[1].ID(), all[2].ID())
	}
}

func TestRegistry_Overwrite(t *testing.T) {
	r := NewRegistry()
	r.Register(&stubHypothesis{id: "a", name: "original"})
	r.Register(&stubHypothesis{id: "a", name: "updated"})

	if r.Len() != 1 {
		t.Errorf("expected 1 hypothesis after overwrite; got %d", r.Len())
	}
	if r.Get("a").Name() != "updated" {
		t.Errorf("expected updated name; got %q", r.Get("a").Name())
	}
}

func TestRegistry_ConcurrentAccess(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := string(rune('a' + n%26))
			r.Register(&stubHypothesis{id: id, name: id})
			r.Get(id)
			r.All()
			r.Len()
		}(i)
	}
	wg.Wait()
}
