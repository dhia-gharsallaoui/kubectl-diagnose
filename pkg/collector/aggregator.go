package collector

import (
	"context"
	"fmt"
	"sync"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// Aggregator runs multiple collectors concurrently and merges their results
// into a single EvidenceBag. It handles partial failures gracefully: if one
// collector fails, the remaining results are still returned.
type Aggregator struct {
	collectors []Collector
}

// NewAggregator creates an Aggregator from the given collectors.
func NewAggregator(collectors ...Collector) *Aggregator {
	return &Aggregator{collectors: collectors}
}

// CollectAll runs all collectors concurrently, merging results into a new
// EvidenceBag. Collector errors are recorded in the returned error slice
// but do not abort the overall collection.
func (a *Aggregator) CollectAll(
	ctx context.Context,
	target evidence.Target,
	window evidence.TimeWindow,
) (*evidence.EvidenceBag, []string) {
	bag := evidence.NewEvidenceBag(target, window)
	var (
		mu     sync.Mutex
		errors []string
	)

	var wg sync.WaitGroup
	for _, c := range a.collectors {
		if !c.Available(ctx) {
			mu.Lock()
			errors = append(errors, fmt.Sprintf("collector %q not available, skipping", c.Name()))
			mu.Unlock()
			continue
		}

		wg.Add(1)
		go func(col Collector) {
			defer wg.Done()

			signals, err := col.Collect(ctx, target, window)
			if err != nil {
				mu.Lock()
				errors = append(errors, fmt.Sprintf("collector %q: %v", col.Name(), err))
				mu.Unlock()
				return
			}

			bag.AddAll(signals)
		}(c)
	}

	wg.Wait()
	return bag, errors
}
