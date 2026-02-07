package collector

import (
	"context"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// Collector gathers signals from a data source.
type Collector interface {
	Name() string
	Type() evidence.SignalType
	Collect(ctx context.Context, target evidence.Target, window evidence.TimeWindow) ([]evidence.Signal, error)
	Available(ctx context.Context) bool
}
