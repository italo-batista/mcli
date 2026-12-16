VERSION := $(shell cat VERSION)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test lint fmt registry cover priors

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/mcli ./cmd/mcli

test:
	go test -race ./...

cover:
	go test -race -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

lint:
	test -z "$$(gofmt -l .)"
	go vet ./...
	golangci-lint run

fmt:
	gofmt -w .

priors:
	cd training && python3 -m mcli_training build

registry:
	go run ./tools/registry-build -in registry-seed/plugins -out registry-seed/dist
