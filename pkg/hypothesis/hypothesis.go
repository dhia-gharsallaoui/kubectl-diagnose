package hypothesis

import (
	"context"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// ConfidenceLevel classifies confidence in a hypothesis.
type ConfidenceLevel string

const (
	ConfidenceHigh   ConfidenceLevel = "high"
	ConfidenceMedium ConfidenceLevel = "medium"
	ConfidenceLow    ConfidenceLevel = "low"
)

// SignalRequirement describes a signal needed by a hypothesis.
type SignalRequirement struct {
	Name     string
	Type     evidence.SignalType
	Required bool // if true, hypothesis cannot evaluate without it
}

// Finding represents a specific observation made during evaluation.
type Finding struct {
	Description string
	Severity    string // "critical", "warning", "info"
	Signal      string // which signal produced this finding
	Value       string // human-readable value
}

// Remediation suggests an action to resolve the issue.
type Remediation struct {
	Description string
	Command     string // optional kubectl command
}

// EvaluationResult is the output of a hypothesis evaluation.
type EvaluationResult struct {
	HypothesisID string
	Score        float64 // 0.0–1.0
	Confidence   ConfidenceLevel
	Explanation  string
	Findings     []Finding
	Remediations []Remediation
}

// Hypothesis represents a root-cause hypothesis that can be evaluated
// against collected evidence.
type Hypothesis interface {
	ID() string
	Name() string
	Description() string
	RequiredSignals() []SignalRequirement
	Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error)
}
