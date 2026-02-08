package hypothesis

import (
	"context"
	"fmt"
	"strings"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// ImagePullFailure detects image pull errors as a root cause for pod failure.
type ImagePullFailure struct{}

// NewImagePullFailure creates an ImagePullFailure hypothesis.
func NewImagePullFailure() *ImagePullFailure {
	return &ImagePullFailure{}
}

func (h *ImagePullFailure) ID() string   { return "image-pull-failure" }
func (h *ImagePullFailure) Name() string { return "Image Pull Failure" }
func (h *ImagePullFailure) Description() string {
	return "Detects image pull errors preventing container startup"
}

func (h *ImagePullFailure) RequiredSignals() []SignalRequirement {
	return []SignalRequirement{
		{Name: "container_status", Type: evidence.SignalTypeStatus, Required: true},
		{Name: "k8s_event", Type: evidence.SignalTypeEvent, Required: false},
	}
}

var imagePullReasons = map[string]bool{
	"ImagePullBackOff":  true,
	"ErrImagePull":      true,
	"ErrImageNeverPull": true,
	"InvalidImageName":  true,
}

func (h *ImagePullFailure) Evaluate(ctx context.Context, bag *evidence.EvidenceBag) (*EvaluationResult, error) {
	result := &EvaluationResult{
		HypothesisID: h.ID(),
		Confidence:   ConfidenceLow,
	}

	containers := findAllSignals(bag, "container_status")
	if len(containers) == 0 {
		result.Explanation = "Insufficient data: no container status signals available"
		return result, nil
	}

	for _, cs := range containers {
		container := cs.Labels["container"]
		reason := cs.Labels["reason"]

		if cs.Labels["state"] == "waiting" && imagePullReasons[reason] {
			result.Score = clampScore(result.Score + 0.8)
			result.Confidence = ConfidenceHigh
			result.Findings = append(result.Findings, Finding{
				Description: fmt.Sprintf("Container %q is in %s: %s", container, reason, cs.Labels["message"]),
				Severity:    "critical",
				Signal:      "container_status",
				Value:       reason,
			})
		}
	}

	// Failed pull events
	for _, ev := range findAllSignals(bag, "k8s_event") {
		if ev.Labels["reason"] == "Failed" {
			msg := strings.ToLower(ev.Labels["message"])
			if strings.Contains(msg, "pull") || strings.Contains(msg, "image") {
				result.Score = clampScore(result.Score + 0.1)
				result.Findings = append(result.Findings, Finding{
					Description: fmt.Sprintf("Failed image event: %s", ev.Labels["message"]),
					Severity:    "warning",
					Signal:      "k8s_event",
				})
			}
		}
	}

	if len(result.Findings) > 0 {
		result.Explanation = buildImagePullExplanation(result.Findings)
		result.Remediations = buildImagePullRemediations(bag)
	} else {
		result.Explanation = "No image pull failure indicators detected"
	}

	return result, nil
}

func buildImagePullExplanation(findings []Finding) string {
	var parts []string
	for _, f := range findings {
		parts = append(parts, f.Description+".")
	}
	return strings.Join(parts, " ")
}

func buildImagePullRemediations(bag *evidence.EvidenceBag) []Remediation {
	t := bag.Target()
	return []Remediation{
		{
			Description: "Verify the image name and tag are correct",
			Command:     fmt.Sprintf("kubectl get pod %s -n %s -o jsonpath='{.spec.containers[*].image}'", t.Name, t.Namespace),
		},
		{
			Description: "Check registry access and credentials",
			Command:     fmt.Sprintf("kubectl get secrets -n %s --field-selector type=kubernetes.io/dockerconfigjson", t.Namespace),
		},
		{
			Description: "Verify imagePullSecrets are configured on the pod or service account",
			Command:     fmt.Sprintf("kubectl get pod %s -n %s -o jsonpath='{.spec.imagePullSecrets}'", t.Name, t.Namespace),
		},
	}
}
