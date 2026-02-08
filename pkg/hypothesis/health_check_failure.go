package hypothesis

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// HealthCheckFailure detects probe failures as a root cause for pod issues.
type HealthCheckFailure struct {
	EventThreshold int
}

// NewHealthCheckFailure creates a HealthCheckFailure hypothesis with the given event threshold.
func NewHealthCheckFailure(eventThreshold int) *HealthCheckFailure {
	return &HealthCheckFailure{EventThreshold: eventThreshold}
}

func (h *HealthCheckFailure) ID() string   { return "health-check-failure" }
func (h *HealthCheckFailure) Name() string { return "Health Check Failure" }
func (h *HealthCheckFailure) Description() string {
	return "Detects probe failures causing pod restarts or unreadiness"
}

func (h *HealthCheckFailure) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: false},
	}
}

func (h *HealthCheckFailure) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	// Unhealthy events
	var unhealthyCount int
	for _, ev := range findAllSignals(bag, "k8s_event") {
		if ev.Labels["reason"] == "Unhealthy" {
			count, _ := strconv.Atoi(ev.Labels["count"])
			if count > 0 {
				unhealthyCount += count
			} else {
				unhealthyCount++
			}
		}
	}

	if unhealthyCount >= h.EventThreshold {
		result.Score = clampScore(result.Score + 0.6)
		result.Confidence = ConfidenceHigh
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("Probe failures detected: %d Unhealthy events (threshold: %d)", unhealthyCount, h.EventThreshold),
			Severity:    "critical",
			Signal:      "k8s_event",
			Value:       fmt.Sprintf("%d", unhealthyCount),
		})
	} else if unhealthyCount > 0 {
		result.Score = clampScore(result.Score + 0.3)
		result.Confidence = ConfidenceMedium
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("Some probe failures detected: %d Unhealthy events", unhealthyCount),
			Severity:    "warning",
			Signal:      "k8s_event",
			Value:       fmt.Sprintf("%d", unhealthyCount),
		})
	}

	// Container restarts + not ready (suggests liveness probe killing the container)
	for _, cs := range findAllSignals(bag, "container_status") {
		restarts, _ := strconv.Atoi(cs.Labels["restarts"])
		ready := cs.Labels["ready"]
		if restarts > 0 && ready == "false" {
			result.Score = clampScore(result.Score + 0.2)
			if result.Confidence == ConfidenceLow {
				result.Confidence = ConfidenceMedium
			}
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %q has %d restarts and is not ready", cs.Labels["container"], restarts),
				Severity:    "warning",
				Signal:      "container_status",
				Value:       fmt.Sprintf("restarts=%d,ready=false", restarts),
			})
		}
	}

	// Killing events due to failed liveness probe
	for _, ev := range findAllSignals(bag, "k8s_event") {
		if ev.Labels["reason"] == "Killing" {
			msg := strings.ToLower(ev.Labels["message"])
			if strings.Contains(msg, "liveness probe") {
				result.Score = clampScore(result.Score + 0.15)
				result.Findings = append(result.Findings, Finding{
					Description: fmt.Sprintf("Container killed due to failed liveness probe: %s", ev.Labels["message"]),
					Severity:    "critical",
					Signal:      "k8s_event",
				})
			}
		}
	}

	if len(result.Findings) > 0 {
		result.Explanation = buildHealthCheckExplanation(result.Findings)
		result.Remediations = buildHealthCheckRemediations(bag)
	} else {
		result.Explanation = "No health check failure indicators detected"
	}

	return result, nil
}

func buildHealthCheckExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildHealthCheckRemediations(bag *evidence.EvidenceBag) []Remediation {
	t := bag.Target()
	return []Remediation{
		{
			Description: "Review probe configuration (timeouts, intervals, thresholds)",
			Command:     fmt.Sprintf("kubectl get pod %s -n %s -o jsonpath='{.spec.containers[*].livenessProbe}'", t.Name, t.Namespace),
		},
		{
			Description: "Increase initialDelaySeconds if the application takes time to start",
		},
		{
			Description: "Verify the health endpoint is responding correctly",
		},
		{
			Description: "Check application logs for errors during health checks",
			Command:     fmt.Sprintf("kubectl logs %s -n %s", t.Name, t.Namespace),
		},
	}
}
