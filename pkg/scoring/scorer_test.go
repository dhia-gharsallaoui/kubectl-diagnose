package scoring

import (
	"testing"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
)

func TestScorer_Rank(t *testing.T) {
	scorer := NewScorer()
	results := []*hypothesis.EvaluationResult{
		{HypothesisID: "low", Score: 0.1},
		{HypothesisID: "high", Score: 0.85},
		{HypothesisID: "mid", Score: 0.5},
	}

	scored := scorer.Rank(results)

	if len(scored) != 3 {
		t.Fatalf("expected 3 scored; got %d", len(scored))
	}

	// Check ordering
	if scored[0].HypothesisID != "high" {
		t.Errorf("rank 1: expected high; got %s", scored[0].HypothesisID)
	}
	if scored[1].HypothesisID != "mid" {
		t.Errorf("rank 2: expected mid; got %s", scored[1].HypothesisID)
	}
	if scored[2].HypothesisID != "low" {
		t.Errorf("rank 3: expected low; got %s", scored[2].HypothesisID)
	}

	// Check ranks
	if scored[0].Rank != 1 || scored[1].Rank != 2 || scored[2].Rank != 3 {
		t.Error("ranks not assigned correctly")
	}

	// Check classifications
	if scored[0].Classification != ClassificationPrimary {
		t.Errorf("high score: expected primary; got %s", scored[0].Classification)
	}
	if scored[1].Classification != ClassificationContributing {
		t.Errorf("mid score: expected contributing; got %s", scored[1].Classification)
	}
	if scored[2].Classification != ClassificationUnlikely {
		t.Errorf("low score: expected unlikely; got %s", scored[2].Classification)
	}
}

func TestScorer_BoundaryScores(t *testing.T) {
	scorer := NewScorer()

	tests := []struct {
		score float64
		want  Classification
	}{
		{0.7, ClassificationPrimary},
		{0.69, ClassificationContributing},
		{0.3, ClassificationContributing},
		{0.29, ClassificationUnlikely},
		{0.0, ClassificationUnlikely},
		{1.0, ClassificationPrimary},
	}

	for _, tt := range tests {
		results := []*hypothesis.EvaluationResult{
			{HypothesisID: "test", Score: tt.score},
		}
		scored := scorer.Rank(results)
		if scored[0].Classification != tt.want {
			t.Errorf("score %.2f: expected %s; got %s", tt.score, tt.want, scored[0].Classification)
		}
	}
}

func TestScorer_EmptyResults(t *testing.T) {
	scorer := NewScorer()
	scored := scorer.Rank(nil)
	if len(scored) != 0 {
		t.Errorf("expected empty; got %d", len(scored))
	}
}
