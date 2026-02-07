package hypothesis

import (
	"context"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestHPAScaling_DesiredExceedsCurrent(t *testing.T) {
	h := NewHPAScaling(5 * time.Minute)

	bag := newTestBag(
		evidence.Signal{
			Name: "hpa_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"hpa_name":         "web-hpa",
				"current_replicas": "2",
				"desired_replicas": "5",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// gap = 3, score = clampScore(3 * 0.2) = 0.6
	if result.Score == 0 {
		t.Error("expected non-zero score when desired > current replicas")
	}
	if result.Confidence != ConfidenceMedium {
		t.Errorf("expected medium confidence; got %s", result.Confidence)
	}
	if len(result.Findings) == 0 {
		t.Error("expected findings for HPA scaling gap")
	}
}

func TestHPAScaling_LargeReplicaGap(t *testing.T) {
	h := NewHPAScaling(5 * time.Minute)

	bag := newTestBag(
		evidence.Signal{
			Name: "hpa_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"hpa_name":         "web-hpa",
				"current_replicas": "1",
				"desired_replicas": "10",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// gap = 9, score = clampScore(9 * 0.2) = 1.0
	if result.Score < 0.8 {
		t.Errorf("expected high score for large replica gap; got %f", result.Score)
	}
}

func TestHPAScaling_PrometheusMetricsBoost(t *testing.T) {
	h := NewHPAScaling(5 * time.Minute)

	now := time.Now()
	bag := newTestBag(
		evidence.Signal{
			Name: "hpa_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"hpa_name":         "web-hpa",
				"current_replicas": "2",
				"desired_replicas": "4",
			},
		},
		evidence.Signal{
			Name:  "hpa_current_replicas",
			Type:  evidence.SignalTypeMetric,
			Value: 2,
		},
		evidence.Signal{
			Name:  "hpa_desired_replicas",
			Type:  evidence.SignalTypeMetric,
			Value: 4,
			DataPoints: []evidence.DataPoint{
				{Timestamp: now.Add(-10 * time.Minute), Value: 2},
				{Timestamp: now.Add(-5 * time.Minute), Value: 4},
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	// hpa_status gap=2 => 0.4, plus Prometheus desired > current => +0.2, plus scale-up event => +0.1 = 0.7
	if result.Score < 0.5 {
		t.Errorf("expected boosted score >= 0.5 with Prometheus metrics; got %f", result.Score)
	}
}

func TestHPAScaling_NoHPAData(t *testing.T) {
	h := NewHPAScaling(5 * time.Minute)

	bag := newTestBag() // empty

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if result.Score != 0 {
		t.Errorf("expected score 0 with no HPA data; got %f", result.Score)
	}
}

func TestHPAScaling_Remediations(t *testing.T) {
	h := NewHPAScaling(5 * time.Minute)

	bag := newTestBag(
		evidence.Signal{
			Name: "hpa_status",
			Type: evidence.SignalTypeStatus,
			Labels: map[string]string{
				"hpa_name":         "web-hpa",
				"current_replicas": "2",
				"desired_replicas": "5",
			},
		},
	)

	result, err := h.Evaluate(context.Background(), bag)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}

	if len(result.Remediations) == 0 {
		t.Error("expected remediations when HPA scaling gap exists")
	}
}
