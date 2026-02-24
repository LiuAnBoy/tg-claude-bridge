BINARY := tg-claude-bridge
GOFILES := $(wildcard *.go)

.PHONY: build build-all fmt lint dev check clean

## build: Build binary for current platform
build:
	go build -o $(BINARY) .

## build-all: Cross compile for common platforms
build-all:
	mkdir -p dist
	GOOS=linux   GOARCH=amd64 go build -o dist/$(BINARY)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -o dist/$(BINARY)-linux-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -o dist/$(BINARY)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 go build -o dist/$(BINARY)-darwin-arm64 .

## fmt: Format all Go files
fmt:
	goimports -w .

## lint: Run linter
lint:
	golangci-lint run

## dev: Run with hot reload (air)
dev:
	air

## check: Format + lint (CI)
check: fmt lint

## clean: Remove build artifacts
clean:
	rm -f $(BINARY)
	rm -rf dist/ tmp/

## help: Show this help
help:
	@grep -E '^## ' Makefile | sed 's/## //' | column -t -s ':'
