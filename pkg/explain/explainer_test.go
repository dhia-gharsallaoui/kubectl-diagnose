package explain

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	anthropicopt "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

func sampleDiagnosisResult() *diagnosis.DiagnosisResult {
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
						{Description: "Throttle ratio is 85%", Severity: "critical"},
					},
					Remediations: []hypothesis.Remediation{
						{Description: "Increase CPU limits"},
					},
				},
				Classification: scoring.ClassificationPrimary,
				Rank:           1,
			},
		},
		SignalCount: 10,
		Duration:    100 * time.Millisecond,
	}
}

func TestNewProvider(t *testing.T) {
	tests := []struct {
		provider string
		wantNil  bool
	}{
		{"anthropic", false},
		{"openai", false},
		{"unknown", true},
	}
	for _, tt := range tests {
		p := NewProvider(tt.provider, "test-key", "", "")
		if (p == nil) != tt.wantNil {
			t.Errorf("NewProvider(%q): nil=%v; want nil=%v", tt.provider, p == nil, tt.wantNil)
		}
	}
}

func TestBuildPrompt(t *testing.T) {
	result := sampleDiagnosisResult()
	prompt := buildPrompt(result)

	checks := []string{
		"pod/web-abc",
		"production",
		"cpu-throttling",
		"85%",
		"Increase CPU limits",
	}
	for _, s := range checks {
		if !strings.Contains(prompt, s) {
			t.Errorf("prompt missing %q", s)
		}
	}
}

func TestSystemPrompt(t *testing.T) {
	if systemPrompt == "" {
		t.Error("system prompt should not be empty")
	}
	checks := []string{
		"Kubernetes",
		"root cause",
		"actionable",
		"terminal",
	}
	for _, s := range checks {
		if !strings.Contains(systemPrompt, s) {
			t.Errorf("system prompt missing %q", s)
		}
	}
}

func TestAnthropicExplainer_MockServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing API key header")
		}

		resp := map[string]any{
			"id":    "msg_test",
			"type":  "message",
			"role":  "assistant",
			"model": "claude-sonnet-4-5-20250929",
			"content": []map[string]string{
				{"type": "text", "text": "The pod is CPU throttled due to tight limits."},
			},
			"stop_reason": "end_turn",
			"usage":       map[string]int{"input_tokens": 100, "output_tokens": 50},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := anthropic.NewClient(
		anthropicopt.WithAPIKey("test-key"),
		anthropicopt.WithBaseURL(server.URL),
	)

	e := &AnthropicExplainer{
		client: client,
		model:  anthropic.ModelClaudeSonnet4_5_20250929,
	}

	explanation, err := e.Explain(context.Background(), sampleDiagnosisResult())
	if err != nil {
		t.Fatalf("Explain() error: %v", err)
	}

	if !strings.Contains(explanation, "CPU throttled") {
		t.Errorf("explanation = %q; want to contain 'CPU throttled'", explanation)
	}
}

func TestOpenAIExplainer_MockServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-key" {
			t.Errorf("Authorization = %q; want 'Bearer test-key'", auth)
		}

		resp := map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   "gpt-4o",
			"choices": []map[string]any{
				{
					"index": 0,
					"message": map[string]string{
						"role":    "assistant",
						"content": "The pod is experiencing CPU throttling.",
					},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]int{
				"prompt_tokens":     100,
				"completion_tokens": 50,
				"total_tokens":      150,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := openai.NewClient(
		openaiopt.WithAPIKey("test-key"),
		openaiopt.WithBaseURL(server.URL+"/v1"),
	)

	e := &OpenAIExplainer{
		client: client,
		model:  openai.ChatModelGPT4o,
	}

	explanation, err := e.Explain(context.Background(), sampleDiagnosisResult())
	if err != nil {
		t.Fatalf("Explain() error: %v", err)
	}

	if !strings.Contains(explanation, "CPU throttling") {
		t.Errorf("explanation = %q; want to contain 'CPU throttling'", explanation)
	}
}

func TestOpenAIExplainer_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error": {"message": "rate limited", "type": "rate_limit_error"}}`))
	}))
	defer server.Close()

	client := openai.NewClient(
		openaiopt.WithAPIKey("test-key"),
		openaiopt.WithBaseURL(server.URL+"/v1"),
		openaiopt.WithMaxRetries(0),
	)

	e := &OpenAIExplainer{
		client: client,
		model:  openai.ChatModelGPT4o,
	}

	_, err := e.Explain(context.Background(), sampleDiagnosisResult())
	if err == nil {
		t.Fatal("expected error for 429 response")
	}
}

func TestAnthropicExplainer_InterfaceSatisfaction(t *testing.T) {
	var _ Explainer = (*AnthropicExplainer)(nil)
}

func TestOpenAIExplainer_InterfaceSatisfaction(t *testing.T) {
	var _ Explainer = (*OpenAIExplainer)(nil)
}
