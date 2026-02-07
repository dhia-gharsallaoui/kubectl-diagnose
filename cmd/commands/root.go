package commands

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/config"
)

var (
	configFile    string
	kubeconfig    string
	kubeContext   string
	namespace     string
	outputFormat  string
	prometheusURL string
	timeWindow    string
	verbose       bool
	enableExplain bool
	llmProvider   string
	llmAPIKey     string
	llmModel      string
	llmBaseURL    string
	noPortForward bool
)

var rootCmd = &cobra.Command{
	Use:   "kubectl-diagnose",
	Short: "Kubernetes root-cause analysis engine",
	Long: `kubectl-diagnose automates hypothesis-based root-cause analysis
for Kubernetes workloads using metrics, logs, and events correlation.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return config.InitViper(configFile)
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", "path to config file")
	rootCmd.PersistentFlags().StringVar(&kubeconfig, "kubeconfig", "", "path to kubeconfig file")
	rootCmd.PersistentFlags().StringVar(&kubeContext, "context", "", "kubernetes context to use")
	rootCmd.PersistentFlags().StringVarP(&namespace, "namespace", "n", "default", "kubernetes namespace")
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "text", "output format (text|json)")
	rootCmd.PersistentFlags().StringVar(&prometheusURL, "prometheus-url", "", "Prometheus server URL")
	rootCmd.PersistentFlags().StringVar(&timeWindow, "time-window", "15m", "time window for analysis")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&enableExplain, "explain", false, "add AI-enhanced explanation")
	rootCmd.PersistentFlags().StringVar(&llmProvider, "llm-provider", "anthropic", "LLM provider (anthropic|openai)")
	rootCmd.PersistentFlags().StringVar(&llmAPIKey, "llm-api-key", "", "LLM API key (or set DIAGNOSE_LLM_API_KEY)")
	rootCmd.PersistentFlags().StringVar(&llmModel, "llm-model", "", "LLM model name")
	rootCmd.PersistentFlags().StringVar(&llmBaseURL, "llm-base-url", "", "LLM base URL (for OpenAI-compatible endpoints like OpenRouter)")
	rootCmd.PersistentFlags().BoolVar(&noPortForward, "no-port-forward", false, "disable automatic port-forwarding for in-cluster URLs")
}

func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}
