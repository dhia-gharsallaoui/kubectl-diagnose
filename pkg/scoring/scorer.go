package scoring

import (
	"sort"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
)

// Classification categorizes a hypothesis result.
type Classification string

const (
	ClassificationPrimary      Classification = "primary"
	ClassificationContributing Classification = "contributing"
	ClassificationUnlikely     Classification = "unlikely"
)

const (
	PrimaryThreshold      = 0.7
	ContributingThreshold = 0.3
)

// ScoredHypothesis wraps an evaluation result with classification.
type ScoredHypothesis struct {
	hypothesis.EvaluationResult
	Classification Classification
	Rank           int
}

// Scorer ranks and classifies hypothesis evaluation results.
type Scorer struct{}

// NewScorer creates a new Scorer.
func NewScorer() *Scorer {
	return &Scorer{}
}

// Rank takes raw evaluation results, sorts them by score descending,
// classifies each, and assigns ranks.
func (s *Scorer) Rank(results []*hypothesis.EvaluationResult) []ScoredHypothesis {
	scored := make([]ScoredHypothesis, len(results))
	for i, r := range results {
		scored[i] = ScoredHypothesis{
			EvaluationResult: *r,
			Classification:   classify(r.Score),
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})

	for i := range scored {
		scored[i].Rank = i + 1
	}

	return scored
}

func classify(score float64) Classification {
	switch {
	case score >= PrimaryThreshold:
		return ClassificationPrimary
	case score >= ContributingThreshold:
		return ClassificationContributing
	default:
		return ClassificationUnlikely
	}
}
