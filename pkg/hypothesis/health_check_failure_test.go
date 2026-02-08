package hypothesis

import (
	"context"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestHealthCheckFailure_HighDetection(t *testing.T) {
	h := NewHealthCheckFailure(3)

	bag := newTestBag(
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason": "Unhealthy", "message": "Liveness probe failed: HTTP probe failed with statuscode: 503",
				"count": "5",
			},
			Value: 5,
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason": "Killing", "message": "Container app failed liveness probe, will be restarted",
			},
		},
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "running",
				"restarts": "4", "ready": "false",
			},
			Value: 4,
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

func TestHealthCheckFailure_ModerateDetection(t *testing.T) {
	h := NewHealthCheckFailure(3)

	bag := newTestBag(
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason": "Unhealthy", "message": "Readiness probe failed",
				"count": "2",
			},
			Value: 2,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.2 || result.Score >= 0.7 {
		t.Errorf("expected moderate score; got %f", result.Score)
	}
}

func TestHealthCheckFailure_NoDetection(t *testing.T) {
	h := NewHealthCheckFailure(3)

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

func TestHealthCheckFailure_EmptyBag(t *testing.T) {
	h := NewHealthCheckFailure(3)

	bag := newTestBag()

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestHealthCheckFailure_Remediations(t *testing.T) {
	h := NewHealthCheckFailure(3)

	bag := newTestBag(
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason": "Unhealthy", "message": "Liveness probe failed",
				"count": "5",
			},
			Value: 5,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for health check failure")
	}
}
