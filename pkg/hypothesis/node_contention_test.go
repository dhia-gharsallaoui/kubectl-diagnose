package hypothesis

import (
	"context"
	"strings"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestNodeContention_HighCPU(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag(
		evidence.Signal{Name: "node_cpu_seconds", Type: evidence.SignalTypeMetric, Value: 0.95},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.6 {
		t.Errorf("expected score >= 0.6 for high node CPU; got %f", result.Score)
	}
	if result.Confidence != ConfidenceMedium {
		t.Errorf("expected medium confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings for high CPU utilization")
	}
}

func TestNodeContention_ThrottledPods(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag(
		evidence.Signal{Name: "node_cpu_seconds", Type: evidence.SignalTypeMetric, Value: 0.92},
		evidence.Signal{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Value: 1, Labels: map[string]string{"pod": "app-1"}},
		evidence.Signal{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Value: 1, Labels: map[string]string{"pod": "app-2"}},
		evidence.Signal{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Value: 1, Labels: map[string]string{"pod": "app-3"}},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// High CPU (0.6) + multiple throttled pods (0.2) = 0.8
	if result.Score < 0.7 {
		t.Errorf("expected boosted score >= 0.7 with throttled pods; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence with multiple throttled pods; got %s", result.Confidence)
	}
}

func TestNodeContention_NodeConditions(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag(
		evidence.Signal{
			Name: "node_condition",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"condition": "MemoryPressure",
				"status":    "True",
				"message":   "Node has insufficient memory",
			},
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

	// MemoryPressure condition (+0.15) + node_memory_pressure (+0.1) = 0.25
	if result.Score < 0.2 {
		t.Errorf("expected score >= 0.2 with node conditions; got %f", result.Score)
	}
	if len(result.Findings) < 2 {
		t.Errorf("expected at least 2 findings; got %d", len(result.Findings))
	}
}

func TestNodeContention_NoNodeData(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag() // empty

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no node data; got %f", result.Score)
	}
}

func TestNodeContention_RemediationsIncludeCordon(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag(
		evidence.Signal{Name: "node_cpu_seconds", Type: evidence.SignalTypeMetric, Value: 0.95},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Fatal("expected remediations for node contention")
	}

	foundCordon := false
	for _, r := range result.Remediations {
		if strings.Contains(r.Command, "cordon") {
			foundCordon = true
			break
		}
	}
	if !foundCordon {
		t.Error("expected at least one remediation with cordon command")
	}
}

func TestNodeContention_CombinedFactors(t *testing.T) {
	h := NewNodeContention(0.90)

	bag := newTestBag(
		evidence.Signal{Name: "node_cpu_seconds", Type: evidence.SignalTypeMetric, Value: 0.93},
		evidence.Signal{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Value: 1, Labels: map[string]string{"pod": "a"}},
		evidence.Signal{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Value: 1, Labels: map[string]string{"pod": "b"}},
		evidence.Signal{
			Name:   "node_condition",
			Type:   evidence.SignalTypeStatus,
			Labels: map[string]string{"condition": "DiskPressure", "status": "True", "message": "Disk running low"},
		},
		evidence.Signal{Name: "node_memory_pressure", Type: evidence.SignalTypeStatus, Value: 1.0},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// High CPU (0.6) + throttled pods (0.2) + DiskPressure (0.15) + memory pressure (0.1) = 1.0 (clamped)
	if result.Score < 0.9 {
		t.Errorf("expected score >= 0.9 with combined factors; got %f", result.Score)
	}
}
