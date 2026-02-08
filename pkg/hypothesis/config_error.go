package hypothesis

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// ConfigError detects container configuration errors as a root cause for pod failure.
type ConfigError struct{}

// NewConfigError creates a ConfigError hypothesis.
func NewConfigError() *ConfigError {
	return &ConfigError{}
}

func (h *ConfigError) ID() string   { return "config-error" }
func (h *ConfigError) Name() string { return "Config Error" }
func (h *ConfigError) Description() string {
	return "Detects container configuration errors preventing startup"
}

func (h *ConfigError) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: true},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

var configErrorReasons = map[string]bool{
	"CreateContainerConfigError": true,
	"CreateContainerError":       true,
}

func (h *ConfigError) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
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
		reason := cs.Labels["reason"]

		if cs.Labels["state"] == "waiting" && configErrorReasons[reason] {
			result.Score = clampScore(result.Score + 0.8)
			result.Confidence = ConfidenceHigh
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %q has config error: %s — %s", container, reason, cs.Labels["message"]),
				Severity:    "critical",
				Signal:      "container_status",
				Value:       reason,
			})
		}
	}

	// Failed and FailedMount events referencing config resources
	for _, ev := range findAllSignals(bag, "k8s_event") {
		reason := ev.Labels["reason"]
		msg := strings.ToLower(ev.Labels["message"])

		if reason == "FailedMount" {
			result.Score = clampScore(result.Score + 0.15)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("FailedMount event: %s", ev.Labels["message"]),
				Severity:    "warning",
				Signal:      "k8s_event",
			})
		} else if reason == "Failed" {
			if strings.Contains(msg, "configmap") || strings.Contains(msg, "secret") || strings.Contains(msg, "volume") {
				result.Score = clampScore(result.Score + 0.1)
				result.Findings = append(result.Findings, Finding{
					Description: fmt.Sprintf("Failed event referencing config resource: %s", ev.Labels["message"]),
					Severity:    "warning",
					Signal:      "k8s_event",
				})
			}
		}
	}

	if result.Confidence == ConfidenceLow && result.Score > 0 {
		result.Confidence = ConfidenceMedium
	}

	if len(result.Findings) > 0 {
		result.Explanation = buildConfigErrorExplanation(result.Findings)
		result.Remediations = buildConfigErrorRemediations(bag)
	} else {
		result.Explanation = "No container configuration errors detected"
	}

	return result, nil
}

func buildConfigErrorExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildConfigErrorRemediations(bag *evidence.EvidenceBag) []Remediation {
	t := bag.Target()
	return []Remediation{
		{
			Description: "Describe pod for detailed error messages",
			Command:     fmt.Sprintf("kubectl describe pod %s -n %s", t.Name, t.Namespace),
		},
		{
			Description: "Verify referenced ConfigMaps exist",
			Command:     fmt.Sprintf("kubectl get configmaps -n %s", t.Namespace),
		},
		{
			Description: "Verify referenced Secrets exist",
			Command:     fmt.Sprintf("kubectl get secrets -n %s", t.Namespace),
		},
		{
			Description: "Check volume mounts and projected volumes for typos or missing resources",
		},
	}
}
