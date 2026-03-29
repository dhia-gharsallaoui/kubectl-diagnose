# kubectl-diagnose

## Project Overview

A kubectl plugin (`kubectl-diagnose`) for automated hypothesis-based root-cause analysis of Kubernetes workloads. It collects evidence from Prometheus metrics and the Kubernetes API, evaluates 10 diagnostic hypotheses (5 performance + 5 failure), scores them, and optionally adds AI-powered explanations.

## Build & Test

```bash
make build                    # or: go build ./cmd/kubectl-diagnose
make test                     # or: go test -race ./...
go run ./cmd/kubectl-diagnose # run directly
```

## Architecture

```
cmd/
  kubectl-diagnose/           Entry point (main.go)
  commands/                   Cobra CLI commands (root, pod, service, version)
pkg/
  evidence/                   Signal, EvidenceBag, TimeWindow, temporal correlation
  hypothesis/                 Hypothesis interface + 10 implementations (5 performance + 5 failure)
  collector/                  Prometheus + Kubernetes API collectors (behind Collector interface)
  scoring/                    Score normalization and classification (Primary/Contributing/Unlikely)
  diagnosis/                  Engine orchestrating collect → evaluate → score pipeline
  output/                     Text (colored) and JSON formatters
  explain/                    AI explanation layer (Anthropic SDK + OpenAI SDK)
  k8s/                        Kubernetes client wrapper, Prometheus discovery, auto port-forward
  config/                     Config struct, defaults, Viper-based config file loader
internal/testutil/            Test builders, mocks, fixtures
```

## Key Patterns

- **Config layering**: CLI flags > env vars > config file > defaults. Viper handles file + env; `buildConfig(cmd)` in pod.go uses `cmd.Flags().Changed()` to only override from flags explicitly set by the user (avoids Cobra default values stomping config file).
- **Hypothesis interface**: Each hypothesis (`pkg/hypothesis/`) implements `Evaluate(bag, target, window)` returning signals, score, remediations. Registry holds all hypotheses.
- **Collector interface**: `Collect(ctx, target, window) -> []Signal`. Aggregator fans out to all collectors concurrently.
- **Auto port-forward**: `k8s.ResolvePrometheusAccess()` detects in-cluster URLs (`*.svc`), checks `IsInCluster()`, and sets up SPDY port-forward tunnel transparently.
- **AI providers**: `explain.NewProvider()` factory returns Anthropic or OpenAI explainer. OpenAI provider supports custom base URLs (OpenRouter, Ollama, etc.).

## Config File

Located at `~/.config/kubectl-diagnose/config.yaml` (or `--config <path>`). User's live config is at `/home/dhia/.config/kubectl-diagnose/config.yaml` with OpenRouter/Gemini settings and VictoriaMetrics URL.

## Testing Notes

- Unit tests use `fake.NewSimpleClientset` for K8s and `httptest.NewServer` for LLM API mocks.
- Integration test `pkg/explain/openrouter_integration_test.go` hits real OpenRouter API (skipped without `DIAGNOSE_LLM_API_KEY`).
- Test pod for live testing: `kubectl get pod stress-pod -n diagnose-test` (stress container with tight CPU/memory limits).

## Dependencies

- **cobra** + **viper**: CLI framework and config management
- **client-go**: Kubernetes API, port-forwarding (SPDY)
- **anthropic-sdk-go** / **openai-go**: Official LLM SDKs
- **prometheus/client_golang**: Prometheus API client
- **fatih/color**: Terminal coloring

## Common Tasks

- Add a new hypothesis: implement `hypothesis.Hypothesis` interface, register in `buildDefaultRegistry()` in `cmd/commands/pod.go`
- Add a new collector: implement `collector.Collector` interface, wire into `runPodDiagnosis()` and `runServiceDiagnosis()`
- Add a new LLM provider: implement `explain.Explainer` interface, add case in `explain.NewProvider()`
- Add a new config field: update `Config` struct, add Viper default in `loader.go`, add `Changed()` check in `buildConfig()`
