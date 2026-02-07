//go:build integration

package explain

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

func TestOpenRouterIntegration(t *testing.T) {
	apiKey := os.Getenv("DIAGNOSE_LLM_API_KEY")
	if apiKey == "" {
		t.Skip("DIAGNOSE_LLM_API_KEY not set, skipping integration test")
	}
	baseURL := "https://openrouter.ai/api/v1"
	model := "google/gemini-2.0-flash-001"

	explainer := NewOpenAIExplainer(apiKey, model, baseURL)

	now := time.Now()
	result := &diagnosis.DiagnosisResult{
		Target:    evidence.Target{Kind: "pod", Name: "web-abc", Namespace: "production", Node: "node-1"},
		Window:    evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now},
		Timestamp: now,
		Hypotheses: []scoring.ScoredHypothesis{
			{
				EvaluationResult: hypothesis.EvaluationResult{
					HypothesisID: "cpu-throttling",
					Score:        0.85,
					Confidence:   hypothesis.ConfidenceHigh,
					Explanation:  "CPU throttle ratio: 85%",
					Findings: []hypothesis.Finding{
						{Description: "CPU throttle ratio is 85%", Severity: "critical", Value: "0.85"},
						{Description: "CPU usage is 3.6x the request (0.900 vs 0.250 cores)", Severity: "warning"},
					},
					Remediations: []hypothesis.Remediation{
						{Description: "Increase CPU limits to reduce throttling", Command: "kubectl set resources deployment/<name> -n production --limits=cpu=<value>"},
						{Description: "Consider increasing CPU request from 0.250 to 0.375 cores"},
					},
				},
				Classification: scoring.ClassificationPrimary,
				Rank:           1,
			},
			{
				EvaluationResult: hypothesis.EvaluationResult{
					HypothesisID: "memory-pressure",
					Score:        0.45,
					Confidence:   hypothesis.ConfidenceMedium,
					Explanation:  "Memory at 78% of limit",
					Findings: []hypothesis.Finding{
						{Description: "Memory working set is 78% of limit", Severity: "warning", Value: "0.78"},
					},
				},
				Classification: scoring.ClassificationContributing,
				Rank:           2,
			},
			{
				EvaluationResult: hypothesis.EvaluationResult{
					HypothesisID: "hpa-scaling",
					Score:        0.10,
					Confidence:   hypothesis.ConfidenceLow,
					Explanation:  "No scaling issues detected",
				},
				Classification: scoring.ClassificationUnlikely,
				Rank:           3,
			},
		},
		SignalCount: 23,
		Duration:    1200 * time.Millisecond,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	explanation, err := explainer.Explain(ctx, result)
	if err != nil {
		t.Fatalf("Explain() error: %v", err)
	}

	if explanation == "" {
		t.Fatal("expected non-empty explanation")
	}

	fmt.Printf("=== OpenRouter (gemini-2.0-flash) Response ===\n%s\n", explanation)
}
