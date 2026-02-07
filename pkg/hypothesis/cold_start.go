package hypothesis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// ColdStart detects cold start and rollout impact.
type ColdStart struct {
	Threshold time.Duration
}

func NewColdStart(threshold time.Duration) *ColdStart {
	return &ColdStart{Threshold: threshold}
}

func (h *ColdStart) ID() string   { return "cold-start" }
func (h *ColdStart) Name() string { return "Cold Start / Rollout Impact" }
func (h *ColdStart) Description() string {
	return "Detects cold start latency and rollout-related performance impact"
}

func (h *ColdStart) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: false},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

func (h *ColdStart) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	var score float64

	// Check container start times
	for _, s := range bag.All() {
		if s.Name != "container_status" || s.Labels["state"] != "running" {
			continue
		}

		startedAt := s.Labels["started_at"]
		if startedAt == "" {
			continue
		}

		started, err := time.Parse(time.RFC3339, startedAt)
		if err != nil {
			continue
		}

		// Check if the container started recently (within the analysis window)
		timeSinceStart := bag.Window().End.Sub(started)
		if timeSinceStart < bag.Window().Duration() {
			score = clampScore(score + 0.3)
			result.Confidence = ConfidenceMedium
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %s started %s ago (recently restarted)",
					s.Labels["container"], timeSinceStart.Round(time.Second)),
				Severity: "info",
				Signal:   "container_status",
				Value:    timeSinceStart.String(),
			})
		}

		// High restart count indicates recurring cold starts
		if s.Value > 2 { // restart count
			score = clampScore(score + 0.2)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %s has %d restarts", s.Labels["container"], int(s.Value)),
				Severity:    "warning",
				Signal:      "container_status",
				Value:       fmt.Sprintf("%d restarts", int(s.Value)),
			})
		}
	}

	// Check for scheduling/pulling events (indicators of cold start)
	for _, s := range bag.All() {
		if s.Name != "k8s_event" {
			continue
		}

		reason := s.Labels["reason"]
		switch reason {
		case "Scheduled", "Pulling", "Pulled":
			score = clampScore(score + 0.1)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Event: %s - %s", reason, s.Labels["message"]),
				Severity:    "info",
				Signal:      "k8s_event",
			})
		case "Started":
			score = clampScore(score + 0.05)
		}
	}

	result.Score = clampScore(score)

	if result.Score > 0 {
		result.Explanation = buildColdStartExplanation(result.Findings)
		result.Remediations = []Remediation{
			{Description: "Ensure readiness probes have appropriate initial delay"},
			{Description: "Consider using preStop hooks for graceful shutdown"},
			{Description: "Use image pre-pulling or ephemeral containers for faster starts"},
		}
	} else {
		result.Explanation = "No cold start issues detected"
	}

	return result, nil
}

func buildColdStartExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description)
	}
	return strings.Join(parts, ". ") + "."
}
