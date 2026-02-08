package collector

import (
	"context"
	"testing"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

func TestKubernetesCollector_NameAndType(t *testing.T) {
	c := NewKubernetesCollector(fake.NewSimpleClientset())
	if c.Name() != "kubernetes" {
		t.Errorf("Name() = %q; want %q", c.Name(), "kubernetes")
	}
	if c.Type() != evidence.SignalTypeStatus {
		t.Errorf("Type() = %q; want %q", c.Type(), evidence.SignalTypeStatus)
	}
}

func TestKubernetesCollector_Available(t *testing.T) {
	c := NewKubernetesCollector(fake.NewSimpleClientset())
	if !c.Available(context.Background()) {
		t.Error("expected Available() = true with non-nil clientset")
	}

	c2 := NewKubernetesCollector(nil)
	if c2.Available(context.Background()) {
		t.Error("expected Available() = false with nil clientset")
	}
}

func TestKubernetesCollector_PodStatus(t *testing.T) {
	now := time.Now()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{
				{
					Name:         "app",
					Ready:        true,
					RestartCount: 3,
					State: corev1.ContainerState{
						Running: &corev1.ContainerStateRunning{
							StartedAt: metav1.NewTime(now.Add(-10 * time.Minute)),
						},
					},
					LastTerminationState: corev1.ContainerState{
						Terminated: &corev1.ContainerStateTerminated{
							Reason:   "OOMKilled",
							ExitCode: 137,
						},
					},
				},
			},
		},
	}

	clientset := fake.NewSimpleClientset(pod)
	c := NewKubernetesCollector(clientset)

	target := evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	// Should have: pod_phase + container_status + hpa_status (empty)
	var phaseFound, containerFound bool
	for _, s := range signals {
		switch s.Name {
		case "pod_phase":
			phaseFound = true
			if s.Labels["phase"] != "Running" {
				t.Errorf("pod phase = %q; want Running", s.Labels["phase"])
			}
		case "container_status":
			containerFound = true
			if s.Labels["container"] != "app" {
				t.Errorf("container = %q; want app", s.Labels["container"])
			}
			if s.Labels["last_termination_reason"] != "OOMKilled" {
				t.Errorf("expected OOMKilled termination reason, got %q", s.Labels["last_termination_reason"])
			}
			if s.Value != 3 {
				t.Errorf("restarts value = %f; want 3", s.Value)
			}
		}
	}

	if !phaseFound {
		t.Error("expected pod_phase signal")
	}
	if !containerFound {
		t.Error("expected container_status signal")
	}
}

func TestKubernetesCollector_Events(t *testing.T) {
	now := time.Now()
	events := &corev1.EventList{
		Items: []corev1.Event{
			{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-pod.event1",
					Namespace: "default",
				},
				InvolvedObject: corev1.ObjectReference{
					Name:      "test-pod",
					Namespace: "default",
				},
				Reason:        "OOMKilling",
				Message:       "Container killed due to OOM",
				Type:          "Warning",
				Count:         2,
				LastTimestamp: metav1.NewTime(now.Add(-5 * time.Minute)),
			},
			{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-pod.event2",
					Namespace: "default",
				},
				InvolvedObject: corev1.ObjectReference{
					Name:      "test-pod",
					Namespace: "default",
				},
				Reason:        "Pulled",
				Message:       "Successfully pulled image",
				Type:          "Normal",
				Count:         1,
				LastTimestamp: metav1.NewTime(now.Add(-30 * time.Minute)), // outside window
			},
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "test-pod", Namespace: "default"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}

	clientset := fake.NewSimpleClientset(pod, &events.Items[0], &events.Items[1])
	c := NewKubernetesCollector(clientset)

	target := evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	var eventCount int
	for _, s := range signals {
		if s.Name == "k8s_event" {
			eventCount++
			if s.Labels["reason"] != "OOMKilling" {
				t.Errorf("expected OOMKilling event, got %q", s.Labels["reason"])
			}
		}
	}

	if eventCount != 1 {
		t.Errorf("expected 1 event within window; got %d", eventCount)
	}
}

