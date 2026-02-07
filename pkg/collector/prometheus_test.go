package collector

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// --------------------------------------------------------------------------
// Fake Prometheus v1 API
// --------------------------------------------------------------------------

// fakeAPI implements v1.API for testing. Only Query and QueryRange are used
// by the PrometheusCollector; every other method panics if called.
type fakeAPI struct {
	queryResult      model.Value
	queryRangeResult model.Value
	queryErr         error
	queryRangeErr    error
	queryCalled      int
	queryRangeCalled int
}

func (f *fakeAPI) Query(ctx context.Context, query string, ts time.Time, opts ...v1.Option) (model.Value, v1.Warnings, error) {
	f.queryCalled++
	return f.queryResult, nil, f.queryErr
}

func (f *fakeAPI) QueryRange(ctx context.Context, query string, r v1.Range, opts ...v1.Option) (model.Value, v1.Warnings, error) {
	f.queryRangeCalled++
	return f.queryRangeResult, nil, f.queryRangeErr
}

// Unused API methods — satisfy the interface.
func (f *fakeAPI) Alerts(ctx context.Context) (v1.AlertsResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) AlertManagers(ctx context.Context) (v1.AlertManagersResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) CleanTombstones(ctx context.Context) error {
	panic("not implemented")
}

func (f *fakeAPI) Config(ctx context.Context) (v1.ConfigResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) DeleteSeries(ctx context.Context, matches []string, startTime, endTime time.Time) error {
	panic("not implemented")
}

func (f *fakeAPI) Flags(ctx context.Context) (v1.FlagsResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) LabelNames(ctx context.Context, matches []string, startTime, endTime time.Time, opts ...v1.Option) ([]string, v1.Warnings, error) {
	panic("not implemented")
}

func (f *fakeAPI) LabelValues(ctx context.Context, label string, matches []string, startTime, endTime time.Time, opts ...v1.Option) (model.LabelValues, v1.Warnings, error) {
	panic("not implemented")
}

func (f *fakeAPI) Series(ctx context.Context, matches []string, startTime, endTime time.Time, opts ...v1.Option) ([]model.LabelSet, v1.Warnings, error) {
	panic("not implemented")
}

func (f *fakeAPI) Snapshot(ctx context.Context, skipHead bool) (v1.SnapshotResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) Rules(ctx context.Context) (v1.RulesResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) Targets(ctx context.Context) (v1.TargetsResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) TargetsMetadata(ctx context.Context, matchTarget, metric, limit string) ([]v1.MetricMetadata, error) {
	panic("not implemented")
}

func (f *fakeAPI) Metadata(ctx context.Context, metric, limit string) (map[string][]v1.Metadata, error) {
	panic("not implemented")
}

func (f *fakeAPI) TSDB(ctx context.Context, opts ...v1.Option) (v1.TSDBResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) WalReplay(ctx context.Context) (v1.WalReplayStatus, error) {
	panic("not implemented")
}

func (f *fakeAPI) QueryExemplars(ctx context.Context, query string, startTime, endTime time.Time) ([]v1.ExemplarQueryResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) Buildinfo(ctx context.Context) (v1.BuildinfoResult, error) {
	panic("not implemented")
}

func (f *fakeAPI) Runtimeinfo(ctx context.Context) (v1.RuntimeinfoResult, error) {
	panic("not implemented")
}

// --------------------------------------------------------------------------
// Tests
// --------------------------------------------------------------------------

func TestPrometheusCollector_NameAndType(t *testing.T) {
	c := NewPrometheusCollector(&fakeAPI{}, nil)
	if c.Name() != "prometheus" {
		t.Errorf("Name() = %q; want %q", c.Name(), "prometheus")
	}
	if c.Type() != evidence.SignalTypeMetric {
		t.Errorf("Type() = %q; want %q", c.Type(), evidence.SignalTypeMetric)
	}
}

