package commands

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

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

	// Fetch crash logs if a crash-loop or health-check-failure hypothesis is primary/contributing
	if shouldFetchLogs(result) {
		result.PodLogs = fetchCrashLogs(ctx, k8sClient.Clientset, cfg.Namespace, podName)
		if cfg.Verbose {
			if result.PodLogs != nil {
				fmt.Fprintf(os.Stderr, "Collected pod logs: %d bytes (%d bytes matching error patterns)\n",
					len(result.PodLogs["recent_logs"]), len(result.PodLogs["error_logs"]))
			} else {
				fmt.Fprintf(os.Stderr, "No pod logs available for crash analysis\n")
			}
		}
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

// shouldFetchLogs returns true if any primary or contributing hypothesis is crash-loop or health-check-failure.
func shouldFetchLogs(result *diagnosis.DiagnosisResult) bool {
	for _, h := range result.Hypotheses {
		if h.Classification != scoring.ClassificationPrimary && h.Classification != scoring.ClassificationContributing {
			continue
		}
		if h.HypothesisID == "crash-loop" || h.HypothesisID == "health-check-failure" {
			return true
		}
	}
	return false
}

// fetchCrashLogs retrieves the last 100 lines of container logs for crash diagnosis.
// It tries the previous container first (for CrashLoopBackOff), falling back to the current container.
// This is best-effort — failures are silently ignored.
func fetchCrashLogs(ctx context.Context, clientset kubernetes.Interface, namespace, podName string) map[string]string {
	var tailLines int64 = 100

	// Try previous container first, fall back to current
	logs, err := readPodLogs(ctx, clientset, namespace, podName, &corev1.PodLogOptions{
		Previous:  true,
		TailLines: &tailLines,
	})
	if err != nil {
		logs, err = readPodLogs(ctx, clientset, namespace, podName, &corev1.PodLogOptions{
			TailLines: &tailLines,
		})
		if err != nil {
			return nil
		}
	}

	if logs == "" {
		return nil
	}

	result := map[string]string{"recent_logs": logs}

	// Filter for error-related lines
	var errorLines []string
	scanner := bufio.NewScanner(strings.NewReader(logs))
	for scanner.Scan() {
		line := scanner.Text()
		lower := strings.ToLower(line)
		if strings.Contains(lower, "error") || strings.Contains(lower, "panic") ||
			strings.Contains(lower, "fatal") || strings.Contains(lower, "exception") {
			errorLines = append(errorLines, line)
		}
	}
	if len(errorLines) > 0 {
		result["error_logs"] = strings.Join(errorLines, "\n")
	}

	return result
}

func readPodLogs(ctx context.Context, clientset kubernetes.Interface, namespace, podName string, opts *corev1.PodLogOptions) (string, error) {
	stream, err := clientset.CoreV1().Pods(namespace).GetLogs(podName, opts).Stream(ctx)
	if err != nil {
		return "", err
	}
	defer stream.Close()

	data, err := io.ReadAll(stream)
	if err != nil {
		return "", err
	}
	return string(data), nil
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
