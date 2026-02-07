package diagnosis

import (
	"context"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/collector"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

// Engine orchestrates the full diagnosis pipeline:
// collect evidence → evaluate hypotheses → score → produce result.
type Engine struct {
	aggregator *collector.Aggregator
	registry   *hypothesis.Registry
	scorer     *scoring.Scorer
}

// NewEngine creates a diagnosis engine.
func NewEngine(
	aggregator *collector.Aggregator,
	registry *hypothesis.Registry,
	scorer *scoring.Scorer,
) *Engine {
	return &Engine{
		aggregator: aggregator,
		registry:   registry,
		scorer:     scorer,
	}
}

// Diagnose runs the full pipeline for the given request.
func (e *Engine) Diagnose(ctx context.Context, req DiagnosisRequest) (*DiagnosisResult, error) {
	start := time.Now()

	// 1. Collect evidence
	bag, collectorErrors := e.aggregator.CollectAll(ctx, req.Target, req.Window)

	// 2. Evaluate each hypothesis
	var evalResults []*hypothesis.EvaluationResult
	for _, h := range e.registry.All() {
		result, err := h.Evaluate(ctx, bag)
		if err != nil {
			collectorErrors = append(collectorErrors, "hypothesis "+h.ID()+": "+err.Error())
			continue
		}
		evalResults = append(evalResults, result)
	}

	// 3. Score and rank
	scored := e.scorer.Rank(evalResults)

	return &DiagnosisResult{
		Target:          req.Target,
		Window:          req.Window,
		Timestamp:       time.Now(),
		Hypotheses:      scored,
		SignalCount:     bag.Len(),
		CollectorErrors: collectorErrors,
		Duration:        time.Since(start),
	}, nil
}

// DiagnoseWithBag runs the pipeline with an already-populated evidence bag.
// Useful for testing.
func (e *Engine) DiagnoseWithBag(ctx context.Context, bag *evidence.EvidenceBag) (*DiagnosisResult, error) {
	start := time.Now()

	var evalResults []*hypothesis.EvaluationResult
	for _, h := range e.registry.All() {
		result, err := h.Evaluate(ctx, bag)
		if err != nil {
			continue
		}
		evalResults = append(evalResults, result)
	}

	scored := e.scorer.Rank(evalResults)

	return &DiagnosisResult{
		Target:      bag.Target(),
		Window:      bag.Window(),
		Timestamp:   time.Now(),
		Hypotheses:  scored,
		SignalCount: bag.Len(),
		Duration:    time.Since(start),
	}, nil
}
