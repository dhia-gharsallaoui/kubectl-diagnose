package collector

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"text/template"
	"time"

	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/evidence"
)

// QueryTemplate defines a parameterised PromQL query.
// The Template field may contain {{.Pod}}, {{.Namespace}}, and {{.Node}}
// placeholders that are resolved against the diagnosis target before
// execution.
type QueryTemplate struct {
	Name     string
	Template string
}

// resolve replaces placeholders in the query template with actual target
// values and returns the final PromQL string.
func (qt QueryTemplate) resolve(target evidence.Target) (string, error) {
	tmpl, err := template.New(qt.Name).Parse(qt.Template)
	if err != nil {
		return "", fmt.Errorf("parse query template %q: %w", qt.Name, err)
	}

	data := struct {
		Pod       string
		Namespace string
		Node      string
	}{
		Pod:       target.Name,
		Namespace: target.Namespace,
		Node:      target.Node,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute query template %q: %w", qt.Name, err)
	}
	return buf.String(), nil
}

// DefaultQueryTemplates returns the predefined set of Prometheus queries used
// by the diagnostic hypotheses. Each query targets a specific failure
// hypothesis (CPU throttling, memory pressure, HPA scaling, node contention).
func DefaultQueryTemplates() []QueryTemplate {
	return []QueryTemplate{
		// CPU Throttling
		{
			Name:     "cpu_throttled_periods_rate",
			Template: `rate(container_cpu_cfs_throttled_periods_total{pod="{{.Pod}}"}[5m])`,
		},
		{
			Name:     "cpu_cfs_periods_rate",
			Template: `rate(container_cpu_cfs_periods_total{pod="{{.Pod}}"}[5m])`,
		},
		{
			Name:     "cpu_usage_rate",
			Template: `rate(container_cpu_usage_seconds_total{pod="{{.Pod}}"}[5m])`,
		},
		{
			Name:     "cpu_requests",
			Template: `kube_pod_container_resource_requests{pod="{{.Pod}}",resource="cpu"}`,
		},

		// Memory Pressure
		{
			Name:     "memory_working_set",
			Template: `container_memory_working_set_bytes{pod="{{.Pod}}"}`,
		},
		{
			Name:     "memory_limits",
			Template: `kube_pod_container_resource_limits{pod="{{.Pod}}",resource="memory"}`,
		},

		// HPA Scaling
		{
			Name:     "hpa_current_replicas",
			Template: `kube_horizontalpodautoscaler_status_current_replicas{namespace="{{.Namespace}}"}`,
		},
		{
			Name:     "hpa_desired_replicas",
			Template: `kube_horizontalpodautoscaler_status_desired_replicas{namespace="{{.Namespace}}"}`,
		},

		// Node Contention
		{
			Name:     "node_cpu_seconds",
			Template: `node_cpu_seconds_total{instance="{{.Node}}"}`,
		},
		{
			Name:     "node_throttled_pods",
			Template: `sum by (pod)(rate(container_cpu_cfs_throttled_periods_total{node="{{.Node}}"}[5m]))`,
		},
	}
}

// PrometheusCollector gathers metric signals from a Prometheus instance by
// executing predefined PromQL queries against the v1 HTTP API.
type PrometheusCollector struct {
	api     v1.API
	queries []QueryTemplate
}

// NewPrometheusCollector creates a PrometheusCollector that uses the given
// Prometheus v1 API client and query templates. If queries is nil the default
// set returned by DefaultQueryTemplates is used.
func NewPrometheusCollector(api v1.API, queries []QueryTemplate) *PrometheusCollector {
	if queries == nil {
		queries = DefaultQueryTemplates()
	}
	return &PrometheusCollector{
		api:     api,
		queries: queries,
	}
}

// Name returns the human-readable name of this collector.
func (c *PrometheusCollector) Name() string {
	return "prometheus"
}

// Type returns the signal type produced by this collector.
func (c *PrometheusCollector) Type() evidence.SignalType {
	return evidence.SignalTypeMetric
}

// Available reports whether the Prometheus endpoint is reachable by executing
// a trivial instant query. It returns false on any error.
func (c *PrometheusCollector) Available(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, _, err := c.api.Query(ctx, "up", time.Now())
	return err == nil
}