func TestPrometheusCollector_Available(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"reachable", nil, true},
		{"unreachable", errors.New("connection refused"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fa := &fakeAPI{
				queryResult: model.Vector{},
				queryErr:    tt.err,
			}
			c := NewPrometheusCollector(fa, nil)
			got := c.Available(context.Background())
			if got != tt.want {
				t.Errorf("Available() = %v; want %v", got, tt.want)
			}
			if fa.queryCalled != 1 {
				t.Errorf("expected Query to be called once; got %d", fa.queryCalled)
			}
		})
	}
}

func TestPrometheusCollector_InterfaceSatisfaction(t *testing.T) {
	var _ Collector = (*PrometheusCollector)(nil)
}

func TestDefaultQueryTemplates_Count(t *testing.T) {
	templates := DefaultQueryTemplates()
	if len(templates) != 10 {
		t.Fatalf("expected 10 default query templates; got %d", len(templates))
	}
}

func TestQueryTemplate_Resolve(t *testing.T) {
	target := evidence.Target{
		Kind:      "pod",
		Name:      "my-pod-abc",
		Namespace: "prod",
		Node:      "node-01",
	}

	tests := []struct {
		name     string
		template string
		want     string
	}{
		{
			name:     "pod placeholder",
			template: `rate(container_cpu_usage_seconds_total{pod="{{.Pod}}"}[5m])`,
			want:     `rate(container_cpu_usage_seconds_total{pod="my-pod-abc"}[5m])`,
		},
		{
			name:     "namespace placeholder",
			template: `kube_horizontalpodautoscaler_status_current_replicas{namespace="{{.Namespace}}"}`,
			want:     `kube_horizontalpodautoscaler_status_current_replicas{namespace="prod"}`,
		},
		{
			name:     "node placeholder",
			template: `node_cpu_seconds_total{instance="{{.Node}}"}`,
			want:     `node_cpu_seconds_total{instance="node-01"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qt := QueryTemplate{Name: tt.name, Template: tt.template}
			got, err := qt.resolve(target)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("resolve() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestPrometheusCollector_Collect_Matrix(t *testing.T) {
	now := time.Now()
	matrix := model.Matrix{
		{
			Metric: model.Metric{
				model.MetricNameLabel: "container_cpu_usage_seconds_total",
				"pod":                 "my-pod",
				"namespace":           "default",
			},
			Values: []model.SamplePair{
				{Timestamp: model.TimeFromUnix(now.Add(-2 * time.Minute).Unix()), Value: 0.5},
				{Timestamp: model.TimeFromUnix(now.Add(-1 * time.Minute).Unix()), Value: 0.7},
				{Timestamp: model.TimeFromUnix(now.Unix()), Value: 0.9},
			},
		},
	}

	fa := &fakeAPI{
		queryRangeResult: matrix,
	}
	queries := []QueryTemplate{
		{Name: "cpu_usage_rate", Template: `rate(container_cpu_usage_seconds_total{pod="{{.Pod}}"}[5m])`},
	}
	c := NewPrometheusCollector(fa, queries)

	target := evidence.Target{
		Kind:      "pod",
		Name:      "my-pod",
		Namespace: "default",
		Node:      "node-1",
	}
	window := evidence.TimeWindow{
		Start: now.Add(-5 * time.Minute),
		End:   now,
	}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(signals) != 1 {
		t.Fatalf("expected 1 signal; got %d", len(signals))
	}

	sig := signals[0]
	if sig.Name != "cpu_usage_rate/container_cpu_usage_seconds_total" {
		t.Errorf("signal Name = %q; want %q", sig.Name, "cpu_usage_rate/container_cpu_usage_seconds_total")
	}
	if sig.Type != evidence.SignalTypeMetric {
		t.Errorf("signal Type = %q; want %q", sig.Type, evidence.SignalTypeMetric)
	}
	if sig.Source != "prometheus" {
		t.Errorf("signal Source = %q; want %q", sig.Source, "prometheus")
	}
	if sig.Value != 0.9 {
		t.Errorf("signal Value = %f; want %f", sig.Value, 0.9)
	}
	if len(sig.DataPoints) != 3 {
		t.Errorf("signal DataPoints length = %d; want 3", len(sig.DataPoints))
	}
	if sig.Labels["pod"] != "my-pod" {
		t.Errorf("signal Labels[pod] = %q; want %q", sig.Labels["pod"], "my-pod")
	}
}

func TestPrometheusCollector_Collect_Vector(t *testing.T) {
	now := time.Now()
	vector := model.Vector{
		{
			Metric: model.Metric{
				model.MetricNameLabel: "kube_pod_container_resource_requests",
				"pod":                 "my-pod",
				"resource":            "cpu",
			},
			Timestamp: model.TimeFromUnix(now.Unix()),
			Value:     0.25,
		},
	}

	fa := &fakeAPI{
		queryRangeResult: vector,
	}
	queries := []QueryTemplate{
		{Name: "cpu_requests", Template: `kube_pod_container_resource_requests{pod="{{.Pod}}",resource="cpu"}`},
	}
	c := NewPrometheusCollector(fa, queries)

	target := evidence.Target{
		Kind:      "pod",
		Name:      "my-pod",
		Namespace: "default",
		Node:      "node-1",
	}
	window := evidence.TimeWindow{
		Start: now.Add(-5 * time.Minute),
		End:   now,
	}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(signals) != 1 {
		t.Fatalf("expected 1 signal; got %d", len(signals))
	}

	sig := signals[0]
	if sig.Value != 0.25 {
		t.Errorf("signal Value = %f; want %f", sig.Value, 0.25)
	}
	if len(sig.DataPoints) != 0 {
		t.Errorf("signal DataPoints length = %d; want 0 for vector", len(sig.DataPoints))
	}
}

func TestPrometheusCollector_Collect_SkipsEmptySelectors(t *testing.T) {
	fa := &fakeAPI{
		queryRangeResult: model.Matrix{},
	}
	// Node-level query with empty node — should be skipped.
	queries := []QueryTemplate{
		{Name: "node_cpu_seconds", Template: `node_cpu_seconds_total{instance="{{.Node}}"}`},
	}
	c := NewPrometheusCollector(fa, queries)

	target := evidence.Target{
		Kind:      "pod",
		Name:      "my-pod",
		Namespace: "default",
		Node:      "", // empty node
	}
	window := evidence.TimeWindow{
		Start: time.Now().Add(-5 * time.Minute),
		End:   time.Now(),
	}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(signals) != 0 {
		t.Errorf("expected 0 signals for skipped query; got %d", len(signals))
	}
	if fa.queryRangeCalled != 0 {
		t.Errorf("expected QueryRange not to be called; called %d times", fa.queryRangeCalled)
	}
}

func TestPrometheusCollector_Collect_QueryError(t *testing.T) {
	fa := &fakeAPI{
		queryRangeErr: errors.New("query execution: timeout"),
	}
	queries := []QueryTemplate{
		{Name: "cpu_usage_rate", Template: `rate(container_cpu_usage_seconds_total{pod="{{.Pod}}"}[5m])`},
	}
	c := NewPrometheusCollector(fa, queries)

	target := evidence.Target{
		Kind:      "pod",
		Name:      "my-pod",
		Namespace: "default",
		Node:      "node-1",
	}
	window := evidence.TimeWindow{
		Start: time.Now().Add(-5 * time.Minute),
		End:   time.Now(),
	}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() should not return error on query failure; got %v", err)
	}
	// The error is recorded as a signal with an error label.
	if len(signals) != 1 {
		t.Fatalf("expected 1 error signal; got %d", len(signals))
	}
	if signals[0].Labels["error"] != "query execution: timeout" {
		t.Errorf("error label = %q; want %q", signals[0].Labels["error"], "query execution: timeout")
	}
}

func TestPrometheusCollector_Collect_NaNSkipped(t *testing.T) {
	now := time.Now()
	matrix := model.Matrix{
		{
			Metric: model.Metric{
				"pod": "my-pod",
			},
			Values: []model.SamplePair{
				{Timestamp: model.TimeFromUnix(now.Unix()), Value: model.SampleValue(math.NaN())},
			},
		},
	}

	fa := &fakeAPI{
		queryRangeResult: matrix,
	}
	queries := []QueryTemplate{
		{Name: "test_metric", Template: `test_metric{pod="{{.Pod}}"}`},
	}
	c := NewPrometheusCollector(fa, queries)

	target := evidence.Target{Name: "my-pod", Namespace: "default", Node: "node-1"}
	window := evidence.TimeWindow{Start: now.Add(-5 * time.Minute), End: now}

	signals, err := c.Collect(context.Background(), target, window)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	// NaN data points are dropped; with no valid points the stream yields
	// no signal.
	if len(signals) != 0 {
		t.Errorf("expected 0 signals for NaN-only series; got %d", len(signals))
	}
}

func TestComputeStep(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		want     time.Duration
	}{
		{"5m window", 5 * time.Minute, 15 * time.Second},
		{"15m window", 15 * time.Minute, 15 * time.Second},
		{"30m window", 30 * time.Minute, 30 * time.Second},
		{"1h window", 1 * time.Hour, 30 * time.Second},
		{"3h window", 3 * time.Hour, 1 * time.Minute},
		{"6h window", 6 * time.Hour, 1 * time.Minute},
		{"12h window", 12 * time.Hour, 5 * time.Minute},
		{"24h window", 24 * time.Hour, 5 * time.Minute},
		{"48h window", 48 * time.Hour, 15 * time.Minute},
	}

	now := time.Now()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := evidence.TimeWindow{Start: now.Add(-tt.duration), End: now}
			got := computeStep(window)
			if got != tt.want {
				t.Errorf("computeStep(%v) = %v; want %v", tt.duration, got, tt.want)
			}
		})
	}
}

func TestContainsEmptySelector(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{`rate(cpu{pod="my-pod"}[5m])`, false},
		{`rate(cpu{pod=""}[5m])`, true},
		{`node_cpu{instance=''}`, true},
		{`up`, false},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := containsEmptySelector(tt.query)
			if got != tt.want {
				t.Errorf("containsEmptySelector(%q) = %v; want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestSignalName(t *testing.T) {
	tests := []struct {
		name         string
		templateName string
		metric       model.Metric
		want         string
	}{
		{
			name:         "no __name__ label",
			templateName: "cpu_usage_rate",
			metric:       model.Metric{"pod": "x"},
			want:         "cpu_usage_rate",
		},
		{
			name:         "__name__ matches template",
			templateName: "cpu_usage_rate",
			metric:       model.Metric{model.MetricNameLabel: "cpu_usage_rate"},
			want:         "cpu_usage_rate",
		},
		{
			name:         "__name__ differs from template",
			templateName: "cpu_usage_rate",
			metric:       model.Metric{model.MetricNameLabel: "container_cpu_usage_seconds_total"},
			want:         "cpu_usage_rate/container_cpu_usage_seconds_total",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := signalName(tt.templateName, tt.metric)
			if got != tt.want {
				t.Errorf("signalName(%q, ...) = %q; want %q", tt.templateName, got, tt.want)
			}
		})
	}
}

func TestNewPrometheusCollector_DefaultQueries(t *testing.T) {
	c := NewPrometheusCollector(&fakeAPI{}, nil)
	if len(c.queries) != len(DefaultQueryTemplates()) {
		t.Errorf("expected default queries to be loaded; got %d queries", len(c.queries))
	}
}

func TestNewPrometheusCollector_CustomQueries(t *testing.T) {
	custom := []QueryTemplate{
		{Name: "custom", Template: `up{job="{{.Pod}}"}`},
	}
	c := NewPrometheusCollector(&fakeAPI{}, custom)
	if len(c.queries) != 1 {
		t.Errorf("expected 1 custom query; got %d", len(c.queries))
	}
}
