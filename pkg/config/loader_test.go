package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func resetViper() {
	viper.Reset()
}

func TestInitViper_DefaultValues(t *testing.T) {
	resetViper()

	if err := InitViper(""); err != nil {
		t.Fatalf("InitViper: %v", err)
	}

	cfg := ConfigFromViper()

	if cfg.Namespace != "default" {
		t.Errorf("Namespace = %q, want %q", cfg.Namespace, "default")
	}
	if cfg.OutputFormat != "text" {
		t.Errorf("OutputFormat = %q, want %q", cfg.OutputFormat, "text")
	}
	if cfg.TimeWindow != 15*time.Minute {
		t.Errorf("TimeWindow = %v, want %v", cfg.TimeWindow, 15*time.Minute)
	}
	if cfg.LLMProvider != "anthropic" {
		t.Errorf("LLMProvider = %q, want %q", cfg.LLMProvider, "anthropic")
	}
	if cfg.Verbose {
		t.Error("Verbose should be false by default")
	}
	if cfg.CPUThrottleRatio != DefaultCPUThrottleRatio {
		t.Errorf("CPUThrottleRatio = %v, want %v", cfg.CPUThrottleRatio, DefaultCPUThrottleRatio)
	}
}

func TestInitViper_ConfigFile(t *testing.T) {
	resetViper()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	err := os.WriteFile(cfgFile, []byte(`
namespace: production
prometheus-url: http://prom:9090
time-window: 30m
verbose: true
explain: true
llm-provider: openai
llm-api-key: test-key-123
llm-model: gpt-4o
llm-base-url: https://openrouter.ai/api/v1
no-port-forward: true

thresholds:
  cpu-throttle-ratio: 0.80
  memory-usage-ratio: 0.85
  hpa-scaling-delay: 10m
  node-cpu-utilization: 0.95
  cold-start-threshold: 120s
  crash-loop-restart-threshold: 10
  scheduling-pending-threshold: 60s
  health-check-event-threshold: 5
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	if err := InitViper(cfgFile); err != nil {
		t.Fatalf("InitViper: %v", err)
	}

	cfg := ConfigFromViper()

	if cfg.Namespace != "production" {
		t.Errorf("Namespace = %q, want %q", cfg.Namespace, "production")
	}
	if cfg.PrometheusURL != "http://prom:9090" {
		t.Errorf("PrometheusURL = %q, want %q", cfg.PrometheusURL, "http://prom:9090")
	}
	if cfg.TimeWindow != 30*time.Minute {
		t.Errorf("TimeWindow = %v, want %v", cfg.TimeWindow, 30*time.Minute)
	}
	if !cfg.Verbose {
		t.Error("Verbose should be true")
	}
	if !cfg.Explain {
		t.Error("Explain should be true")
	}
	if cfg.LLMProvider != "openai" {
		t.Errorf("LLMProvider = %q, want %q", cfg.LLMProvider, "openai")
	}
	if cfg.LLMAPIKey != "test-key-123" {
		t.Errorf("LLMAPIKey = %q, want %q", cfg.LLMAPIKey, "test-key-123")
	}
	if cfg.LLMModel != "gpt-4o" {
		t.Errorf("LLMModel = %q, want %q", cfg.LLMModel, "gpt-4o")
	}
	if cfg.LLMBaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("LLMBaseURL = %q, want %q", cfg.LLMBaseURL, "https://openrouter.ai/api/v1")
	}
	if !cfg.NoPortForward {
		t.Error("NoPortForward should be true")
	}
	if cfg.CPUThrottleRatio != 0.80 {
		t.Errorf("CPUThrottleRatio = %v, want 0.80", cfg.CPUThrottleRatio)
	}
	if cfg.MemoryUsageRatio != 0.85 {
		t.Errorf("MemoryUsageRatio = %v, want 0.85", cfg.MemoryUsageRatio)
	}
	if cfg.HPAScalingDelay != 10*time.Minute {
		t.Errorf("HPAScalingDelay = %v, want %v", cfg.HPAScalingDelay, 10*time.Minute)
	}
	if cfg.NodeCPUUtilization != 0.95 {
		t.Errorf("NodeCPUUtilization = %v, want 0.95", cfg.NodeCPUUtilization)
	}
	if cfg.ColdStartThreshold != 120*time.Second {
		t.Errorf("ColdStartThreshold = %v, want %v", cfg.ColdStartThreshold, 120*time.Second)
	}
	if cfg.CrashLoopRestartThreshold != 10 {
		t.Errorf("CrashLoopRestartThreshold = %v, want 10", cfg.CrashLoopRestartThreshold)
	}
	if cfg.SchedulingPendingThreshold != 60*time.Second {
		t.Errorf("SchedulingPendingThreshold = %v, want %v", cfg.SchedulingPendingThreshold, 60*time.Second)
	}
	if cfg.HealthCheckEventThreshold != 5 {
		t.Errorf("HealthCheckEventThreshold = %v, want 5", cfg.HealthCheckEventThreshold)
	}
}

func TestInitViper_EnvOverridesConfig(t *testing.T) {
	resetViper()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	err := os.WriteFile(cfgFile, []byte(`
llm-api-key: file-key
prometheus-url: http://file-prom:9090
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("DIAGNOSE_LLM_API_KEY", "env-key-override")
	t.Setenv("DIAGNOSE_PROMETHEUS_URL", "http://env-prom:9090")

	if err := InitViper(cfgFile); err != nil {
		t.Fatalf("InitViper: %v", err)
	}

	cfg := ConfigFromViper()

	if cfg.LLMAPIKey != "env-key-override" {
		t.Errorf("LLMAPIKey = %q, want %q (env should override file)", cfg.LLMAPIKey, "env-key-override")
	}
	if cfg.PrometheusURL != "http://env-prom:9090" {
		t.Errorf("PrometheusURL = %q, want %q (env should override file)", cfg.PrometheusURL, "http://env-prom:9090")
	}
}

func TestInitViper_MissingFileOK(t *testing.T) {
	resetViper()

	// No config file at all — should not error
	if err := InitViper(""); err != nil {
		t.Fatalf("InitViper should succeed with no config file: %v", err)
	}

	cfg := ConfigFromViper()
	if cfg.Namespace != "default" {
		t.Errorf("defaults should still apply: Namespace = %q", cfg.Namespace)
	}
}

func TestInitViper_BadFileErrors(t *testing.T) {
	resetViper()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	err := os.WriteFile(cfgFile, []byte(`{{{invalid yaml`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	if err := InitViper(cfgFile); err == nil {
		t.Fatal("InitViper should fail on malformed YAML")
	}
}

func TestInitViper_ExplicitMissingFileErrors(t *testing.T) {
	resetViper()

	err := InitViper("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("InitViper should fail when explicit config file doesn't exist")
	}
}

func TestInitViper_KubeDiagnoseYaml(t *testing.T) {
	resetViper()

	dir := t.TempDir()
	kubeDir := filepath.Join(dir, ".kube")
	if err := os.MkdirAll(kubeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(kubeDir, "diagnose.yaml")
	err := os.WriteFile(cfgFile, []byte(`
namespace: kube-config-ns
verbose: true
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	// Override HOME so Viper searches our temp dir
	t.Setenv("HOME", dir)

	if err := InitViper(""); err != nil {
		t.Fatalf("InitViper: %v", err)
	}

	cfg := ConfigFromViper()
	if cfg.Namespace != "kube-config-ns" {
		t.Errorf("Namespace = %q, want %q", cfg.Namespace, "kube-config-ns")
	}
	if !cfg.Verbose {
		t.Error("Verbose should be true from ~/.kube/diagnose.yaml")
	}
}
