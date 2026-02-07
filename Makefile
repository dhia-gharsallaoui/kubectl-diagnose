BINARY := kubectl-diagnose
MODULE := github.com/dhia-gharsallaoui/kube-diagnose
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')

LDFLAGS := -ldflags "-X $(MODULE)/cmd/commands.Version=$(VERSION) \
	-X $(MODULE)/cmd/commands.GitCommit=$(GIT_COMMIT) \
	-X $(MODULE)/cmd/commands.BuildDate=$(BUILD_DATE)"

.PHONY: build test lint clean vet

build:
	go build $(LDFLAGS) -o $(BINARY) ./cmd/kubectl-diagnose

test:
	go test -race ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

clean:
	rm -f $(BINARY)

coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
