package hypothesis

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// NodeContention detects node-level resource contention.
type NodeContention struct {
	CPUUtilizationThreshold float64
}

func NewNodeContention(threshold float64) *NodeContention {
	return &NodeContention{CPUUtilizationThreshold: threshold}
}

func (h *NodeContention) ID() string   { return "node-contention" }
func (h *NodeContention) Name() string { return "Node Resource Contention" }
func (h *NodeContention) Description() string {
	return "Detects node-level resource contention affecting pod performance"
}

func (h *NodeContention) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "node_cpu_seconds", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "node_throttled_pods", Type: evidence.SignalTypeMetric, Required: false},
		{Name: "node_condition", Type: evidence.SignalTypeStatus, Required: false},
		{Name: "node_memory_pressure", Type: evidence.SignalTypeStatus, Required: false},
	}
}

func (h *NodeContention) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	var score float64

	// Check node CPU utilization from Prometheus
	nodeCPU := findSignal(bag, "node_cpu_seconds")
	if nodeCPU != nil && nodeCPU.Value >= h.CPUUtilizationThreshold {
		score = 0.6
		result.Confidence = ConfidenceMedium
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("Node CPU utilization at %.1f%% (threshold: %.0f%%)",
				nodeCPU.Value*100, h.CPUUtilizationThreshold*100),
			Severity: "warning",
			Signal:   "node_cpu_seconds",
			Value:    fmt.Sprintf("%.2f", nodeCPU.Value),
		})
	}

	// Check for multiple throttled pods on the same node
	throttledPods := findAllSignals(bag, "node_throttled_pods")
	throttledCount := 0
	for _, s := range throttledPods {
		if s.Value > 0 {
			throttledCount++
		}
	}
	if throttledCount > 1 {
		score = clampScore(score + 0.2)
		result.Confidence = ConfidenceHigh
		result.Findings = append(result.Findings, Finding{
			Description: fmt.Sprintf("%d pods throttled on the same node", throttledCount),
			Severity:    "warning",
			Signal:      "node_throttled_pods",
			Value:       fmt.Sprintf("%d", throttledCount),
		})
	}

	// Check node conditions
	for _, s := range bag.All() {
		if s.Name == "node_condition" && s.Labels["status"] == "True" {
			switch s.Labels["condition"] {
			case "MemoryPressure", "DiskPressure", "PIDPressure":
				score = clampScore(score + 0.15)
				result.Findings = append(result.Findings, Finding{
					Description: fmt.Sprintf("Node condition %s is True: %s",
						s.Labels["condition"], s.Labels["message"]),
					Severity: "warning",
					Signal:   "node_condition",
				})
			}
		}
	}

	// Node memory pressure from specific signal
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
		result.Explanation = buildNodeExplanation(result.Findings)
		result.Remediations = []Remediation{
			{Description: "Consider moving workload to a less loaded node"},
			{Description: "Add more nodes to the cluster or use node auto-scaler"},
			{
				Description: "Cordon the node and drain if critically overloaded",
				Command:     fmt.Sprintf("kubectl cordon %s && kubectl drain %s --ignore-daemonsets", bag.Target().Node, bag.Target().Node),
			},
		}
	} else {
		result.Explanation = "No node contention detected"
	}

	return result, nil
}

func buildNodeExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description)
	}
	return strings.Join(parts, ". ") + "."
}
