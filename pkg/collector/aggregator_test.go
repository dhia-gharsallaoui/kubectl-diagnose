package collector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// mockCollector is a simple mock for testing the aggregator.
type mockCollector struct {
	name      string
	available bool
	signals   []evidence.Signal
	err       error
}

func (m *mockCollector) Name() string                     { return m.name }
func (m *mockCollector) Type() evidence.SignalType        { return evidence.SignalTypeMetric }
func (m *mockCollector) Available(_ context.Context) bool { return m.available }
func (m *mockCollector) Collect(_ context.Context, _ evidence.Target, _ evidence.TimeWindow) ([]evidence.Signal, error) {
	return m.signals, m.err
}

func TestAggregator_CollectAll(t *testing.T) {
	now := time.Now()
	target := evidence.Target{Kind: "pod", Name: "test", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	c1 := &mockCollector{
		name:      "prom",
		available: true,
		signals: []evidence.Signal{
			{Name: "cpu_usage", Type: evidence.SignalTypeMetric, Value: 0.8},
		},
	}
	c2 := &mockCollector{
		name:      "k8s",
		available: true,
		signals: []evidence.Signal{
			{Name: "pod_status", Type: evidence.SignalTypeStatus},
			{Name: "k8s_event", Type: evidence.SignalTypeEvent},
		},
	}

	agg := NewAggregator(c1, c2)
	bag, errs := agg.CollectAll(context.Background(), target, window)

	if len(errs) != 0 {
		t.Errorf("expected no errors; got %v", errs)
	}
	if bag.Len() != 3 {
		t.Errorf("expected 3 signals; got %d", bag.Len())
	}
}

func TestAggregator_PartialFailure(t *testing.T) {
	now := time.Now()
	target := evidence.Target{Kind: "pod", Name: "test", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	c1 := &mockCollector{
		name:      "prom",
		available: true,
		err:       errors.New("connection refused"),
	}
	c2 := &mockCollector{
		name:      "k8s",
		available: true,
		signals: []evidence.Signal{
			{Name: "pod_status", Type: evidence.SignalTypeStatus},
		},
	}

	agg := NewAggregator(c1, c2)
	bag, errs := agg.CollectAll(context.Background(), target, window)

	if len(errs) != 1 {
		t.Errorf("expected 1 error; got %d: %v", len(errs), errs)
	}
	if bag.Len() != 1 {
		t.Errorf("expected 1 signal from successful collector; got %d", bag.Len())
	}
}

func TestAggregator_UnavailableCollector(t *testing.T) {
	now := time.Now()
	target := evidence.Target{Kind: "pod", Name: "test", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	c1 := &mockCollector{
		name:      "prom",
		available: false,
	}
	c2 := &mockCollector{
		name:      "k8s",
		available: true,
		signals: []evidence.Signal{
			{Name: "pod_status", Type: evidence.SignalTypeStatus},
		},
	}

	agg := NewAggregator(c1, c2)
	bag, errs := agg.CollectAll(context.Background(), target, window)

	if len(errs) != 1 {
		t.Errorf("expected 1 unavailability error; got %d", len(errs))
	}
	if bag.Len() != 1 {
		t.Errorf("expected 1 signal; got %d", bag.Len())
	}
}

func TestAggregator_EmptyCollectors(t *testing.T) {
	now := time.Now()
	target := evidence.Target{Kind: "pod", Name: "test", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	agg := NewAggregator()
	bag, errs := agg.CollectAll(context.Background(), target, window)

	if len(errs) != 0 {
		t.Errorf("expected no errors; got %v", errs)
	}
	if bag.Len() != 0 {
		t.Errorf("expected 0 signals; got %d", bag.Len())
	}
}
