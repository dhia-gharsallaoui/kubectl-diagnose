package diagnosis

import (
	"context"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/collector"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

// mockCollector returns predefined signals.
type mockCollector struct {
	signals []evidence.Signal
}

func (m *mockCollector) Name() string                     { return "mock" }
func (m *mockCollector) Type() evidence.SignalType        { return evidence.SignalTypeMetric }
func (m *mockCollector) Available(_ context.Context) bool { return true }
func (m *mockCollector) Collect(_ context.Context, _ evidence.Target, _ evidence.TimeWindow) ([]evidence.Signal, error) {
	return m.signals, nil
}

// mockHypothesis returns a predefined result.
type mockHypothesis struct {
	id    string
	score float64
	conf  hypothesis.ConfidenceLevel
}

func (m *mockHypothesis) ID() string                                      { return m.id }
func (m *mockHypothesis) Name() string                                    { return m.id }
func (m *mockHypothesis) Description() string                             { return "mock" }
func (m *mockHypothesis) RequiredSignals() []hypothesis.SignalRequirement { return nil }
func (m *mockHypothesis) Evaluate(_ context.Context, _ *evidence.EvidenceBag) (*hypothesis.EvaluationResult, error) {
	return &hypothesis.EvaluationResult{
		HypothesisID: m.id,
		Score:        m.score,
		Confidence:   m.conf,
		Explanation:  "mock explanation",
	}, nil
}

func TestEngine_Diagnose(t *testing.T) {
	now := time.Now()

	mc := &mockCollector{
		signals: []evidence.Signal{
			{Name: "cpu_usage", Type: evidence.SignalTypeMetric, Value: 0.8},
			{Name: "pod_status", Type: evidence.SignalTypeStatus},
		},
	}

	reg := hypothesis.NewRegistry()
	reg.Register(&mockHypothesis{id: "h1", score: 0.85, conf: hypothesis.ConfidenceHigh})
	reg.Register(&mockHypothesis{id: "h2", score: 0.4, conf: hypothesis.ConfidenceMedium})
	reg.Register(&mockHypothesis{id: "h3", score: 0.1, conf: hypothesis.ConfidenceLow})

	agg := collector.NewAggregator(mc)
	engine := NewEngine(agg, reg, scoring.NewScorer())

	req := DiagnosisRequest{
		Target: evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"},
		Window: evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now},
	}

	result, err := engine.Diagnose(context.Background(), req)
	if err != nil {
		t.Fatalf("Diagnose() error: %v", err)
	}

	if result.SignalCount != 2 {
		t.Errorf("expected 2 signals; got %d", result.SignalCount)
	}
	if len(result.Hypotheses) != 3 {
		t.Fatalf("expected 3 hypotheses; got %d", len(result.Hypotheses))
	}

	// Check ranking order
	if result.Hypotheses[0].HypothesisID != "h1" {
		t.Errorf("rank 1: expected h1; got %s", result.Hypotheses[0].HypothesisID)
	}
	if result.Hypotheses[0].Classification != scoring.ClassificationPrimary {
		t.Errorf("h1: expected primary; got %s", result.Hypotheses[0].Classification)
	}
	if result.Hypotheses[1].Classification != scoring.ClassificationContributing {
		t.Errorf("h2: expected contributing; got %s", result.Hypotheses[1].Classification)
	}
	if result.Hypotheses[2].Classification != scoring.ClassificationUnlikely {
		t.Errorf("h3: expected unlikely; got %s", result.Hypotheses[2].Classification)
	}

	primaries := result.PrimaryHypotheses()
	if len(primaries) != 1 || primaries[0].HypothesisID != "h1" {
		t.Errorf("expected 1 primary hypothesis")
	}

	contributing := result.ContributingHypotheses()
	if len(contributing) != 1 || contributing[0].HypothesisID != "h2" {
		t.Errorf("expected 1 contributing hypothesis")
	}

	if result.Duration <= 0 {
		t.Error("expected positive duration")
	}
}

func TestEngine_DiagnoseWithBag(t *testing.T) {
	now := time.Now()
	bag := evidence.NewEvidenceBag(
		evidence.Target{Kind: "pod", Name: "test", Namespace: "default"},
		evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now},
	)
	bag.Add(evidence.Signal{Name: "test", Type: evidence.SignalTypeMetric, Value: 1.0})

	reg := hypothesis.NewRegistry()
	reg.Register(&mockHypothesis{id: "h1", score: 0.9, conf: hypothesis.ConfidenceHigh})

	engine := NewEngine(nil, reg, scoring.NewScorer())

	result, err := engine.DiagnoseWithBag(context.Background(), bag)
	if err != nil {
		t.Fatalf("DiagnoseWithBag() error: %v", err)
	}

	if result.SignalCount != 1 {
		t.Errorf("expected 1 signal; got %d", result.SignalCount)
	}
	if len(result.Hypotheses) != 1 {
		t.Errorf("expected 1 hypothesis; got %d", len(result.Hypotheses))
	}
}
