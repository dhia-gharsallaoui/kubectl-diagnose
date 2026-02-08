package hypothesis

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// CrashLoop detects CrashLoopBackOff as a root cause for pod failure.
type CrashLoop struct {
	RestartThreshold int
}

// NewCrashLoop creates a CrashLoop hypothesis with the given restart threshold.
func NewCrashLoop(restartThreshold int) *CrashLoop {
	return &CrashLoop{RestartThreshold: restartThreshold}
}

func (h *CrashLoop) ID() string   { return "crash-loop" }
func (h *CrashLoop) Name() string { return "Crash Loop" }
func (h *CrashLoop) Description() string {
	return "Detects CrashLoopBackOff causing pod failure"
}

func (h *CrashLoop) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: true},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

func (h *CrashLoop) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	containers := findAllSignals(bag, "container_status")
	if len(containers) == 0 {
		result.Explanation = "Insufficient data: no container status signals available"
		return result, nil
	}

	for _, cs := range containers {
		container := cs.Labels["container"]

		// CrashLoopBackOff waiting state
		if cs.Labels["state"] == "waiting" && cs.Labels["reason"] == "CrashLoopBackOff" {
			result.Score = clampScore(result.Score + 0.7)
			result.Confidence = ConfidenceHigh
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %q is in CrashLoopBackOff", container),
				Severity:    "critical",
				Signal:      "container_status",
				Value:       "CrashLoopBackOff",
			})
		}

		// Terminated with non-zero exit code
		if cs.Labels["state"] == "terminated" {
			exitCode, _ := strconv.Atoi(cs.Labels["exit_code"])
			if exitCode != 0 {
				result.Score = clampScore(result.Score + 0.3)
				if result.Confidence == ConfidenceLow {
					result.Confidence = ConfidenceMedium
				}
				result.Findings = append(result.Findings, Finding{
					Description: fmt.Sprintf("Container %q terminated with exit code %d", container, exitCode),
					Severity:    "warning",
					Signal:      "container_status",
					Value:       fmt.Sprintf("exit_code=%d", exitCode),
				})
			}
		}

		// High restart count
		restarts, _ := strconv.Atoi(cs.Labels["restarts"])
		if restarts >= h.RestartThreshold {
			result.Score = clampScore(result.Score + 0.15)
			if result.Confidence == ConfidenceLow {
				result.Confidence = ConfidenceMedium
			}
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %q has restarted %d times (threshold: %d)", container, restarts, h.RestartThreshold),
				Severity:    "warning",
				Signal:      "container_status",
				Value:       fmt.Sprintf("%d", restarts),
			})
		}
	}

	// BackOff events
	for _, ev := range findAllSignals(bag, "k8s_event") {
		if ev.Labels["reason"] == "BackOff" {
			result.Score = clampScore(result.Score + 0.1)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("BackOff event: %s", ev.Labels["message"]),
				Severity:    "info",
				Signal:      "k8s_event",
			})
		}
	}

	if len(result.Findings) > 0 {
		result.Explanation = buildCrashLoopExplanation(result.Findings)
		result.Remediations = buildCrashLoopRemediations(bag)
	} else {
		result.Explanation = "No crash loop indicators detected"
	}

	return result, nil
}

func buildCrashLoopExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildCrashLoopRemediations(bag *evidence.EvidenceBag) []Remediation {
	t := bag.Target()
	return []Remediation{
		{
			Description: "Check previous container logs for crash reason",
			Command:     fmt.Sprintf("kubectl logs %s --previous -n %s", t.Name, t.Namespace),
		},
		{
			Description: "Describe pod for detailed status and events",
			Command:     fmt.Sprintf("kubectl describe pod %s -n %s", t.Name, t.Namespace),
		},
		{
			Description: "Review resource limits — OOMKill or CPU starvation can cause crash loops",
		},
	}
}
