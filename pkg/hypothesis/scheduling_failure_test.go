package hypothesis

import (
	"context"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestSchedulingFailure_HighDetection(t *testing.T) {
	h := NewSchedulingFailure(30 * time.Second)

	bag := newTestBag(
		evidence.Signal{
			Name: "pod_phase", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{"phase": "Pending"},
		},
		evidence.Signal{
			Name: "pod_condition", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"condition": "PodScheduled", "status": "False",
				"reason": "Unschedulable", "message": "0/3 nodes are available: insufficient cpu",
			},
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "FailedScheduling",
				"message": "0/3 nodes are available: Insufficient cpu",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.7 {
		t.Errorf("expected score >= 0.7; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence; got %s", result.Confidence)
	}
}

func TestSchedulingFailure_ModerateDetection(t *testing.T) {
	h := NewSchedulingFailure(30 * time.Second)

	bag := newTestBag(
		evidence.Signal{
			Name: "pod_phase", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{"phase": "Pending"},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.3 || result.Score >= 0.7 {
		t.Errorf("expected moderate score (0.3-0.7); got %f", result.Score)
	}
}

func TestSchedulingFailure_NoDetection(t *testing.T) {
	h := NewSchedulingFailure(30 * time.Second)

	bag := newTestBag(
		evidence.Signal{
			Name: "pod_phase", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{"phase": "Running"},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score > 0 {
		t.Errorf("expected score 0; got %f", result.Score)
	}
}

func TestSchedulingFailure_EmptyBag(t *testing.T) {
	h := NewSchedulingFailure(30 * time.Second)

	bag := newTestBag()

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestSchedulingFailure_Remediations(t *testing.T) {
	h := NewSchedulingFailure(30 * time.Second)

	bag := newTestBag(
		evidence.Signal{
			Name: "pod_phase", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{"phase": "Pending"},
		},
		evidence.Signal{
			Name: "pod_condition", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"condition": "PodScheduled", "status": "False",
				"reason": "Unschedulable",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for scheduling failure")
	}
}
