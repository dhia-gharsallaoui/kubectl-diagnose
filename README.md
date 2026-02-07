# kubectl-diagnose

A kubectl plugin that automates hypothesis-based root-cause analysis for Kubernetes workloads. It correlates metrics from Prometheus, events and status from the Kubernetes API, and applies deterministic diagnostic rules to surface why a pod is slow, crashing, or misbehaving.

## How It Works

```
kubectl diagnose pod my-pod -n default
        │
        ▼
   ┌─────────────────────┐
   │  Collect Evidence    │  Prometheus metrics + K8s API (concurrent)
   └──────────┬──────────┘
              │
   ┌──────────▼──────────┐
   │ Evaluate Hypotheses  │  5 built-in root-cause hypotheses
   └──────────┬──────────┘
              │
   ┌──────────▼──────────┐
   │   Score & Rank       │  Primary / Contributing / Unlikely
   └──────────┬──────────┘
              │
   ┌──────────▼──────────┐
   │   Output Report      │  Terminal (colored) or JSON
   └──────────┬──────────┘
              │
   ┌──────────▼──────────┐
   │  AI Explanation      │  Optional: Claude or GPT summary
   └─────────────────────┘
```

The deterministic diagnosis always runs first. AI explanation is additive and opt-in via `--explain`.

## Installation

### From source

```bash
go install github.com/dhia-gharsallaoui/kube-diagnose/cmd/kubectl-diagnose@latest
```

### From release

