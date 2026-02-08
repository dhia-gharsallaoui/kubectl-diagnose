package collector

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// KubernetesCollector gathers signals from the Kubernetes API (pod status,
// events, node conditions, HPA status).
type KubernetesCollector struct {
	clientset kubernetes.Interface
}

// NewKubernetesCollector creates a KubernetesCollector.
func NewKubernetesCollector(clientset kubernetes.Interface) *KubernetesCollector {
	return &KubernetesCollector{clientset: clientset}
}

func (c *KubernetesCollector) Name() string                     { return "kubernetes" }
func (c *KubernetesCollector) Type() evidence.SignalType        { return evidence.SignalTypeStatus }
func (c *KubernetesCollector) Available(_ context.Context) bool { return c.clientset != nil }

// Collect gathers pod status, events, node conditions, and HPA status.
func (c *KubernetesCollector) Collect(
	ctx context.Context,
	target evidence.Target,
	window evidence.TimeWindow,
) ([]evidence.Signal, error) {
	var signals []evidence.Signal

	podSignals, err := c.collectPodStatus(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("collecting pod status: %w", err)
	}
	signals = append(signals, podSignals...)

	eventSignals, err := c.collectEvents(ctx, target, window)
	if err != nil {
		return nil, fmt.Errorf("collecting events: %w", err)
	}
	signals = append(signals, eventSignals...)

	if target.Node != "" {
		nodeSignals, err := c.collectNodeConditions(ctx, target.Node)
		if err != nil {
			return nil, fmt.Errorf("collecting node conditions: %w", err)
		}
		signals = append(signals, nodeSignals...)
	}

	hpaSignals, err := c.collectHPA(ctx, target)
	if err != nil {
		// HPA collection is best-effort; autoscaling API may not be available.
		signals = append(signals, evidence.Signal{
			Name:      "hpa_error",
			Type:      evidence.SignalTypeStatus,
			Source:    "kubernetes",
			Labels:    map[string]string{"error": err.Error()},
			Timestamp: time.Now(),
		})
	} else {
		signals = append(signals, hpaSignals...)
	}

	return signals, nil
}

func (c *KubernetesCollector) collectPodStatus(ctx context.Context, target evidence.Target) ([]evidence.Signal, error) {
	pod, err := c.clientset.CoreV1().Pods(target.Namespace).Get(ctx, target.Name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	var signals []evidence.Signal

	// Pod phase signal
	signals = append(signals, evidence.Signal{
		Name:      "pod_phase",
		Type:      evidence.SignalTypeStatus,
		Source:    "kubernetes",
		Labels:    map[string]string{"phase": string(pod.Status.Phase)},
		Timestamp: time.Now(),
	})

	// Container statuses
	for _, cs := range pod.Status.ContainerStatuses {
		labels := map[string]string{
			"container": cs.Name,
			"ready":     fmt.Sprintf("%v", cs.Ready),
			"restarts":  fmt.Sprintf("%d", cs.RestartCount),
		}

		if cs.State.Waiting != nil {
			labels["state"] = "waiting"
			labels["reason"] = cs.State.Waiting.Reason
			labels["message"] = cs.State.Waiting.Message
		} else if cs.State.Running != nil {
			labels["state"] = "running"
			labels["started_at"] = cs.State.Running.StartedAt.Format(time.RFC3339)
		} else if cs.State.Terminated != nil {
			labels["state"] = "terminated"
			labels["reason"] = cs.State.Terminated.Reason
			labels["exit_code"] = fmt.Sprintf("%d", cs.State.Terminated.ExitCode)
		}

		// Detect OOMKilled from last termination
		if cs.LastTerminationState.Terminated != nil &&
			cs.LastTerminationState.Terminated.Reason == "OOMKilled" {
			labels["last_termination_reason"] = "OOMKilled"
		}

		signals = append(signals, evidence.Signal{
			Name:      "container_status",
			Type:      evidence.SignalTypeStatus,
			Source:    "kubernetes",
			Labels:    labels,
			Value:     float64(cs.RestartCount),
			Timestamp: time.Now(),
		})
	}

	// Pod conditions
	signals = append(signals, collectPodConditions(pod)...)

	return signals, nil
}

func collectPodConditions(pod *corev1.Pod) []evidence.Signal {
	var signals []evidence.Signal
	for _, cond := range pod.Status.Conditions {
		signals = append(signals, evidence.Signal{
			Name:   "pod_condition",
			Type:   evidence.SignalTypeStatus,
			Source: "kubernetes",
			Labels: map[string]string{
				"condition": string(cond.Type),
				"status":    string(cond.Status),
				"reason":    cond.Reason,
				"message":   cond.Message,
			},
			Timestamp: cond.LastTransitionTime.Time,
		})
	}
	return signals
}

func (c *KubernetesCollector) collectEvents(ctx context.Context, target evidence.Target, window evidence.TimeWindow) ([]evidence.Signal, error) {
	fieldSelector := fmt.Sprintf("involvedObject.name=%s,involvedObject.namespace=%s", target.Name, target.Namespace)
	events, err := c.clientset.CoreV1().Events(target.Namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fieldSelector,
	})
	if err != nil {
		return nil, err
	}

	var signals []evidence.Signal
	for _, event := range events.Items {
		eventTime := event.LastTimestamp.Time
		if eventTime.IsZero() {
			eventTime = event.CreationTimestamp.Time
		}

		if !window.Contains(eventTime) {
			continue
		}

		signals = append(signals, evidence.Signal{
			Name:   "k8s_event",
			Type:   evidence.SignalTypeEvent,
			Source: "kubernetes",
			Labels: map[string]string{
				"reason":  event.Reason,
				"message": event.Message,
				"type":    event.Type,
				"count":   fmt.Sprintf("%d", event.Count),
			},
			Value:     float64(event.Count),
			Timestamp: eventTime,
		})
	}
	return signals, nil
}

