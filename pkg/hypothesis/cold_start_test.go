package hypothesis

import (
	"context"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestColdStart_RecentStart(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	// Container started 5 minutes ago, within the 15-minute analysis window
	startedAt := time.Now().Add(-5 * time.Minute).Format(time.RFC3339)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container":  "app",
				"state":      "running",
				"started_at": startedAt,
			},
			Value: 0, // zero restarts
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score == 0 {
		t.Error("expected non-zero score for recently started container")
	}
	if result.Confidence != ConfidenceMedium {
		t.Errorf("expected medium confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings for recent container start")
	}
}

func TestColdStart_HighRestartCount(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	startedAt := time.Now().Add(-3 * time.Minute).Format(time.RFC3339)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container":  "app",
				"state":      "running",
				"started_at": startedAt,
			},
			Value: 5, // high restart count (> 2 triggers boost)
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// Recent start (+0.3) + high restarts (+0.2) = 0.5
	if result.Score < 0.4 {
		t.Errorf("expected boosted score >= 0.4 with high restarts; got %f", result.Score)
	}
	if len(result.Findings) < 2 {
		t.Errorf("expected at least 2 findings (recent start + restarts); got %d", len(result.Findings))
	}
}

func TestColdStart_SchedulingEvents(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	startedAt := time.Now().Add(-2 * time.Minute).Format(time.RFC3339)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container":  "app",
				"state":      "running",
				"started_at": startedAt,
			},
			Value: 1,
		},
		evidence.Signal{
			Name: "k8s_event",
			Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "Scheduled",
				"message": "Successfully assigned default/test-pod to node-1",
			},
		},
		evidence.Signal{
			Name: "k8s_event",
			Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "Pulling",
				"message": "Pulling image nginx:latest",
			},
		},
		evidence.Signal{
			Name: "k8s_event",
			Type: evidence.SignalTypeEvent,
			Labels: map[string]string{
				"reason":  "Pulled",
				"message": "Successfully pulled image nginx:latest",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// Recent start (+0.3) + Scheduled (+0.1) + Pulling (+0.1) + Pulled (+0.1) = 0.6
	if result.Score < 0.5 {
		t.Errorf("expected score >= 0.5 with scheduling events; got %f", result.Score)
	}
	if len(result.Findings) < 3 {
		t.Errorf("expected at least 3 findings; got %d", len(result.Findings))
	}
}

func TestColdStart_NoColdStartIndicators(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	// Container started long before the analysis window
	startedAt := time.Now().Add(-1 * time.Hour).Format(time.RFC3339)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container":  "app",
				"state":      "running",
				"started_at": startedAt,
			},
			Value: 0,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 for container started well before window; got %f", result.Score)
	}
}

func TestColdStart_EmptyBag(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	bag := newTestBag() // empty

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no data; got %f", result.Score)
	}
}

func TestColdStart_Remediations(t *testing.T) {
	h := NewColdStart(5 * time.Minute)

	startedAt := time.Now().Add(-2 * time.Minute).Format(time.RFC3339)

	bag := newTestBag(
		evidence.Signal{
			Name: "container_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"container":  "app",
				"state":      "running",
				"started_at": startedAt,
			},
			Value: 3,
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations for cold start detection")
	}
}
