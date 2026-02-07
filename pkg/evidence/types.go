package evidence

import (
	"sync"
	"time"
)

// SignalType classifies the origin of a signal.
type SignalType string

const (
	SignalTypeMetric SignalType = "metric"
	SignalTypeEvent  SignalType = "event"
	SignalTypeStatus SignalType = "status"
)

// DataPoint represents a single time-series data point.
type DataPoint struct {
	Timestamp time.Time
	Value     float64
}

// Signal represents a collected piece of evidence.
type Signal struct {
	Name       string
	Type       SignalType
	Source     string
	Labels     map[string]string
	Value      float64
	Timestamp  time.Time
	DataPoints []DataPoint
}

// Target identifies the Kubernetes resource being diagnosed.
type Target struct {
	Kind      string // "pod", "service"
	Name      string
	Namespace string
	Node      string // resolved at collection time
}

// TimeWindow defines the analysis time range.
type TimeWindow struct {
	Start time.Time
	End   time.Time
}

// Duration returns the window duration.
func (tw TimeWindow) Duration() time.Duration {
	return tw.End.Sub(tw.Start)
}

// Contains checks if a timestamp falls within the window.
func (tw TimeWindow) Contains(t time.Time) bool {
	return !t.Before(tw.Start) && !t.After(tw.End)
}

// EvidenceBag is a thread-safe container for collected signals.
type EvidenceBag struct {
	mu      sync.RWMutex
	signals []Signal
	target  Target
	window  TimeWindow
}

// NewEvidenceBag creates a new EvidenceBag for the given target and window.
func NewEvidenceBag(target Target, window TimeWindow) *EvidenceBag {
	return &EvidenceBag{
		target: target,
		window: window,
	}
}

// Add appends a signal to the bag.
func (b *EvidenceBag) Add(s Signal) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.signals = append(b.signals, s)
}

// AddAll appends multiple signals to the bag.
func (b *EvidenceBag) AddAll(signals []Signal) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.signals = append(b.signals, signals...)
}

// All returns all signals.
func (b *EvidenceBag) All() []Signal {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Signal, len(b.signals))
	copy(out, b.signals)
	return out
}

// ByType returns signals matching the given type.
func (b *EvidenceBag) ByType(t SignalType) []Signal {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var out []Signal
	for _, s := range b.signals {
		if s.Type == t {
			out = append(out, s)
		}
	}
	return out
}

// ByName returns signals matching the given name.
func (b *EvidenceBag) ByName(name string) []Signal {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var out []Signal
	for _, s := range b.signals {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}

// InWindow returns signals within the specified time window.
func (b *EvidenceBag) InWindow(window TimeWindow) []Signal {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var out []Signal
	for _, s := range b.signals {
		if window.Contains(s.Timestamp) {
			out = append(out, s)
		}
	}
	return out
}

// Target returns the diagnosis target.
func (b *EvidenceBag) Target() Target {
	return b.target
}

// Window returns the time window.
func (b *EvidenceBag) Window() TimeWindow {
	return b.window
}

// Len returns the number of signals.
func (b *EvidenceBag) Len() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.signals)
}