func (c *KubernetesCollector) collectNodeConditions(ctx context.Context, nodeName string) ([]evidence.Signal, error) {
	node, err := c.clientset.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	var signals []evidence.Signal
	for _, cond := range node.Status.Conditions {
		signals = append(signals, evidence.Signal{
			Name:   "node_condition",
			Type:   evidence.SignalTypeStatus,
			Source: "kubernetes",
			Labels: map[string]string{
				"node":      nodeName,
				"condition": string(cond.Type),
				"status":    string(cond.Status),
				"reason":    cond.Reason,
				"message":   cond.Message,
			},
			Timestamp: cond.LastTransitionTime.Time,
		})
	}

	// Memory/disk pressure as specific signals
	for _, cond := range node.Status.Conditions {
		if cond.Status != corev1.ConditionTrue {
			continue
		}
		switch cond.Type {
		case corev1.NodeMemoryPressure:
			signals = append(signals, evidence.Signal{
				Name:      "node_memory_pressure",
				Type:      evidence.SignalTypeStatus,
				Source:    "kubernetes",
				Labels:    map[string]string{"node": nodeName},
				Value:     1.0,
				Timestamp: cond.LastTransitionTime.Time,
			})
		case corev1.NodeDiskPressure:
			signals = append(signals, evidence.Signal{
				Name:      "node_disk_pressure",
				Type:      evidence.SignalTypeStatus,
				Source:    "kubernetes",
				Labels:    map[string]string{"node": nodeName},
				Value:     1.0,
				Timestamp: cond.LastTransitionTime.Time,
			})
		}
	}

	return signals, nil
}

func (c *KubernetesCollector) collectHPA(ctx context.Context, target evidence.Target) ([]evidence.Signal, error) {
	hpaList, err := c.clientset.AutoscalingV2().HorizontalPodAutoscalers(target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var signals []evidence.Signal
	for _, hpa := range hpaList.Items {
		// Check if HPA targets the pod's owner (approximate: match namespace)
		signals = append(signals, evidence.Signal{
			Name:   "hpa_status",
			Type:   evidence.SignalTypeStatus,
			Source: "kubernetes",
			Labels: map[string]string{
				"hpa_name":         hpa.Name,
				"current_replicas": fmt.Sprintf("%d", hpa.Status.CurrentReplicas),
				"desired_replicas": fmt.Sprintf("%d", hpa.Status.DesiredReplicas),
				"min_replicas":     fmt.Sprintf("%d", *hpa.Spec.MinReplicas),
			},
			Value:     float64(hpa.Status.DesiredReplicas - hpa.Status.CurrentReplicas),
			Timestamp: time.Now(),
		})
	}
	return signals, nil
}

// Compile-time interface satisfaction check.
var _ Collector = (*KubernetesCollector)(nil)
