package hypothesis

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// CPUThrottling detects CPU CFS throttling as a root cause for pod performance degradation.
type CPUThrottling struct {
	// ThrottleRatioThreshold is the minimum throttle ratio to flag as high (default 0.70).
	ThrottleRatioThreshold float64
}

// NewCPUThrottling creates a CPUThrottling hypothesis with the given threshold.
func NewCPUThrottling(threshold float64) *CPUThrottling {
	return &CPUThrottling{ThrottleRatioThreshold: threshold}
}

func (h *CPUThrottling) ID() string   { return "cpu-throttling" }
func (h *CPUThrottling) Name() string { return "CPU Throttling" }
func (h *CPUThrottling) Description() string {
	return "Detects CPU CFS throttling causing performance degradation"
}

func (h *CPUThrottling) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "cpu_throttled_periods_rate", Type: evidence.SignalTypeMetric, Required: true},
		{Name: "cpu_cfs_periods_rate", Type: evidence.SignalTypeMetric, Required: true},
		{Name: "cpu_usage_rate", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "cpu_requests", Type: evidence.SignalTypeMetric, Required: false},
	}
}

func (h *CPUThrottling) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	throttled := findSignal(bag, "cpu_throttled_periods_rate")
	total := findSignal(bag, "cpu_cfs_periods_rate")

	if throttled == nil || total == nil {
		result.Explanation = "Insufficient data: CPU throttling metrics not available"
		return result, nil
	}

	// Calculate throttle ratio
	var throttleRatio float64
	if total.Value > 0 {
		throttleRatio = throttled.Value / total.Value
	}

	// Base scoring
	if throttleRatio >= h.ThrottleRatioThreshold {
		result.Score = 0.8
		result.Confidence = ConfidenceHigh
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("CPU throttle ratio is %.1f%% (threshold: %.0f%%)", throttleRatio*100, h.ThrottleRatioThreshold*100),
			Severity:    "critical",
			Signal:      "cpu_throttled_periods_rate",
			Value:       fmt.Sprintf("%.2f", throttleRatio),
		})
	} else if throttleRatio >= h.ThrottleRatioThreshold*0.5 {
		result.Score = 0.4
		result.Confidence = ConfidenceMedium
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("CPU throttle ratio is %.1f%% (moderate)", throttleRatio*100),
			Severity:    "warning",
			Signal:      "cpu_throttled_periods_rate",
			Value:       fmt.Sprintf("%.2f", throttleRatio),
		})
	} else {
		result.Score = 0.1
		result.Explanation = fmt.Sprintf("CPU throttle ratio is low (%.1f%%)", throttleRatio*100)
		return result, nil
	}

	// Boost: CPU usage significantly exceeds request
	usage := findSignal(bag, "cpu_usage_rate")
	request := findSignal(bag, "cpu_requests")
	if usage != nil && request != nil && request.Value > 0 {
		usageToRequest := usage.Value / request.Value
		if usageToRequest > 3.0 {
			result.Score = clampScore(result.Score + 0.05)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("CPU usage is %.1fx the request (%.3f vs %.3f cores)", usageToRequest, usage.Value, request.Value),
				Severity:    "warning",
				Signal:      "cpu_usage_rate",
				Value:       fmt.Sprintf("%.2f", usageToRequest),
			})
		}
	}

	// Temporal correlation: check if throttling data points correlate with high usage
	if throttled != nil && len(throttled.DataPoints) > 0 && usage != nil && len(usage.DataPoints) > 0 {
		correlated := evidence.CorrelateTimeSeries(
			throttled.DataPoints, usage.DataPoints,
			h.ThrottleRatioThreshold, 0, // any usage level during throttle
			2*60*1e9, // 2 minute gap (as Duration)
		)
		if len(correlated) > 0 {
			result.Score = clampScore(result.Score + 0.1)
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Throttling temporally correlates with high CPU usage in %d windows", len(correlated)),
				Severity:    "info",
				Signal:      "temporal_correlation",
			})
		}
	}

	result.Explanation = buildThrottlingExplanation(throttleRatio, result.Findings)
	result.Remediations = buildThrottlingRemediations(bag, throttleRatio, request)

	return result, nil
}

func buildThrottlingExplanation(ratio float64, findings []Finding) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("CPU throttle ratio: %.1f%%.", ratio*100))
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildThrottlingRemediations(bag *evidence.EvidenceBag, ratio float64, request *evidence.Signal) []Remediation {
	var remediations []Remediation
	if ratio >= 0.5 {
		remediations = append(remediations, Remediation{
			Description: "Increase CPU limits to reduce throttling",
			Command:     fmt.Sprintf("kubectl set resources deployment/<name> -n %s --limits=cpu=<value>", bag.Target().Namespace),
		})
	}
	if request != nil && request.Value > 0 {
		newRequest := request.Value * 1.5
		remediations = append(remediations, Remediation{
			Description: fmt.Sprintf("Consider increasing CPU request from %.3f to %.3f cores", request.Value, newRequest),
		})
	}
	return remediations
}

// findSignal searches the EvidenceBag for the first signal whose Name contains the given prefix.
func findSignal(bag *evidence.EvidenceBag, namePrefix string) *evidence.Signal {
	for _, s := range bag.All() {
		if strings.HasPrefix(s.Name, namePrefix) || strings.Contains(s.Name, "/"+namePrefix) || s.Name == namePrefix {
			return &s
		}
	}
	return nil
}

// findAllSignals returns all signals matching the name prefix.
func findAllSignals(bag *evidence.EvidenceBag, namePrefix string) []evidence.Signal {
	var out []evidence.Signal
	for _, s := range bag.All() {
		if strings.HasPrefix(s.Name, namePrefix) || strings.Contains(s.Name, "/"+namePrefix) || s.Name == namePrefix {
			out = append(out, s)
		}
	}
	return out
}

func clampScore(s float64) float64 {
	if s > 1.0 {
		return 1.0
	}
	if s < 0.0 {
		return 0.0
	}
	return s
}