func TestKubernetesCollector_NodeConditions(t *testing.T) {
	now := time.Now()
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{
					Type:               corev1.NodeReady,
					Status:             corev1.ConditionTrue,
					LastTransitionTime: metav1.NewTime(now.Add(-1 * time.Hour)),
				},
				{
					Type:               corev1.NodeMemoryPressure,
					Status:             corev1.ConditionTrue,
					LastTransitionTime: metav1.NewTime(now.Add(-5 * time.Minute)),
					Reason:             "KubeletHasMemoryPressure",
					Message:            "memory pressure detected",
				},
			},
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "test-pod", Namespace: "default"},
		Spec:       corev1.PodSpec{NodeName: "node-1"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}

	clientset := fake.NewSimpleClientset(pod, node)
	c := NewKubernetesCollector(clientset)

	target := evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default", Node: "node-1"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	var memPressureFound bool
	for _, s := range signals {
		if s.Name == "node_memory_pressure" {
			memPressureFound = true
			if s.Value != 1.0 {
				t.Errorf("node_memory_pressure value = %f; want 1.0", s.Value)
			}
		}
	}
	if !memPressureFound {
		t.Error("expected node_memory_pressure signal")
	}
}

func TestKubernetesCollector_HPA(t *testing.T) {
	minReplicas := int32(2)
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "test-hpa", Namespace: "default"},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			MinReplicas: &minReplicas,
			MaxReplicas: 10,
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				Kind: "Deployment",
				Name: "test-deployment",
			},
		},
		Status: autoscalingv2.HorizontalPodAutoscalerStatus{
			CurrentReplicas: 3,
			DesiredReplicas: 5,
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "test-pod", Namespace: "default"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}

	clientset := fake.NewSimpleClientset(pod, hpa)
	c := NewKubernetesCollector(clientset)

	now := time.Now()
	target := evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	var hpaFound bool
	for _, s := range signals {
		if s.Name == "hpa_status" {
			hpaFound = true
			if s.Labels["hpa_name"] != "test-hpa" {
				t.Errorf("hpa_name = %q; want test-hpa", s.Labels["hpa_name"])
			}
			if s.Value != 2 { // desired(5) - current(3)
				t.Errorf("hpa scaling gap = %f; want 2", s.Value)
			}
		}
	}
	if !hpaFound {
		t.Error("expected hpa_status signal")
	}
}

func TestKubernetesCollector_PodConditions(t *testing.T) {
	now := time.Now()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pending-pod",
			Namespace: "default",
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			Conditions: []corev1.PodCondition{
				{
					Type:               corev1.PodScheduled,
					Status:             corev1.ConditionFalse,
					Reason:             "Unschedulable",
					Message:            "0/3 nodes are available: insufficient cpu",
					LastTransitionTime: metav1.NewTime(now.Add(-2 * time.Minute)),
				},
				{
					Type:               corev1.PodInitialized,
					Status:             corev1.ConditionFalse,
					LastTransitionTime: metav1.NewTime(now.Add(-2 * time.Minute)),
				},
			},
		},
	}

	clientset := fake.NewSimpleClientset(pod)
	c := NewKubernetesCollector(clientset)

	target := evidence.Target{Kind: "pod", Name: "pending-pod", Namespace: "default"}
	window := evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}

	var conditionCount int
	var scheduledFound bool
	for _, s := range signals {
		if s.Name == "pod_condition" {
			conditionCount++
			if s.Labels["condition"] == "PodScheduled" && s.Labels["status"] == "False" {
				scheduledFound = true
				if s.Labels["reason"] != "Unschedulable" {
					t.Errorf("expected reason Unschedulable, got %q", s.Labels["reason"])
				}
			}
		}
	}

	if conditionCount != 2 {
		t.Errorf("expected 2 pod_condition signals; got %d", conditionCount)
	}
	if !scheduledFound {
		t.Error("expected PodScheduled=False condition signal")
	}
}

func TestKubernetesCollector_InterfaceSatisfaction(t *testing.T) {
	var _ Collector = (*KubernetesCollector)(nil)
}

func int64Ptr(v int64) *int64 { return &v }

func newResourceList(cpu, memory string) corev1.ResourceList {
	rl := corev1.ResourceList{}
	if cpu != "" {
		rl[corev1.ResourceCPU] = resource.MustParse(cpu)
	}
	if memory != "" {
		rl[corev1.ResourceMemory] = resource.MustParse(memory)
	}
	return rl
}
