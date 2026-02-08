package output

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fatih/color"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

func init() {
	// Disable color for predictable test output.
	color.NoColor = true
}

func sampleResult() *diagnosis.DiagnosisResult {
	now := time.Now()
	return &diagnosis.DiagnosisResult{
		Target:    evidence.Target{Kind: "pod", Name: "web-abc", Namespace: "production"},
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
						{Description: "Throttle ratio is 85%", Severity: "critical", Value: "0.85"},
						{Description: "Usage 3.6x request", Severity: "warning", Value: "3.6"},
					},
					Remediations: []hypothesis.Remediation{
						{Description: "Increase CPU limits", Command: "kubectl set resources ..."},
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
					Explanation:  "Memory at 78%",
				},
				Classification: scoring.ClassificationContributing,
				Rank:           2,
			},
			{
				EvaluationResult: hypothesis.EvaluationResult{
					HypothesisID: "cold-start",
					Score:        0.1,
					Confidence:   hypothesis.ConfidenceLow,
				},
				Classification: scoring.ClassificationUnlikely,
				Rank:           3,
			},
		},
		SignalCount: 15,
		Duration:    123 * time.Millisecond,
	}
}

func TestTextFormatter_Format(t *testing.T) {
	f := NewTextFormatter()
	var buf bytes.Buffer

	err := f.Format(&buf, sampleResult())
	if err != nil {
		t.Fatalf("Format() error: %v", err)
	}

	output := buf.String()

	checks := []string{
		"Diagnosis Report",
		"pod/web-abc",
		"production",
		"15 collected in",
		"PRIMARY CAUSES",
		"cpu-throttling",
		"85%",
		"CONTRIBUTING FACTORS",
		"memory-pressure",
		"ALSO EVALUATED",
		"cold-start (10%)",
		"Increase CPU limits",
	}
	for _, s := range checks {
		if !strings.Contains(output, s) {
			t.Errorf("output missing %q", s)
		}
	}
}

func TestTextFormatter_EmptyResult(t *testing.T) {
	f := NewTextFormatter()
	var buf bytes.Buffer

	result := &diagnosis.DiagnosisResult{
		Target:    evidence.Target{Kind: "pod", Name: "test", Namespace: "default"},
		Window:    evidence.TimeWindow{Start: time.Now().Add(-15 * time.Minute), End: time.Now()},
		Timestamp: time.Now(),
	}

	err := f.Format(&buf, result)
	if err != nil {
		t.Fatalf("Format() error: %v", err)
	}

	if !strings.Contains(buf.String(), "No hypotheses evaluated") {
		t.Error("expected 'No hypotheses evaluated' message")
	}
}

func TestTextFormatter_WithErrors(t *testing.T) {
	f := NewTextFormatter()
	var buf bytes.Buffer

	result := &diagnosis.DiagnosisResult{
		Target:          evidence.Target{Kind: "pod", Name: "test", Namespace: "default"},
		Window:          evidence.TimeWindow{Start: time.Now().Add(-15 * time.Minute), End: time.Now()},
		CollectorErrors: []string{"prometheus connection refused"},
	}

	err := f.Format(&buf, result)
	if err != nil {
		t.Fatalf("Format() error: %v", err)
	}

	if !strings.Contains(buf.String(), "Warnings") {
		t.Error("expected warnings section")
	}
	if !strings.Contains(buf.String(), "prometheus connection refused") {
		t.Error("expected error message in output")
	}
}
