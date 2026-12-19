GO ?= go
BINARY ?= bin/flow
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0-dev")
LDFLAGS := -s -w -X github.com/nosignal0k/flow/internal/version.Version=$(VERSION)

.PHONY: help test test-race vet build build-embed clean migrate

help:
	@echo "Targets:"
	@echo "  make test         Run unit tests"
	@echo "  make test-race    Run tests with race detector"
	@echo "  make vet          Run go vet"
	@echo "  make build        Build backend binary (without embedded SPA)"
	@echo "  make build-embed  Build backend binary with embedded web/dist (-tags embed_web)"
	@echo "  make migrate      Run database migrations via flow CLI"
	@echo "  make clean        Remove built binaries and coverage files"

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/flow

build-embed:
	CGO_ENABLED=0 $(GO) build -tags embed_web -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/flow

migrate:
	$(GO) run ./cmd/flow migrate

clean:
	rm -rf bin/ flow coverage* *.out tmp/
