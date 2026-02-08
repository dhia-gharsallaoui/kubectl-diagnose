package commands

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	promapi "github.com/prometheus/client_golang/api"
	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/collector"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/k8s"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/output"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

var serviceCmd = &cobra.Command{
	Use:   "service <name>",
	Short: "Diagnose a service",
	Long:  "Resolve service endpoints and diagnose backing pods",
	Args:  cobra.ExactArgs(1),
	RunE:  runServiceDiagnosis,
}

func init() {
	rootCmd.AddCommand(serviceCmd)
}

func runServiceDiagnosis(cmd *cobra.Command, args []string) error {
	serviceName := args[0]
	ctx := context.Background()

	cfg := buildConfig(cmd)

	now := time.Now()
	window := evidence.TimeWindow{Start: now.Add(-cfg.TimeWindow), End: now}

	k8sClient, err := k8s.NewClient(cfg.Kubeconfig, cfg.Context)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	// Resolve service endpoints to pods via EndpointSlice
	slices, err := k8sClient.Clientset.DiscoveryV1().EndpointSlices(cfg.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("kubernetes.io/service-name=%s", serviceName),
	})
	if err != nil {
		return fmt.Errorf("listing endpoint slices for service %s: %w", serviceName, err)
	}

	var podNames []string
	for _, slice := range slices.Items {
		for _, ep := range slice.Endpoints {
			if ep.TargetRef != nil && ep.TargetRef.Kind == "Pod" {
				podNames = append(podNames, ep.TargetRef.Name)
			}
		}
	}

	if len(podNames) == 0 {
		return fmt.Errorf("no pods found for service %s", serviceName)
	}

	fmt.Fprintf(os.Stderr, "Service %s has %d backing pods: %v\n", serviceName, len(podNames), podNames)

	// Build collectors once
	var collectors []collector.Collector
	collectors = append(collectors, collector.NewKubernetesCollector(k8sClient.Clientset))

	promURL, tunnel, promErr := k8s.ResolvePrometheusAccess(
		ctx, k8sClient.Clientset, k8sClient.RestConfig,
		cfg.PrometheusURL, cfg.NoPortForward, cfg.Verbose,
		os.Stderr,
	)
	if tunnel != nil {
		defer tunnel.Close()
	}
	if promErr == nil {
		client, err := promapi.NewClient(promapi.Config{Address: promURL})
		if err == nil {
			api := promv1.NewAPI(client)
			collectors = append(collectors, collector.NewPrometheusCollector(api, nil))
		}
	}

	registry := buildDefaultRegistry(cfg)
	agg := collector.NewAggregator(collectors...)
	engine := diagnosis.NewEngine(agg, registry, scoring.NewScorer())

	var formatter output.Formatter
	switch cfg.OutputFormat {
	case "json":
		formatter = output.NewJSONFormatter(true)
	default:
		formatter = output.NewTextFormatter()
	}

	// Diagnose each pod
	for _, podName := range podNames {
		pod, err := k8sClient.Clientset.CoreV1().Pods(cfg.Namespace).Get(ctx, podName, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not get pod %s: %v\n", podName, err)
			continue
		}

		target := evidence.Target{
			Kind:      "pod",
			Name:      podName,
			Namespace: cfg.Namespace,
			Node:      pod.Spec.NodeName,
		}

		req := diagnosis.DiagnosisRequest{Target: target, Window: window}
		result, err := engine.Diagnose(ctx, req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: diagnosis failed for pod %s: %v\n", podName, err)
			continue
		}

		if err := formatter.Format(os.Stdout, result); err != nil {
			return fmt.Errorf("formatting output: %w", err)
		}
	}

	return nil
}
