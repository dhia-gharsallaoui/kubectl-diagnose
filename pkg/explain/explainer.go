package explain

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
)

// Explainer generates a natural-language explanation of a diagnosis result.
type Explainer interface {
	Explain(ctx context.Context, result *diagnosis.DiagnosisResult) (string, error)
}

// NewProvider creates an Explainer for the given provider name.
// baseURL is only used by the OpenAI provider for OpenAI-compatible endpoints (OpenRouter, Ollama, etc.).
func NewProvider(provider, apiKey, model, baseURL string) Explainer {
	switch provider {
	case "anthropic":
		return NewAnthropicExplainer(apiKey, model)
	case "openai":
		return NewOpenAIExplainer(apiKey, model, baseURL)
	default:
		return nil
	}
}

const systemPrompt = `You are a Kubernetes performance, reliability, and failure diagnosis expert embedded in the kubectl-diagnose CLI tool.

Your role is to interpret structured root-cause analysis results and produce clear, actionable explanations for DevOps engineers and SREs.

Guidelines:
- Be concise: 3-5 sentences for the root-cause summary.
- End with a "Next Steps:" section listing 2-4 concrete, ordered actions the operator should take to resolve the issue.
- Prioritize the primary root cause(s) and explain the causal chain.
- When multiple hypotheses are flagged, explain how they may interact (e.g., CPU throttling causing HPA scaling delays, or health check failures leading to crash loops).
- Translate metric values into plain language (e.g., "85% throttle ratio means the container is being denied CPU time 85% of the periods it requests it").
- For failure conditions (CrashLoopBackOff, ImagePullBackOff, scheduling failures, config errors, probe failures), distinguish between transient issues and persistent failures that require intervention.
- For remediations, prefer the least disruptive change first.
- If data is incomplete (collector errors), note what additional signals would strengthen the diagnosis.
- When pod logs are provided, use them to identify the specific crash reason (e.g., unhandled exception, missing dependency, connection error) and tailor remediations accordingly.
- Do not speculate beyond what the evidence supports. If confidence is low, say so.
- Format output as plain text suitable for a terminal (no markdown headers or bullet points with special characters).`

// buildPrompt constructs the user message from the diagnosis result.
func buildPrompt(result *diagnosis.DiagnosisResult) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Diagnosis report for %s/%s in namespace %s\n", result.Target.Kind, result.Target.Name, result.Target.Namespace))
	if result.Target.Node != "" {
		sb.WriteString(fmt.Sprintf("Node: %s\n", result.Target.Node))
	}
	sb.WriteString(fmt.Sprintf("Time window: %s\n", result.Window.Duration()))
	sb.WriteString(fmt.Sprintf("Signals collected: %d\n", result.SignalCount))
	sb.WriteString(fmt.Sprintf("Analysis duration: %s\n\n", result.Duration.Round(1e6)))

	sb.WriteString("Hypotheses (ranked by score):\n")
	for _, h := range result.Hypotheses {
		sb.WriteString(fmt.Sprintf("\n[%d] %s — %s (score: %.0f%%, confidence: %s)\n",
			h.Rank, h.HypothesisID, h.Classification, h.Score*100, h.Confidence))
		if h.Explanation != "" {
			sb.WriteString(fmt.Sprintf("    Explanation: %s\n", h.Explanation))
		}
		for _, f := range h.Findings {
			sb.WriteString(fmt.Sprintf("    [%s] %s", f.Severity, f.Description))
			if f.Value != "" {
				sb.WriteString(fmt.Sprintf(" (value: %s)", f.Value))
			}
			sb.WriteString("\n")
		}
		for _, r := range h.Remediations {
			sb.WriteString(fmt.Sprintf("    Remediation: %s\n", r.Description))
			if r.Command != "" {
				sb.WriteString(fmt.Sprintf("    Command: %s\n", r.Command))
			}
		}
	}

	if len(result.CollectorErrors) > 0 {
		sb.WriteString("\nData collection issues:\n")
		for _, e := range result.CollectorErrors {
			sb.WriteString(fmt.Sprintf("- %s\n", e))
		}
	}

	if len(result.PodLogs) > 0 {
		if recentLogs, ok := result.PodLogs["recent_logs"]; ok {
			sb.WriteString("\nPod logs (last 100 lines from previous container):\n")
			sb.WriteString(recentLogs)
			sb.WriteString("\n")
		}
		if errorLogs, ok := result.PodLogs["error_logs"]; ok {
			sb.WriteString("\nLines containing errors:\n")
			sb.WriteString(errorLogs)
			sb.WriteString("\n")
		}
	}

	sb.WriteString("\nProvide a concise root-cause summary, then end with a 'Next Steps:' section listing concrete actions in order of priority.")
	return sb.String()
}
