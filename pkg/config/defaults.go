package config

import "time"

const (
	DefaultTimeWindow         = 15 * time.Minute
	DefaultCPUThrottleRatio   = 0.70
	DefaultMemoryUsageRatio   = 0.90
	DefaultHPAScalingDelay    = 5 * time.Minute
	DefaultNodeCPUUtilization = 0.90
	DefaultColdStartThreshold = 60 * time.Second
	DefaultCauseSymptomMaxGap = 2 * time.Minute
)
