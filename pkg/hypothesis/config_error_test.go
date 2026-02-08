package hypothesis

import (
	"context"
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestConfigError_HighDetection(t *testing.T) {
	h := NewConfigError()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason":   "CreateContainerConfigError",
				"message":  "configmap \"app-config\" not found",
				"restarts": "0", "ready": "false",
			},
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "Failed",
				"message": "Error: configmap \"app-config\" not found",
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

func TestConfigError_FailedMount(t *testing.T) {
	h := NewConfigError()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason":   "CreateContainerConfigError",
				"message":  "secret \"db-creds\" not found",
				"restarts": "0", "ready": "false",
			},
		},
		evidence.Signal{
			Name: "k8s_event", Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "FailedMount",
				"message": "MountVolume.SetUp failed for volume \"config-vol\"",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score < 0.8 {
		t.Errorf("expected score >= 0.8 with config error + failed mount; got %f", result.Score)
	}
}

func TestConfigError_NoDetection(t *testing.T) {
	h := NewConfigError()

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

func TestConfigError_EmptyBag(t *testing.T) {
	h := NewConfigError()

	bag := newTestBag()

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestConfigError_Remediations(t *testing.T) {
	h := NewConfigError()

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status", Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container": "app", "state": "waiting",
				"reason":   "CreateContainerConfigError",
				"message":  "secret not found",
				"restarts": "0", "ready": "false",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for config error")
	}
}
