package evidence

import (
	"math"
	"time"
)

// Precedes checks if signal a occurs before signal b within the given max gap.
func Precedes(a, b Signal, maxGap time.Duration) bool {
	diff := b.Timestamp.Sub(a.Timestamp)
	return diff > 0 && diff <= maxGap
}

// WithinWindow checks if two signals occur within maxGap of each other,
// regardless of ordering.
func WithinWindow(a, b Signal, maxGap time.Duration) bool {
	diff := a.Timestamp.Sub(b.Timestamp)
	if diff < 0 {
		diff = -diff
	}
	return diff <= maxGap
}

// TemporalDecay returns a decay factor (0.0–1.0) based on how far apart two
// signals are in time. Signals at the same instant return 1.0; signals at
// halfLife apart return 0.5; signals beyond the window return 0.0.
func TemporalDecay(a, b Signal, halfLife time.Duration) float64 {
	if halfLife <= 0 {
		return 0
	}
	diff := math.Abs(float64(a.Timestamp.Sub(b.Timestamp)))
	hl := float64(halfLife)
	return math.Pow(0.5, diff/hl)
}

// CorrelateTimeSeries finds periods where both signal series exceed their
// respective thresholds within maxGap of each other.
func CorrelateTimeSeries(cause, effect []DataPoint, causeThreshold, effectThreshold float64, maxGap time.Duration) []TimeWindow {
	var windows []TimeWindow
	for _, c := range cause {
		if c.Value < causeThreshold {
			continue
		}
		for _, e := range effect {
			if e.Value < effectThreshold {
				continue
			}
			diff := e.Timestamp.Sub(c.Timestamp)
			if diff >= 0 && diff <= maxGap {
				windows = append(windows, TimeWindow{
					Start: c.Timestamp,
					End:   e.Timestamp,
				})
			}
		}
	}
	return windows
}
