package config

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

// InitViper sets up Viper with config file search paths, defaults, and env bindings.
// If configFile is non-empty, it is used as the explicit config file path.
// A missing config file is not an error; a malformed one is.
func InitViper(configFile string) error {
	if configFile != "" {
		viper.SetConfigFile(configFile)
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")

		// XDG_CONFIG_HOME / default ~/.config
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			viper.AddConfigPath(filepath.Join(xdg, "kubectl-diagnose"))
		}
		if home, err := os.UserHomeDir(); err == nil {
			viper.AddConfigPath(filepath.Join(home, ".config", "kubectl-diagnose"))
			viper.AddConfigPath(filepath.Join(home, ".kube"))
		}

		// For the ~/.kube path, the file is named "diagnose.yaml"
		// Viper will search for "config.yaml" in the first paths and "config.yaml" in ~/.kube too,
		// but we also want ~/.kube/diagnose.yaml — add it as a second SetConfigName isn't possible,
		// so we handle it by also trying diagnose.yaml below.
	}

	// Defaults matching DefaultConfig()
	viper.SetDefault("namespace", "default")
	viper.SetDefault("output", "text")
	viper.SetDefault("time-window", "15m")
	viper.SetDefault("verbose", false)
	viper.SetDefault("explain", false)
	viper.SetDefault("llm-provider", "anthropic")
	viper.SetDefault("no-port-forward", false)

	// Threshold defaults
	viper.SetDefault("thresholds.cpu-throttle-ratio", DefaultCPUThrottleRatio)
	viper.SetDefault("thresholds.memory-usage-ratio", DefaultMemoryUsageRatio)
	viper.SetDefault("thresholds.hpa-scaling-delay", DefaultHPAScalingDelay.String())
	viper.SetDefault("thresholds.node-cpu-utilization", DefaultNodeCPUUtilization)
	viper.SetDefault("thresholds.cold-start-threshold", DefaultColdStartThreshold.String())
	viper.SetDefault("thresholds.crash-loop-restart-threshold", DefaultCrashLoopRestartThreshold)
	viper.SetDefault("thresholds.scheduling-pending-threshold", DefaultSchedulingPendingThreshold.String())
	viper.SetDefault("thresholds.health-check-event-threshold", DefaultHealthCheckEventThreshold)

	// Env var bindings — explicit env var names because Viper doesn't
	// automatically convert hyphens to underscores for the prefix+key combo
	// when using SetEnvPrefix.
	viper.BindEnv("llm-api-key", "DIAGNOSE_LLM_API_KEY")
	viper.BindEnv("prometheus-url", "DIAGNOSE_PROMETHEUS_URL")
	viper.BindEnv("llm-provider", "DIAGNOSE_LLM_PROVIDER")
	viper.BindEnv("llm-model", "DIAGNOSE_LLM_MODEL")
	viper.BindEnv("llm-base-url", "DIAGNOSE_LLM_BASE_URL")

	err := viper.ReadInConfig()
	if err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			// No config file found — that's fine, we'll use defaults + env + flags
			return tryAlternateConfigFile()
		}
		return err
	}
	return nil
}

// tryAlternateConfigFile tries ~/.kube/diagnose.yaml as a fallback config path.
func tryAlternateConfigFile() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	alt := filepath.Join(home, ".kube", "diagnose.yaml")
	if _, err := os.Stat(alt); err != nil {
		return nil // file doesn't exist, not an error
	}
	viper.SetConfigFile(alt)
	err = viper.ReadInConfig()
	if err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	return nil
}

// ConfigFromViper reads all Viper values into a Config struct.
// This should be called after InitViper.
func ConfigFromViper() *Config {
	cfg := DefaultConfig()

	cfg.Kubeconfig = viper.GetString("kubeconfig")
	cfg.Context = viper.GetString("context")
	cfg.Namespace = viper.GetString("namespace")
	cfg.OutputFormat = viper.GetString("output")
	cfg.PrometheusURL = viper.GetString("prometheus-url")
	cfg.Verbose = viper.GetBool("verbose")
	cfg.Explain = viper.GetBool("explain")
	cfg.LLMProvider = viper.GetString("llm-provider")
	cfg.LLMAPIKey = viper.GetString("llm-api-key")
	cfg.LLMModel = viper.GetString("llm-model")
	cfg.LLMBaseURL = viper.GetString("llm-base-url")
	cfg.NoPortForward = viper.GetBool("no-port-forward")

	if tw := viper.GetString("time-window"); tw != "" {
		if d, err := time.ParseDuration(tw); err == nil {
			cfg.TimeWindow = d
		}
	}

	// Thresholds
	if v := viper.GetFloat64("thresholds.cpu-throttle-ratio"); v > 0 {
		cfg.CPUThrottleRatio = v
	}
	if v := viper.GetFloat64("thresholds.memory-usage-ratio"); v > 0 {
		cfg.MemoryUsageRatio = v
	}
	if v := viper.GetString("thresholds.hpa-scaling-delay"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.HPAScalingDelay = d
		}
	}
	if v := viper.GetFloat64("thresholds.node-cpu-utilization"); v > 0 {
		cfg.NodeCPUUtilization = v
	}
	if v := viper.GetString("thresholds.cold-start-threshold"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.ColdStartThreshold = d
		}
	}
	if v := viper.GetInt("thresholds.crash-loop-restart-threshold"); v > 0 {
		cfg.CrashLoopRestartThreshold = v
	}
	if v := viper.GetString("thresholds.scheduling-pending-threshold"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.SchedulingPendingThreshold = d
		}
	}
	if v := viper.GetInt("thresholds.health-check-event-threshold"); v > 0 {
		cfg.HealthCheckEventThreshold = v
	}

	return cfg
}
