GO            ?= go
BIN           ?= bin/conf2md$(shell $(GO) env GOEXE)
VERSION       ?= dev
COMMIT        ?= none
DATE          ?= unknown
LDFLAGS       := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
TESTFLAGS     ?=
COVERPROFILE  ?= coverage.out
GOLANGCI_LINT ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

.PHONY: all build test race cover lint fmt tidy

all: fmt lint test build

build:
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/conf2md

test:
	$(GO) test $(TESTFLAGS) ./...

race:
	$(GO) test -race $(TESTFLAGS) ./...

cover:
	$(GO) test $(TESTFLAGS) -coverpkg=./... -coverprofile=$(COVERPROFILE) ./...
	$(GO) tool cover -func=$(COVERPROFILE)

lint:
	$(GOLANGCI_LINT) run ./...

fmt:
	gofmt -s -w cmd internal

tidy:
	$(GO) mod tidy
