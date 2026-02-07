package evidence

import (
	"testing"
	"time"
)

func TestPrecedes(t *testing.T) {
	now := time.Now()
	a := Signal{Name: "cause", Timestamp: now}
	b := Signal{Name: "effect", Timestamp: now.Add(30 * time.Second)}

	if !Precedes(a, b, time.Minute) {
		t.Error("expected a to precede b within 1m")
	}
	if Precedes(b, a, time.Minute) {
		t.Error("expected b NOT to precede a")
	}
	if Precedes(a, b, 10*time.Second) {
		t.Error("expected a NOT to precede b within 10s (gap is 30s)")
	}
}

func TestWithinWindow(t *testing.T) {
	now := time.Now()
	a := Signal{Timestamp: now}
	b := Signal{Timestamp: now.Add(45 * time.Second)}

	if !WithinWindow(a, b, time.Minute) {
		t.Error("expected signals within 1m window")
	}
	if !WithinWindow(b, a, time.Minute) {
		t.Error("expected symmetric result")
	}
	if WithinWindow(a, b, 10*time.Second) {
		t.Error("expected signals NOT within 10s window")
	}
}

func TestTemporalDecay(t *testing.T) {
	now := time.Now()
	halfLife := 5 * time.Minute

	same := Signal{Timestamp: now}
	if d := TemporalDecay(same, same, halfLife); d != 1.0 {
		t.Errorf("same timestamp: expected 1.0, got %f", d)
	}

	a := Signal{Timestamp: now}
	b := Signal{Timestamp: now.Add(halfLife)}
	d := TemporalDecay(a, b, halfLife)
	if d < 0.49 || d > 0.51 {
		t.Errorf("one half-life apart: expected ~0.5, got %f", d)
	}

	c := Signal{Timestamp: now.Add(10 * halfLife)}
	d2 := TemporalDecay(a, c, halfLife)
	if d2 > 0.01 {
		t.Errorf("ten half-lives apart: expected ~0.0, got %f", d2)
	}

	if d3 := TemporalDecay(a, b, 0); d3 != 0 {
		t.Errorf("zero half-life: expected 0.0, got %f", d3)
	}
}

func TestCorrelateTimeSeries(t *testing.T) {
	now := time.Now()

	cause := []DataPoint{
		{Timestamp: now, Value: 0.8},
		{Timestamp: now.Add(time.Minute), Value: 0.9},
		{Timestamp: now.Add(2 * time.Minute), Value: 0.3},
	}
	effect := []DataPoint{
		{Timestamp: now.Add(30 * time.Second), Value: 500},
		{Timestamp: now.Add(90 * time.Second), Value: 600},
		{Timestamp: now.Add(150 * time.Second), Value: 100},
	}

	windows := CorrelateTimeSeries(cause, effect, 0.7, 400, 2*time.Minute)
	if len(windows) == 0 {
		t.Fatal("expected at least one correlated window")
	}

	// cause[0]=0.8 at t=0 should correlate with effect[0]=500 at t=30s and effect[1]=600 at t=90s
	// cause[1]=0.9 at t=60s should correlate with effect[1]=600 at t=90s
	// cause[2]=0.3 is below threshold
	if len(windows) != 3 {
		t.Errorf("expected 3 correlated windows, got %d", len(windows))
	}
}

func TestEvidenceBag(t *testing.T) {
	now := time.Now()
	target := Target{Kind: "pod", Name: "test-pod", Namespace: "default"}
	window := TimeWindow{Start: now.Add(-15 * time.Minute), End: now}
	bag := NewEvidenceBag(target, window)

	bag.Add(Signal{Name: "cpu_usage", Type: SignalTypeMetric, Timestamp: now.Add(-10 * time.Minute), Value: 0.8})
	bag.Add(Signal{Name: "oom_event", Type: SignalTypeEvent, Timestamp: now.Add(-5 * time.Minute)})
	bag.Add(Signal{Name: "pod_status", Type: SignalTypeStatus, Timestamp: now.Add(-1 * time.Minute)})

	if bag.Len() != 3 {
		t.Errorf("expected 3 signals, got %d", bag.Len())
	}

	metrics := bag.ByType(SignalTypeMetric)
	if len(metrics) != 1 {
		t.Errorf("expected 1 metric, got %d", len(metrics))
	}

	cpu := bag.ByName("cpu_usage")
	if len(cpu) != 1 || cpu[0].Value != 0.8 {
		t.Error("expected cpu_usage signal with value 0.8")
	}

	narrowWindow := TimeWindow{Start: now.Add(-6 * time.Minute), End: now.Add(-4 * time.Minute)}
	inWindow := bag.InWindow(narrowWindow)
	if len(inWindow) != 1 || inWindow[0].Name != "oom_event" {
		t.Error("expected only oom_event in narrow window")
	}
}
