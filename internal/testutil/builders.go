package testutil

import (
	"time"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// EvidenceBagBuilder provides a fluent API for constructing test evidence bags.
type EvidenceBagBuilder struct {
	target  evidence.Target
	window  evidence.TimeWindow
	signals []evidence.Signal
}

// NewBagBuilder creates a builder with default target and window.
func NewBagBuilder() *EvidenceBagBuilder {
	now := time.Now()
	return &EvidenceBagBuilder{
		target: evidence.Target{Kind: "pod", Name: "test-pod", Namespace: "default"},
		window: evidence.TimeWindow{Start: now.Add(-15 * time.Minute), End: now},
	}
}

// WithTarget sets the diagnosis target.
func (b *EvidenceBagBuilder) WithTarget(kind, name, namespace string) *EvidenceBagBuilder {
	b.target = evidence.Target{Kind: kind, Name: name, Namespace: namespace}
	return b
}

// WithNode sets the node name.
func (b *EvidenceBagBuilder) WithNode(node string) *EvidenceBagBuilder {
	b.target.Node = node
	return b
}

// WithWindow sets the time window.
func (b *EvidenceBagBuilder) WithWindow(start, end time.Time) *EvidenceBagBuilder {
	b.window = evidence.TimeWindow{Start: start, End: end}
	return b
}

// AddMetric adds a metric signal.
func (b *EvidenceBagBuilder) AddMetric(name string, value float64) *EvidenceBagBuilder {
	b.signals = append(b.signals, evidence.Signal{
		Name:      name,
		Type:      evidence.SignalTypeMetric,
		Source:    "test",
		Value:     value,
		Timestamp: time.Now(),
	})
	return b
}

// AddMetricWithLabels adds a metric signal with labels.
func (b *EvidenceBagBuilder) AddMetricWithLabels(name string, value float64, labels map[string]string) *EvidenceBagBuilder {
	b.signals = append(b.signals, evidence.Signal{
		Name:      name,
		Type:      evidence.SignalTypeMetric,
		Source:    "test",
		Value:     value,
		Labels:    labels,
		Timestamp: time.Now(),
	})
	return b
}

// AddMetricWithDataPoints adds a metric with time series data.
func (b *EvidenceBagBuilder) AddMetricWithDataPoints(name string, dataPoints []evidence.DataPoint) *EvidenceBagBuilder {
	var lastValue float64
	var lastTS time.Time
	if len(dataPoints) > 0 {
		last := dataPoints[len(dataPoints)-1]
		lastValue = last.Value
		lastTS = last.Timestamp
	}
	b.signals = append(b.signals, evidence.Signal{
		Name:       name,
		Type:       evidence.SignalTypeMetric,
		Source:     "test",
		Value:      lastValue,
		Timestamp:  lastTS,
		DataPoints: dataPoints,
	})
	return b
}

// AddEvent adds an event signal.
func (b *EvidenceBagBuilder) AddEvent(reason, message, eventType string, count int, ts time.Time) *EvidenceBagBuilder {
	b.signals = append(b.signals, evidence.Signal{
		Name:   "k8s_event",
		Type:   evidence.SignalTypeEvent,
		Source: "test",
		Labels: map[string]string{
			"reason":  reason,
			"message": message,
			"type":    eventType,
			"count":   string(rune(count + '0')),
		},
		Value:     float64(count),
		Timestamp: ts,
	})
	return b
}

// AddStatus adds a status signal.
func (b *EvidenceBagBuilder) AddStatus(name string, labels map[string]string) *EvidenceBagBuilder {
	b.signals = append(b.signals, evidence.Signal{
		Name:      name,
		Type:      evidence.SignalTypeStatus,
		Source:    "test",
		Labels:    labels,
		Timestamp: time.Now(),
	})
	return b
}

// AddSignal adds a raw signal.
func (b *EvidenceBagBuilder) AddSignal(s evidence.Signal) *EvidenceBagBuilder {
	b.signals = append(b.signals, s)
	return b
}

// Build constructs the EvidenceBag.
func (b *EvidenceBagBuilder) Build() *evidence.EvidenceBag {
	bag := evidence.NewEvidenceBag(b.target, b.window)
	for _, s := range b.signals {
		bag.Add(s)
	}
	return bag
}
