package hypothesis

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// MemoryPressure detects memory pressure and OOMKill as root causes.
type MemoryPressure struct {
	UsageRatioThreshold float64
}

func NewMemoryPressure(threshold float64) *MemoryPressure {
	return &MemoryPressure{UsageRatioThreshold: threshold}
}

func (h *MemoryPressure) ID() string   { return "memory-pressure" }
func (h *MemoryPressure) Name() string { return "Memory Pressure" }
func (h *MemoryPressure) Description() string {
	return "Detects memory pressure and OOMKill conditions"
}

func (h *MemoryPressure) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "memory_working_set", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "memory_limits", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: false},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

func (h *MemoryPressure) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	var score float64

	// Check memory usage ratio
	workingSet := findSignal(bag, "memory_working_set")
	limits := findSignal(bag, "memory_limits")
	if workingSet != nil && limits != nil && limits.Value > 0 {
		ratio := workingSet.Value / limits.Value
		if ratio >= h.UsageRatioThreshold {
			score = 0.7
			result.Confidence = ConfidenceHigh
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Memory usage at %.1f%% of limit (%.0f MB / %.0f MB)",
					ratio*100, workingSet.Value/1e6, limits.Value/1e6),
				Severity: "critical",
				Signal:   "memory_working_set",
				Value:    fmt.Sprintf("%.2f", ratio),
			})
		} else if ratio >= h.UsageRatioThreshold*0.8 {
			score = 0.4
			result.Confidence = ConfidenceMedium
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Memory usage at %.1f%% of limit", ratio*100),
				Severity:    "warning",
				Signal:      "memory_working_set",
				Value:       fmt.Sprintf("%.2f", ratio),
			})
		}
	}

	// Check for OOMKilled events
	for _, s := range bag.All() {
		if s.Name == "container_status" && s.Labels["last_termination_reason"] == "OOMKilled" {
			score = clampScore(score + 0.3)
			result.Confidence = ConfidenceHigh
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %s was OOMKilled (restarts: %s)",
					s.Labels["container"], s.Labels["restarts"]),
				Severity: "critical",
				Signal:   "container_status",
			})
		}

		if s.Name == "k8s_event" && strings.Contains(s.Labels["reason"], "OOM") {
			score = clampScore(score + 0.1)
			result.Findings = append(result.Findings, Finding{
				Description: s.Labels["message"],
				Severity:    "warning",
				Signal:      "k8s_event",
			})
		}
	}

	// Check node memory pressure
	for _, s := range bag.All() {
		if s.Name == "node_memory_pressure" && s.Value > 0 {
			score = clampScore(score + 0.1)
			result.Findings = append(result.Findings, Finding{
				Description: "Node is under memory pressure",
				Severity:    "warning",
				Signal:      "node_memory_pressure",
			})
		}
	}

	result.Score = clampScore(score)

	if result.Score > 0 {
		result.Explanation = buildMemoryExplanation(result.Findings)
		result.Remediations = []Remediation{
			{
				Description: "Increase memory limits",
				Command:     fmt.Sprintf("kubectl set resources deployment/<name> -n %s --limits=memory=<value>", bag.Target().Namespace),
			},
			{
				Description: "Check for memory leaks in application",
			},
		}
	} else {
		result.Explanation = "No memory pressure indicators found"
	}

	return result, nil
}

func buildMemoryExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description)
	}
	return strings.Join(parts, ". ") + "."
}
