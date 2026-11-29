# strava-mcp: build and development tasks. Run `make` or `make help`.
MODULE  := github.com/m3ow-dev/strava-mcp
BINARY  := strava-mcp
GO      ?= go
# Version reported by the server: the nearest tag (without its "v"), or the
# commit when there is no tag. Override with `make build VERSION=1.2.1`.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)
LDFLAGS := -X $(MODULE)/internal/serverinfo.Version=$(VERSION)

.PHONY: help all build run test test-short test-race vet fmt lint tidy install cross clean

help: ## List the targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*##"}; {printf "  %-12s %s\n", $$1, $$2}'

all: build

build: ## Build bin/strava-mcp
	$(GO) build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/$(BINARY)

run: build ## Start the server on stdio (what MCP clients do)
	./bin/$(BINARY)

test: ## Run every test, including the stdio smoke tests of the built binary
	$(GO) test ./...

test-short: ## Run the unit tests only
	$(GO) test -short ./...

test-race: ## Run every test under the race detector
	$(GO) test -race ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Reformat every Go file
	gofmt -w .

lint: vet ## Fail on vet problems or unformatted files
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "files above need gofmt (run: make fmt)" && exit 1)

tidy: ## Tidy the module files
	$(GO) mod tidy

install: ## Install the server into $(GOPATH)/bin (or $GOBIN)
	$(GO) install -ldflags "$(LDFLAGS)" ./cmd/$(BINARY)

cross: ## Cross-compile into dist/ for Linux, macOS and Windows
	mkdir -p dist
	GOOS=linux   GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64       ./cmd/$(BINARY)
	GOOS=linux   GOARCH=arm64 $(GO) build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64       ./cmd/$(BINARY)
	GOOS=darwin  GOARCH=arm64 $(GO) build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64      ./cmd/$(BINARY)
	GOOS=darwin  GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64      ./cmd/$(BINARY)
	GOOS=windows GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe ./cmd/$(BINARY)

clean: ## Remove build output
	rm -rf bin dist
