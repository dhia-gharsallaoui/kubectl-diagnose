package diagnosis

import (
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

// DiagnosisRequest holds the input parameters for a diagnosis.
type DiagnosisRequest struct {
	Target evidence.Target
	Window evidence.TimeWindow
}

// DiagnosisResult holds the complete output of a diagnosis.
type DiagnosisResult struct {
	Target          evidence.Target
	Window          evidence.TimeWindow
	Timestamp       time.Time
	Hypotheses      []scoring.ScoredHypothesis
	SignalCount     int
	CollectorErrors []string
	Duration        time.Duration
	PodLogs         map[string]string // optional, keyed by label (e.g. "recent_logs", "error_logs")
}

// PrimaryHypotheses returns hypotheses classified as primary causes.
func (r *DiagnosisResult) PrimaryHypotheses() []scoring.ScoredHypothesis {
	var out []scoring.ScoredHypothesis
	for _, h := range r.Hypotheses {
		if h.Classification == scoring.ClassificationPrimary {
			out = append(out, h)
		}
	}
	return out
}

// ContributingHypotheses returns hypotheses classified as contributing factors.
func (r *DiagnosisResult) ContributingHypotheses() []scoring.ScoredHypothesis {
	var out []scoring.ScoredHypothesis
	for _, h := range r.Hypotheses {
		if h.Classification == scoring.ClassificationContributing {
			out = append(out, h)
		}
	}
	return out
}
