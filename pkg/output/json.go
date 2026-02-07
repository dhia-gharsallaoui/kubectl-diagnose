package output

import (
	"encoding/json"
	"io"
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

// JSONFormatter renders a DiagnosisResult as JSON.
type JSONFormatter struct {
	Pretty bool
}

// NewJSONFormatter creates a JSONFormatter.
func NewJSONFormatter(pretty bool) *JSONFormatter {
	return &JSONFormatter{Pretty: pretty}
}

// jsonResult is the serializable representation.
type jsonResult struct {
	Target      jsonTarget       `json:"target"`
	Window      jsonWindow       `json:"window"`
	Timestamp   time.Time        `json:"timestamp"`
	Duration    string           `json:"duration"`
	SignalCount int              `json:"signal_count"`
	Hypotheses  []jsonHypothesis `json:"hypotheses"`
	Errors      []string         `json:"errors,omitempty"`
}

type jsonTarget struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Node      string `json:"node,omitempty"`
}

type jsonWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type jsonHypothesis struct {
	ID             string            `json:"id"`
	Rank           int               `json:"rank"`
	Score          float64           `json:"score"`
	Confidence     string            `json:"confidence"`
	Classification string            `json:"classification"`
	Explanation    string            `json:"explanation,omitempty"`
	Findings       []jsonFinding     `json:"findings,omitempty"`
	Remediations   []jsonRemediation `json:"remediations,omitempty"`
}

type jsonFinding struct {
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Signal      string `json:"signal,omitempty"`
	Value       string `json:"value,omitempty"`
}

type jsonRemediation struct {
	Description string `json:"description"`
	Command     string `json:"command,omitempty"`
}

func (f *JSONFormatter) Format(w io.Writer, result *diagnosis.DiagnosisResult) error {
	jr := jsonResult{
		Target: jsonTarget{
			Kind:      result.Target.Kind,
			Name:      result.Target.Name,
			Namespace: result.Target.Namespace,
			Node:      result.Target.Node,
		},
		Window: jsonWindow{
			Start: result.Window.Start,
			End:   result.Window.End,
		},
		Timestamp:   result.Timestamp,
		Duration:    result.Duration.String(),
		SignalCount: result.SignalCount,
		Errors:      result.CollectorErrors,
	}

	for _, h := range result.Hypotheses {
		jh := convertHypothesis(h)
		jr.Hypotheses = append(jr.Hypotheses, jh)
	}

	enc := json.NewEncoder(w)
	if f.Pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(jr)
}

func convertHypothesis(h scoring.ScoredHypothesis) jsonHypothesis {
	jh := jsonHypothesis{
		ID:             h.HypothesisID,
		Rank:           h.Rank,
		Score:          h.Score,
		Confidence:     string(h.Confidence),
		Classification: string(h.Classification),
		Explanation:    h.Explanation,
	}

	for _, f := range h.Findings {
		jh.Findings = append(jh.Findings, convertFinding(f))
	}
	for _, r := range h.Remediations {
		jh.Remediations = append(jh.Remediations, convertRemediation(r))
	}

	return jh
}

func convertFinding(f hypothesis.Finding) jsonFinding {
	return jsonFinding{
		Description: f.Description,
		Severity:    f.Severity,
		Signal:      f.Signal,
		Value:       f.Value,
	}
}

func convertRemediation(r hypothesis.Remediation) jsonRemediation {
	return jsonRemediation{
		Description: r.Description,
		Command:     r.Command,
	}
}
