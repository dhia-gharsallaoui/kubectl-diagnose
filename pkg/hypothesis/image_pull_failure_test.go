package hypothesis

import (
	"context"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestImagePullFailure_HighDetection(t *testing.T) {
	h := NewImagePullFailure()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason": "ImagePullBackOff", "message": "Back-off pulling image \"nginx:nonexistent\"",
				"restarts": "0", "ready": "false",
			},
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "Failed",
				"message": "Failed to pull image \"nginx:nonexistent\": rpc error",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.8 {
		t.Errorf("expected score >= 0.8; got %f", result.Score)
	}
	if result.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings")
	}
}

func TestImagePullFailure_ErrImagePull(t *testing.T) {
	h := NewImagePullFailure()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason": "ErrImagePull", "message": "rpc error: image not found",
				"restarts": "0", "ready": "false",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.7 {
		t.Errorf("expected score >= 0.7 for ErrImagePull; got %f", result.Score)
	}
}

func TestImagePullFailure_NoDetection(t *testing.T) {
	h := NewImagePullFailure()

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

func TestImagePullFailure_EmptyBag(t *testing.T) {
	h := NewImagePullFailure()

	bag := newTestBag()

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestImagePullFailure_Remediations(t *testing.T) {
	h := NewImagePullFailure()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason": "ImagePullBackOff", "message": "Back-off pulling image",
				"restarts": "0", "ready": "false",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for image pull failure")
	}
}
