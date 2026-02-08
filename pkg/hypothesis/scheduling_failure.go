package hypothesis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// SchedulingFailure detects pod scheduling failures as a root cause for pod failure.
type SchedulingFailure struct {
	PendingThreshold time.Duration
}

// NewSchedulingFailure creates a SchedulingFailure hypothesis with the given pending threshold.
func NewSchedulingFailure(pendingThreshold time.Duration) *SchedulingFailure {
	return &SchedulingFailure{PendingThreshold: pendingThreshold}
}

func (h *SchedulingFailure) ID() string   { return "scheduling-failure" }
func (h *SchedulingFailure) Name() string { return "Scheduling Failure" }
func (h *SchedulingFailure) Description() string {
	return "Detects pod scheduling failures preventing pod from running"
}

func (h *SchedulingFailure) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "pod_phase", Type: evidence.SignalTypeStatus, Required: true},
		{Name: "pod_condition", Type: evidence.SignalTypeStatus, Required: false},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

func (h *SchedulingFailure) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	phase := findSignal(bag, "pod_phase")
	if phase == nil {
		result.Explanation = "Insufficient data: no pod phase signal available"
		return result, nil
	}

	// Pending phase
	if phase.Labels["phase"] == "Pending" {
		result.Score = clampScore(result.Score + 0.4)
		result.Confidence = ConfidenceMedium
		result.Findings = append(result.Findings, Finding{
			Description: "Pod is in Pending phase",
			Severity:    "warning",
			Signal:      "pod_phase",
			Value:       "Pending",
		})
	}

	// PodScheduled=False condition
	for _, cond := range findAllSignals(bag, "pod_condition") {
		if cond.Labels["condition"] == "PodScheduled" && cond.Labels["status"] == "False" {
			result.Score = clampScore(result.Score + 0.3)
			result.Confidence = ConfidenceHigh
			msg := cond.Labels["message"]
			if msg == "" {
				msg = cond.Labels["reason"]
			}
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("PodScheduled condition is False: %s", msg),
				Severity:    "critical",
				Signal:      "pod_condition",
				Value:       cond.Labels["reason"],
			})
		}
	}

	// FailedScheduling events
	for _, ev := range findAllSignals(bag, "k8s_event") {
		if ev.Labels["reason"] == "FailedScheduling" {
			result.Score = clampScore(result.Score + 0.2)
			if result.Confidence == ConfidenceLow {
				result.Confidence = ConfidenceMedium
			}

			msg := ev.Labels["message"]
			finding := Finding{
				Description: fmt.Sprintf("FailedScheduling event: %s", msg),
				Severity:    "warning",
				Signal:      "k8s_event",
			}

			// Parse specifics from the event message
			msgLower := strings.ToLower(msg)
			if strings.Contains(msgLower, "insufficient cpu") || strings.Contains(msgLower, "insufficient memory") {
				finding.Severity = "critical"
			} else if strings.Contains(msgLower, "affinity") || strings.Contains(msgLower, "taint") {
				finding.Severity = "warning"
			} else if strings.Contains(msgLower, "persistentvolumeclaim") || strings.Contains(msgLower, "pvc") {
				finding.Severity = "warning"
			}

			result.Findings = append(result.Findings, finding)
		}
	}

	if len(result.Findings) > 0 {
		result.Explanation = buildSchedulingExplanation(result.Findings)
		result.Remediations = buildSchedulingRemediations(bag)
	} else {
		result.Explanation = "No scheduling failure indicators detected"
	}

	return result, nil
}

func buildSchedulingExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildSchedulingRemediations(bag *evidence.EvidenceBag) []Remediation {
	return []Remediation{
		{
			Description: "Check node resource availability",
			Command:     "kubectl describe nodes | grep -A5 'Allocated resources'",
		},
		{
			Description: "Reduce resource requests if they exceed available capacity",
		},
		{
			Description: "Review node affinity rules and taints/tolerations",
			Command:     fmt.Sprintf("kubectl get pod %s -n %s -o jsonpath='{.spec.affinity}'", bag.Target().Name, bag.Target().Namespace),
		},
		{
			Description: "Check resource quotas in the namespace",
			Command:     fmt.Sprintf("kubectl get resourcequotas -n %s", bag.Target().Namespace),
		},
	}
}
