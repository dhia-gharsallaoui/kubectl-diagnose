package config

import "time"

// Config holds all CLI configuration.
type Config struct {
	Kubeconfig    string
	Context       string
	Namespace     string
	OutputFormat  string
	PrometheusURL string
	TimeWindow    time.Duration
	Verbose       bool

	// AI explanation
	Explain     bool
	LLMProvider string
	LLMAPIKey   string
	LLMModel    string
	LLMBaseURL  string

	// Port-forward
	NoPortForward bool

	// Thresholds
	CPUThrottleRatio   float64
	MemoryUsageRatio   float64
	HPAScalingDelay    time.Duration
	NodeCPUUtilization float64
	ColdStartThreshold time.Duration
	CauseSymptomMaxGap time.Duration

	// Pod failure thresholds
	CrashLoopRestartThreshold  int
	SchedulingPendingThreshold time.Duration
	HealthCheckEventThreshold  int
}

// DefaultConfig returns config with all default values.
func DefaultConfig() *Config {
	return &Config{
		Namespace:                  "default",
		OutputFormat:               "text",
		TimeWindow:                 DefaultTimeWindow,
		LLMProvider:                "anthropic",
		CPUThrottleRatio:           DefaultCPUThrottleRatio,
		MemoryUsageRatio:           DefaultMemoryUsageRatio,
		HPAScalingDelay:            DefaultHPAScalingDelay,
		NodeCPUUtilization:         DefaultNodeCPUUtilization,
		ColdStartThreshold:         DefaultColdStartThreshold,
		CauseSymptomMaxGap:         DefaultCauseSymptomMaxGap,
		CrashLoopRestartThreshold:  DefaultCrashLoopRestartThreshold,
		SchedulingPendingThreshold: DefaultSchedulingPendingThreshold,
		HealthCheckEventThreshold:  DefaultHealthCheckEventThreshold,
	}
}
