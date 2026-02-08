package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

// TextFormatter renders colored terminal output with a findings tree.
type TextFormatter struct{}

// NewTextFormatter creates a TextFormatter.
func NewTextFormatter() *TextFormatter {
	return &TextFormatter{}
}

func (f *TextFormatter) Format(w io.Writer, result *diagnosis.DiagnosisResult) error {
	bold := color.New(color.Bold)
	red := color.New(color.FgRed, color.Bold)
	yellow := color.New(color.FgYellow)
	green := color.New(color.FgGreen)
	cyan := color.New(color.FgCyan)
	dim := color.New(color.Faint)

	// Header
	bold.Fprintf(w, "\n=== Diagnosis Report ===\n")
	fmt.Fprintf(w, "Target:     %s/%s (namespace: %s)\n", result.Target.Kind, result.Target.Name, result.Target.Namespace)
	fmt.Fprintf(w, "Window:     %s to %s (%s)\n",
		result.Window.Start.Format("15:04:05"),
		result.Window.End.Format("15:04:05"),
		result.Window.Duration().String())
	fmt.Fprintf(w, "Signals:    %d collected in %s\n\n", result.SignalCount, result.Duration.Round(1e6))

	if len(result.CollectorErrors) > 0 {
		yellow.Fprintf(w, "Warnings:\n")
		for _, e := range result.CollectorErrors {
			fmt.Fprintf(w, "  ! %s\n", e)
		}
		fmt.Fprintln(w)
	}

	if len(result.Hypotheses) == 0 {
		dim.Fprintf(w, "No hypotheses evaluated.\n")
		return nil
	}

	// Primary causes
	primaries := result.PrimaryHypotheses()
	if len(primaries) > 0 {
		red.Fprintf(w, "PRIMARY CAUSES:\n")
		for _, h := range primaries {
			formatHypothesis(w, h, red, yellow, cyan, dim)
		}
		fmt.Fprintln(w)
	}

	// Contributing factors
	contributing := result.ContributingHypotheses()
	if len(contributing) > 0 {
		yellow.Fprintf(w, "CONTRIBUTING FACTORS:\n")
		for _, h := range contributing {
			formatHypothesis(w, h, yellow, yellow, cyan, dim)
		}
		fmt.Fprintln(w)
	}

	// Also evaluated (collapsed unlikely)
	var unlikely []scoring.ScoredHypothesis
	for _, h := range result.Hypotheses {
		if h.Classification == scoring.ClassificationUnlikely {
			unlikely = append(unlikely, h)
		}
	}
	if len(unlikely) > 0 {
		var nonZero []string
		var zeroCount int
		for _, h := range unlikely {
			if h.Score > 0 {
				nonZero = append(nonZero, fmt.Sprintf("%s (%.0f%%)", h.HypothesisID, h.Score*100))
			} else {
				zeroCount++
			}
		}
		var parts []string
		parts = append(parts, nonZero...)
		if zeroCount > 0 {
			if zeroCount == 1 {
				parts = append(parts, "1 other (0%)")
			} else {
				parts = append(parts, fmt.Sprintf("%d others (0%%)", zeroCount))
			}
		}
		if len(parts) > 0 {
			dim.Fprintf(w, "ALSO EVALUATED: %s\n", strings.Join(parts, ", "))
		} else {
			dim.Fprintf(w, "ALSO EVALUATED: %d hypotheses scored 0%%\n", len(unlikely))
		}
		fmt.Fprintln(w)
	}

	green.Fprintf(w, "---\n")
	return nil
}

func formatHypothesis(w io.Writer, h scoring.ScoredHypothesis, titleColor, warnColor, infoColor, dimColor *color.Color) {
	titleColor.Fprintf(w, "  [%d] %s", h.Rank, h.HypothesisID)
	fmt.Fprintf(w, " (score: %.0f%%, confidence: %s)\n", h.Score*100, h.Confidence)

	if len(h.Findings) > 0 {
		for _, f := range h.Findings {
			marker := "  "
			switch f.Severity {
			case "critical":
				warnColor.Fprintf(w, "      %s", marker)
				warnColor.Fprintf(w, "[%s] ", strings.ToUpper(f.Severity))
			case "warning":
				warnColor.Fprintf(w, "      %s[%s] ", marker, f.Severity)
			default:
				infoColor.Fprintf(w, "      %s[%s] ", marker, f.Severity)
			}
			fmt.Fprintf(w, "%s\n", f.Description)
		}
	}

	if len(h.Remediations) > 0 {
		fmt.Fprintf(w, "      Remediations:\n")
		for _, r := range h.Remediations {
			fmt.Fprintf(w, "        -> %s\n", r.Description)
			if r.Command != "" {
				dimColor.Fprintf(w, "           $ %s\n", r.Command)
			}
		}
	}
}
