package hypothesis

import (
	"context"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func newTestBag(signals ...evidence.Signal) *evidence.EvidenceBag {
	now := time.Now()
	bag := evidence.NewEvidenceBag(
		evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"},
		evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now},
	)
	for _, s := range signals {
		bag.Add(s)
	}
	return bag
}

func TestCPUThrottling_HighThrottle(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag(
		evidence.Signal{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Value: 80},
		evidence.Signal{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Value: 100},
		evidence.Signal{Name: "cpu_usage_rate", Type: evidence.SignalTypeMetric, Value: 0.9},
		evidence.Signal{Name: "cpu_requests", Type: evidence.SignalTypeMetric, Value: 0.25},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.8 {
		t.Errorf("expected score >= 0.8 for high throttle ratio; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings")
	}
}

func TestCPUThrottling_ModerateThrottle(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag(
		evidence.Signal{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Value: 50},
		evidence.Signal{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Value: 100},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.3 || result.Score > 0.6 {
		t.Errorf("expected moderate score; got %f", result.Score)
	}
	if result.Confidence != ConfidenceMedium {
		t.Errorf("expected medium confidence; got %s", result.Confidence)
	}
}

func TestCPUThrottling_LowThrottle(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag(
		evidence.Signal{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Value: 10},
		evidence.Signal{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Value: 100},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score > 0.3 {
		t.Errorf("expected low score; got %f", result.Score)
	}
}

func TestCPUThrottling_MissingSignals(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag() // empty

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestCPUThrottling_UsageExceedsRequest(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag(
		evidence.Signal{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Value: 80},
		evidence.Signal{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Value: 100},
		evidence.Signal{Name: "cpu_usage_rate", Type: evidence.SignalTypeMetric, Value: 1.0},
		evidence.Signal{Name: "cpu_requests", Type: evidence.SignalTypeMetric, Value: 0.1}, // 10x over request
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.85 {
		t.Errorf("expected boosted score >= 0.85; got %f", result.Score)
	}
}

func TestCPUThrottling_Remediations(t *testing.T) {
	h := NewCPUThrottling(0.70)

	bag := newTestBag(
		evidence.Signal{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Value: 80},
		evidence.Signal{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Value: 100},
		evidence.Signal{Name: "cpu_requests", Type: evidence.SignalTypeMetric, Value: 0.25},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for high throttle ratio")
	}
}
