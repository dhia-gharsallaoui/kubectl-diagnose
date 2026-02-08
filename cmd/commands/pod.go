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
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/config"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
	explainpkg "github.com/dhia-gharsallaoui/kube-diagnose/pkg/explain"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/hypothesis"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/k8s"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/output"
	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/scoring"
)

var podCmd = &cobra.Command{
	Use:   "pod <name>",
	Short: "Diagnose a pod",
	Long:  "Run root-cause analysis on a Kubernetes pod",
	Args:  cobra.ExactArgs(1),
	RunE:  runPodDiagnosis,
}

func init() {
	rootCmd.AddCommand(podCmd)
}

func runPodDiagnosis(cmd *cobra.Command, args []string) error {
	podName := args[0]
	ctx := context.Background()

	cfg := buildConfig(cmd)

	now := time.Now()
	window := evidence.TimeWindow{Start: now.Add(-cfg.TimeWindow), End: now}

	// Connect to cluster
	k8sClient, err := k8s.NewClient(cfg.Kubeconfig, cfg.Context)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	target := evidence.Target{
		Kind:      "pod",
		Name:      podName,
		Namespace: cfg.Namespace,
	}

	// Resolve pod node
	pod, err := k8sClient.Clientset.CoreV1().Pods(cfg.Namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("getting pod %s: %w", podName, err)
	}
	target.Node = pod.Spec.NodeName

	if cfg.Verbose {
		fmt.Fprintf(os.Stderr, "Diagnosing pod %s/%s on node %s\n", cfg.Namespace, podName, target.Node)
	}

	// Build collectors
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
		if cfg.Verbose {
			fmt.Fprintf(os.Stderr, "Using Prometheus at %s\n", promURL)
		}
		client, err := promapi.NewClient(promapi.Config{Address: promURL})
		if err == nil {
			api := promv1.NewAPI(client)
			collectors = append(collectors, collector.NewPrometheusCollector(api, nil))
		}
	} else if cfg.Verbose {
		fmt.Fprintf(os.Stderr, "Prometheus not available: %v\n", promErr)
	}

	// Build hypothesis registry and engine
	registry := buildDefaultRegistry(cfg)
	agg := collector.NewAggregator(collectors...)
	engine := diagnosis.NewEngine(agg, registry, scoring.NewScorer())

	req := diagnosis.DiagnosisRequest{Target: target, Window: window}
	result, err := engine.Diagnose(ctx, req)
	if err != nil {
		return fmt.Errorf("diagnosis failed: %w", err)
	}

	// Format output
	var formatter output.Formatter
	switch cfg.OutputFormat {
	case "json":
		formatter = output.NewJSONFormatter(true)
	default:
		formatter = output.NewTextFormatter()
	}

	if err := formatter.Format(os.Stdout, result); err != nil {
		return fmt.Errorf("formatting output: %w", err)
	}

	// AI explanation
	if cfg.Explain {
		if err := runExplain(ctx, cfg, result); err != nil {
			fmt.Fprintf(os.Stderr, "AI explanation: %v\n", err)
		}
	}

	return nil
}

func runExplain(ctx context.Context, cfg *config.Config, result *diagnosis.DiagnosisResult) error {
	apiKey := cfg.LLMAPIKey
	if apiKey == "" {
		apiKey = os.Getenv("DIAGNOSE_LLM_API_KEY")
	}
	if apiKey == "" {
		return fmt.Errorf("--explain requires an API key (--llm-api-key or DIAGNOSE_LLM_API_KEY)")
	}

	explainer := explainpkg.NewProvider(cfg.LLMProvider, apiKey, cfg.LLMModel, cfg.LLMBaseURL)
	if explainer == nil {
		return fmt.Errorf("unknown LLM provider: %s", cfg.LLMProvider)
	}

	explanation, err := explainer.Explain(ctx, result)
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stdout, "\n=== AI Explanation ===\n%s\n", explanation)
	return nil
}

// buildConfig creates a Config by layering: Viper (config file + env + defaults) then CLI flag overrides.
// Only flags explicitly set by the user override Viper values.
func buildConfig(cmd *cobra.Command) *config.Config {
	cfg := config.ConfigFromViper()

	if cmd.Flags().Changed("kubeconfig") {
		cfg.Kubeconfig = kubeconfig
	}
	if cmd.Flags().Changed("context") {
		cfg.Context = kubeContext
	}
	if cmd.Flags().Changed("namespace") {
		cfg.Namespace = namespace
	}
	if cmd.Flags().Changed("output") {
		cfg.OutputFormat = outputFormat
	}
	if cmd.Flags().Changed("prometheus-url") {
		cfg.PrometheusURL = prometheusURL
	}
	if cmd.Flags().Changed("time-window") {
		if tw, err := time.ParseDuration(timeWindow); err == nil {
			cfg.TimeWindow = tw
		}
	}
	if cmd.Flags().Changed("verbose") {
		cfg.Verbose = verbose
	}
	if cmd.Flags().Changed("explain") {
		cfg.Explain = enableExplain
	}
	if cmd.Flags().Changed("llm-provider") {
		cfg.LLMProvider = llmProvider
	}
	if cmd.Flags().Changed("llm-api-key") {
		cfg.LLMAPIKey = llmAPIKey
	}
	if cmd.Flags().Changed("llm-model") {
		cfg.LLMModel = llmModel
	}
	if cmd.Flags().Changed("llm-base-url") {
		cfg.LLMBaseURL = llmBaseURL
	}
	if cmd.Flags().Changed("no-port-forward") {
		cfg.NoPortForward = noPortForward
	}

	return cfg
}

func buildDefaultRegistry(cfg *config.Config) *hypothesis.Registry {
	registry := hypothesis.NewRegistry()
	registry.Register(hypothesis.NewCPUThrottling(cfg.CPUThrottleRatio))
	registry.Register(hypothesis.NewMemoryPressure(cfg.MemoryUsageRatio))
	registry.Register(hypothesis.NewHPAScaling(cfg.HPAScalingDelay))
	registry.Register(hypothesis.NewNodeContention(cfg.NodeCPUUtilization))
	registry.Register(hypothesis.NewColdStart(cfg.ColdStartThreshold))
	registry.Register(hypothesis.NewCrashLoop(cfg.CrashLoopRestartThreshold))
	registry.Register(hypothesis.NewImagePullFailure())
	registry.Register(hypothesis.NewConfigError())
	registry.Register(hypothesis.NewSchedulingFailure(cfg.SchedulingPendingThreshold))
	registry.Register(hypothesis.NewHealthCheckFailure(cfg.HealthCheckEventThreshold))
	return registry
}
