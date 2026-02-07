package output

import (
	"io"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
)

// Formatter renders a DiagnosisResult to a writer.
type Formatter interface {
	Format(w io.Writer, result *diagnosis.DiagnosisResult) error
}