// Collect resolves every query template against the target, executes the
// resulting PromQL via a range query over the given time window, and converts
// the Prometheus model.Value results into evidence.Signal values.
func (c *PrometheusCollector) Collect(
	ctx context.Context,
	target evidence.Target,
	window evidence.TimeWindow,
) ([]evidence.Signal, error) {
	var signals []evidence.Signal

	step := computeStep(window)
	r := v1.Range{
		Start: window.Start,
		End:   window.End,
		Step:  step,
	}

	for _, qt := range c.queries {
		query, err := qt.resolve(target)
		if err != nil {
			return nil, fmt.Errorf("resolve query %q: %w", qt.Name, err)
		}

		// Skip queries whose placeholders resolved to empty values. For
		// example, node-level queries are irrelevant when no node is known.
		if containsEmptySelector(query) {
			continue
		}

		result, warnings, err := c.api.QueryRange(ctx, query, r)
		if err != nil {
			// Record the error as a signal so downstream hypotheses can
			// observe it rather than losing the information entirely.
			signals = append(signals, evidence.Signal{
				Name:      qt.Name,
				Type:      evidence.SignalTypeMetric,
				Source:    "prometheus",
				Labels:    map[string]string{"error": err.Error()},
				Timestamp: time.Now(),
			})
			continue
		}
		_ = warnings // Prometheus warnings are informational; not fatal.

		converted := convertValue(qt.Name, result)
		signals = append(signals, converted...)
	}

	return signals, nil
}

// computeStep derives a reasonable step duration for the range query based
// on the width of the time window. The goal is to produce at most ~250
// data points per series, keeping resolution high for short windows and
// manageable for long ones.
func computeStep(window evidence.TimeWindow) time.Duration {
	d := window.End.Sub(window.Start)
	switch {
	case d <= 15*time.Minute:
		return 15 * time.Second
	case d <= 1*time.Hour:
		return 30 * time.Second
	case d <= 6*time.Hour:
		return 1 * time.Minute
	case d <= 24*time.Hour:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// containsEmptySelector returns true when the query contains a label
// selector whose value was left empty after template resolution (e.g.
// pod="" or instance="").
func containsEmptySelector(query string) bool {
	return strings.Contains(query, `=""`) || strings.Contains(query, `=''`)
}

// convertValue dispatches on the concrete Prometheus result type and
// returns a slice of signals. Only matrix and vector types produce
// signals; scalar and string results are ignored as they do not carry
// the label/time-series information that the diagnostic engine requires.
func convertValue(name string, val model.Value) []evidence.Signal {
	switch v := val.(type) {
	case model.Matrix:
		return convertMatrix(name, v)
	case model.Vector:
		return convertVector(name, v)
	default:
		return nil
	}
}

// convertMatrix converts a Prometheus range-query matrix result into
// evidence signals. Each SampleStream (one per unique label-set) becomes
// a single Signal whose DataPoints carry the full time-series.
func convertMatrix(name string, matrix model.Matrix) []evidence.Signal {
	signals := make([]evidence.Signal, 0, len(matrix))
	for _, stream := range matrix {
		labels := metricToLabels(stream.Metric)
		dataPoints := make([]evidence.DataPoint, 0, len(stream.Values))

		for _, sp := range stream.Values {
			v := float64(sp.Value)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			dataPoints = append(dataPoints, evidence.DataPoint{
				Timestamp: sp.Timestamp.Time(),
				Value:     v,
			})
		}
		if len(dataPoints) == 0 {
			continue
		}

		// Use the last data point as the representative value/timestamp
		// for the signal.
		last := dataPoints[len(dataPoints)-1]

		signals = append(signals, evidence.Signal{
			Name:       signalName(name, stream.Metric),
			Type:       evidence.SignalTypeMetric,
			Source:     "prometheus",
			Labels:     labels,
			Value:      last.Value,
			Timestamp:  last.Timestamp,
			DataPoints: dataPoints,
		})
	}
	return signals
}

// convertVector converts an instant-query vector result into evidence
// signals. Each Sample becomes a single Signal with no DataPoints (the
// value is a scalar snapshot at one instant).
func convertVector(name string, vector model.Vector) []evidence.Signal {
	signals := make([]evidence.Signal, 0, len(vector))
	for _, sample := range vector {
		v := float64(sample.Value)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}

		signals = append(signals, evidence.Signal{
			Name:      signalName(name, sample.Metric),
			Type:      evidence.SignalTypeMetric,
			Source:    "prometheus",
			Labels:    metricToLabels(sample.Metric),
			Value:     v,
			Timestamp: sample.Timestamp.Time(),
		})
	}
	return signals
}

// metricToLabels converts a Prometheus model.Metric (which is a LabelSet)
// into a plain map[string]string suitable for an evidence.Signal.
func metricToLabels(m model.Metric) map[string]string {
	labels := make(map[string]string, len(m))
	for k, v := range m {
		labels[string(k)] = string(v)
	}
	return labels
}

// signalName returns a stable signal name derived from the query template
// name. When the metric carries a __name__ label that differs from the
// template name it is appended as a suffix so that signals originating
// from the same query but for different metric names remain
// distinguishable.
func signalName(templateName string, m model.Metric) string {
	metricName := string(m[model.MetricNameLabel])
	if metricName == "" || metricName == templateName {
		return templateName
	}
	return templateName + "/" + metricName
}

// Compile-time interface satisfaction check.
var _ Collector = (*PrometheusCollector)(nil)
