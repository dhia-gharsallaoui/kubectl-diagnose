package hypothesis

import (
	"context"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestMemoryPressure_HighUsage(t *testing.T) {
	h := NewMemoryPressure(0.90)

	// working_set / limits = 900MB / 1000MB = 0.90 => meets threshold
	bag := newTestBag(
		evidence.Signal{Name: "memory_working_set", Type: evidence.SignalTypeMetric, Value: 900e6},
		evidence.Signal{Name: "memory_limits", Type: evidence.SignalTypeMetric, Value: 1000e6},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.7 {
		t.Errorf("expected score >= 0.7 for high memory usage; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings for high memory usage")
	}
}

func TestMemoryPressure_ModerateUsage(t *testing.T) {
	h := NewMemoryPressure(0.90)

	// working_set / limits = 750MB / 1000MB = 0.75
	// threshold*0.8 = 0.72, so 0.75 >= 0.72 => moderate
	bag := newTestBag(
		evidence.Signal{Name: "memory_working_set", Type: evidence.SignalTypeMetric, Value: 750e6},
		evidence.Signal{Name: "memory_limits", Type: evidence.SignalTypeMetric, Value: 1000e6},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.3 || result.Score > 0.6 {
		t.Errorf("expected moderate score between 0.3 and 0.6; got %f", result.Score)
	}
	if result.Confidence != ConfidenceMedium {
		t.Errorf("expected medium confidence; got %s", result.Confidence)
	}
}

func TestMemoryPressure_LowUsage(t *testing.T) {
	h := NewMemoryPressure(0.90)

	// working_set / limits = 400MB / 1000MB = 0.40 => well below threshold*0.8 = 0.72
	bag := newTestBag(
		evidence.Signal{Name: "memory_working_set", Type: evidence.SignalTypeMetric, Value: 400e6},
		evidence.Signal{Name: "memory_limits", Type: evidence.SignalTypeMetric, Value: 1000e6},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score > 0.3 {
		t.Errorf("expected low score for low memory usage; got %f", result.Score)
	}
}

func TestMemoryPressure_OOMKilled(t *testing.T) {
	h := NewMemoryPressure(0.90)

	bag := newTestBag(
		evidence.Signal{
			Name:   "container_status",
			Type:   evidence.SignalTypeStatus,
			Labels: map[string]string{"last_termination_reason": "OOMKilled", "container": "app", "restarts": "3"},
		},
		evidence.Signal{
			Name:   "k8s_event",
			Type:   evidence.SignalTypeEvent,
			Labels: map[string]string{"reason": "OOMKilling", "message": "Memory cgroup out of memory"},
		},
		evidence.Signal{
			Name:  "node_memory_pressure",
			Type:  evidence.SignalTypeStatus,
			Value: 1.0,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// OOMKilled (+0.3) + OOM event (+0.1) + node memory pressure (+0.1) = 0.5
	if result.Score < 0.4 {
		t.Errorf("expected boosted score >= 0.4 with OOMKilled + OOM events + node pressure; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence with OOMKilled; got %s", result.Confidence)
	}
}

func TestMemoryPressure_Remediations(t *testing.T) {
	h := NewMemoryPressure(0.90)

	bag := newTestBag(
		evidence.Signal{Name: "memory_working_set", Type: evidence.SignalTypeMetric, Value: 950e6},
		evidence.Signal{Name: "memory_limits", Type: evidence.SignalTypeMetric, Value: 1000e6},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for high memory pressure")
	}

	foundMemoryRemediation := false
	for _, r := range result.Remediations {
		if r.Command != "" {
			foundMemoryRemediation = true
		}
	}
	if !foundMemoryRemediation {
		t.Error("expected at least one remediation with a kubectl command")
	}
}

func TestMemoryPressure_MissingSignals(t *testing.T) {
	h := NewMemoryPressure(0.90)

	bag := newTestBag() // empty

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}