Download the binary for your platform from the [Releases](https://github.com/dhia-gharsallaoui/kube-diagnose/releases) page, then place it in your `$PATH`.

Since the binary is named `kubectl-diagnose`, kubectl will discover it automatically:

```bash
kubectl diagnose pod my-pod -n default
```

## Usage

### Diagnose a pod

```bash
# Basic diagnosis using K8s API signals only
kubectl diagnose pod my-pod -n production

# With Prometheus metrics for deeper analysis
kubectl diagnose pod my-pod -n production --prometheus-url http://prometheus:9090

# JSON output for scripting
kubectl diagnose pod my-pod -n production -o json

# Custom time window
kubectl diagnose pod my-pod --time-window 30m

# With AI-enhanced explanation
kubectl diagnose pod my-pod --explain --llm-provider anthropic
```

### Diagnose a service

Resolves service endpoints and diagnoses each backing pod:

```bash
kubectl diagnose service my-service -n production
```

### Global flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--config` | | auto-discover | Path to config file |
| `--namespace` | `-n` | `default` | Kubernetes namespace |
| `--output` | `-o` | `text` | Output format (`text` or `json`) |
| `--prometheus-url` | | auto-discover | Prometheus server URL |
| `--time-window` | | `15m` | Analysis time window |
| `--kubeconfig` | | `~/.kube/config` | Path to kubeconfig |
| `--context` | | current | Kubernetes context |
| `--verbose` | `-v` | `false` | Verbose output |
| `--explain` | | `false` | Add AI explanation |
| `--llm-provider` | | `anthropic` | LLM provider (`anthropic` or `openai`) |
| `--llm-api-key` | | | API key (or `DIAGNOSE_LLM_API_KEY` env var) |
| `--llm-model` | | provider default | LLM model override |
| `--llm-base-url` | | | Custom LLM base URL (for OpenRouter, etc.) |
| `--no-port-forward` | | `false` | Disable automatic port-forwarding |

## Configuration File

Instead of passing flags every time, you can persist settings in a YAML config file. The tool searches these locations (in order):

1. `--config <path>` (explicit)
2. `$XDG_CONFIG_HOME/kubectl-diagnose/config.yaml`
3. `~/.config/kubectl-diagnose/config.yaml`
4. `~/.kube/diagnose.yaml`

**Priority**: CLI flags > environment variables > config file > defaults.

Example `~/.config/kubectl-diagnose/config.yaml`:

```yaml
namespace: production
prometheus-url: http://victoria-metrics-single-server.monitoring.svc:8428
time-window: 30m
verbose: true

explain: true
llm-provider: openai
llm-api-key: sk-or-v1-...
llm-model: google/gemini-2.0-flash-001
llm-base-url: https://openrouter.ai/api/v1

thresholds:
  cpu-throttle-ratio: 0.70
  memory-usage-ratio: 0.90
  hpa-scaling-delay: 5m
  node-cpu-utilization: 0.90
  cold-start-threshold: 60s
```

Supported environment variables: `DIAGNOSE_LLM_API_KEY`, `DIAGNOSE_PROMETHEUS_URL`, `DIAGNOSE_LLM_PROVIDER`, `DIAGNOSE_LLM_MODEL`, `DIAGNOSE_LLM_BASE_URL`.

## Auto Port-Forward

When running outside the cluster, in-cluster Prometheus URLs (e.g. `http://vm.monitoring.svc:8428`) can't be reached directly. The tool detects this automatically and sets up a `kubectl port-forward` tunnel to a pod backing the service.

This happens transparently — no manual port-forwarding needed. The tunnel is torn down when the diagnosis completes.

To disable this behavior:

```bash
kubectl diagnose pod my-pod --no-port-forward
```

## Diagnostic Hypotheses

| Hypothesis | What it detects | Key signals |
|---|---|---|
| **CPU Throttling** | CFS throttling causing latency | Throttle ratio, CPU usage vs request, temporal correlation |
| **Memory Pressure** | OOMKill risk, memory exhaustion | Working set/limit ratio, OOMKilled events, node memory pressure |
| **HPA Scaling Delay** | Autoscaler lag during load spikes | Current vs desired replicas, scale-up events |
| **Node Contention** | Noisy neighbors, overloaded nodes | Node CPU utilization, multiple throttled pods, node conditions |
| **Cold Start** | Rollout/restart performance impact | Container start time, restart count, scheduling events |

Each hypothesis returns a score (0.0-1.0) and is classified as:
- **Primary** (>= 0.7): Most likely root cause
- **Contributing** (0.3-0.7): Aggravating factor
- **Unlikely** (< 0.3): Ruled out or insufficient evidence

## Prometheus Auto-Discovery

If `--prometheus-url` is not set, the tool attempts to find Prometheus automatically:

1. Well-known service names (`prometheus-server` in `monitoring` namespace, etc.)
2. Services with `prometheus.io/scrape: "true"` annotation

## AI Explanation

The `--explain` flag sends the structured diagnosis to an LLM for a natural-language summary. The deterministic analysis always runs first — AI only adds interpretation.

Supported providers:
- **Anthropic** (Claude) — uses the [official Go SDK](https://github.com/anthropics/anthropic-sdk-go)
- **OpenAI** (GPT) — uses the [official Go SDK](https://github.com/openai/openai-go). Also compatible with Ollama and other OpenAI-compatible endpoints via `OPENAI_BASE_URL`.

Set your API key:

```bash
export DIAGNOSE_LLM_API_KEY=sk-...
kubectl diagnose pod my-pod --explain --llm-provider openai
```

## Example Output

```
=== Diagnosis Report ===
Target:     pod/web-abc (namespace: production)
Window:     14:30:00 to 14:45:00 (15m0s)
Signals:    23 collected
Duration:   1.2s

PRIMARY CAUSES:
  [1] cpu-throttling (score: 85%, confidence: high)
      CPU throttle ratio: 85%.
        [CRITICAL] CPU throttle ratio is 85.0% (threshold: 70%)
        [warning] CPU usage is 3.6x the request (0.900 vs 0.250 cores)
      Remediations:
        -> Increase CPU limits to reduce throttling
           $ kubectl set resources deployment/<name> -n production --limits=cpu=<value>
        -> Consider increasing CPU request from 0.250 to 0.375 cores

CONTRIBUTING FACTORS:
  [2] memory-pressure (score: 45%, confidence: medium)
      Memory at 78% of limit.

UNLIKELY:
  [3] hpa-scaling (score: 10%)
  [4] node-contention (score: 5%)
  [5] cold-start (score: 0%)
---
```

## Development

### Prerequisites

- Go 1.25+
- Access to a Kubernetes cluster (for integration testing)
- Prometheus (optional, for metric-based analysis)

### Build

```bash
make build
```

### Test

```bash
make test
```

### Project structure

```
cmd/
  kubectl-diagnose/     Entry point
  commands/             Cobra CLI commands (pod, service, version)
pkg/
  evidence/             Signal, EvidenceBag, temporal correlation
  hypothesis/           Hypothesis interface + 5 implementations
  collector/            Prometheus + Kubernetes API collectors
  scoring/              Score normalization and classification
  diagnosis/            Engine orchestrating the full pipeline
  output/               Text (colored) and JSON formatters
  explain/              AI explanation (Anthropic + OpenAI SDKs)
  k8s/                  Kubernetes client wrapper + Prometheus discovery
  config/               Configuration and default thresholds
internal/testutil/      Test builders, mocks, fixtures
```

## Configuration Defaults

| Setting | Default |
|---|---|
| Time window | 15m |
| CPU throttle ratio threshold | 0.70 |
| Memory usage ratio threshold | 0.90 |
| HPA scaling delay threshold | 5m |
| Node CPU utilization threshold | 0.90 |
| Cold start threshold | 60s |

## License

MIT
