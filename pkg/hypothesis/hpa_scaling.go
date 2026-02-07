package hypothesis

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// HPAScaling detects HPA scaling delays as a contributing factor.
type HPAScaling struct {
	ScalingDelayThreshold time.Duration
}

func NewHPAScaling(threshold time.Duration) *HPAScaling {
	return &HPAScaling{ScalingDelayThreshold: threshold}
}

func (h *HPAScaling) ID() string   { return "hpa-scaling" }
func (h *HPAScaling) Name() string { return "HPA Scaling Delay" }
func (h *HPAScaling) Description() string {
	return "Detects HPA scaling delays impacting performance"
}

func (h *HPAScaling) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "hpa_status", Type: evidence.SignalTypeStatus, Required: false},
		{Name: "hpa_current_replicas", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "hpa_desired_replicas", Type: evidence.SignalTypeMetric, Required: false},
	}
}

func (h *HPAScaling) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	var score float64

	// Check HPA status from K8s API
	for _, s := range bag.All() {
		if s.Name != "hpa_status" {
			continue
		}

		current, _ := strconv.Atoi(s.Labels["current_replicas"])
		desired, _ := strconv.Atoi(s.Labels["desired_replicas"])

		if desired > current {
			gap := desired - current
			score = clampScore(float64(gap) * 0.2)
			result.Confidence = ConfidenceMedium
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("HPA %s: %d current vs %d desired replicas (gap: %d)",
					s.Labels["hpa_name"], current, desired, gap),
				Severity: "warning",
				Signal:   "hpa_status",
				Value:    fmt.Sprintf("%d", gap),
			})
		}
	}

	// Check Prometheus metrics for replica count changes
	currentMetric := findSignal(bag, "hpa_current_replicas")
	desiredMetric := findSignal(bag, "hpa_desired_replicas")
	if currentMetric != nil && desiredMetric != nil {
		if desiredMetric.Value > currentMetric.Value {
			score = clampScore(score + 0.2)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Metric: current %.0f vs desired %.0f replicas",
					currentMetric.Value, desiredMetric.Value),
				Severity: "info",
				Signal:   "hpa_current_replicas",
			})
		}

		// Check time series for scaling events
		if len(desiredMetric.DataPoints) > 1 {
			for i := 1; i < len(desiredMetric.DataPoints); i++ {
				if desiredMetric.DataPoints[i].Value > desiredMetric.DataPoints[i-1].Value {
					score = clampScore(score + 0.1)
					result.Findings = append(result.Findings, Finding{
						Description: fmt.Sprintf("Scale-up event detected at %s",
							desiredMetric.DataPoints[i].Timestamp.Format(time.RFC3339)),
						Severity: "info",
						Signal:   "hpa_desired_replicas",
					})
					break
				}
			}
		}
	}

	result.Score = clampScore(score)

	if result.Score > 0 {
		result.Explanation = buildHPAExplanation(result.Findings)
		result.Remediations = []Remediation{
			{Description: "Consider reducing HPA scale-up stabilization window"},
			{Description: "Pre-scale before expected traffic peaks"},
		}
	} else {
		result.Explanation = "No HPA scaling issues detected"
	}

	return result, nil
}

func buildHPAExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description)
	}
	return strings.Join(parts, ". ") + "."
}
