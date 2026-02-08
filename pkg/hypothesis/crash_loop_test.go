package hypothesis

import (
	"context"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestCrashLoop_HighDetection(t *testing.T) {
	h := NewCrashLoop(5)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason": "CrashLoopBackOff", "restarts": "8", "ready": "false",
			},
			Value: 8,
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{"reason": "BackOff", "message": "Back-off restarting failed container"},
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
	if len(result.Findings) == 0 {
		t.Error("expected findings")
	}
}

func TestCrashLoop_ModerateDetection(t *testing.T) {
	h := NewCrashLoop(5)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "terminated",
				"reason": "Error", "exit_code": "1", "restarts": "6", "ready": "false",
			},
			Value: 6,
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

func TestCrashLoop_NoDetection(t *testing.T) {
	h := NewCrashLoop(5)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "running",
				"restarts": "0", "ready": "true",
			},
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

func TestCrashLoop_EmptyBag(t *testing.T) {
	h := NewCrashLoop(5)

	bag := newTestBag()

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestCrashLoop_Remediations(t *testing.T) {
	h := NewCrashLoop(5)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason": "CrashLoopBackOff", "restarts": "10", "ready": "false",
			},
			Value: 10,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for crash loop")
	}
}
