.PHONY: dev build install test lint

VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

dev: ## Run the TUI
	go run $(LDFLAGS) .

build: ## Build binary to ./lazyaws
	go build $(LDFLAGS) -o lazyaws .

install: ## Install lazyaws into GOBIN (or GOPATH/bin) so it runs anywhere
	go install $(LDFLAGS) .

test:
	go test ./...

lint:
	go vet ./...
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "$$out"; echo "gofmt: files need formatting"; exit 1; fi
