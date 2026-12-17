SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo 0.1.0-dev)
GO_TEST_TAGS ?= purego,gtk3
GO_BUILD_TAGS ?= purego,gtk3,production
LDFLAGS := -s -w -X github.com/crueber/downright/internal/updater.Version=$(VERSION)
ifneq ($(strip $(DOWNRIGHT_UPDATE_PUBKEY_HEX)),)
LDFLAGS += -X github.com/crueber/downright/internal/updater.UpdatePubKeyHex=$(DOWNRIGHT_UPDATE_PUBKEY_HEX)
endif

.PHONY: help dev fmt fmt-check lint frontend-test test test-slow bench perf-check build check product-check repo-check \
        icons social-card cli site site-check site-preview release publish

help: ## List every target
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Run frontend build and launch Downright locally
	@npm --prefix frontend run build
	@CGO_ENABLED=0 go run -tags "$(GO_TEST_TAGS)" ./cmd/downright

fmt: ## Format Go and frontend sources
	@gofmt -w cmd internal frontend/embed.go assets/brand

fmt-check: ## Fail if Go sources are not formatted
	@unformatted=$$(gofmt -l cmd internal frontend/embed.go assets/brand); \
	if [ -n "$$unformatted" ]; then \
	  echo "Unformatted Go files:" >&2; \
	  echo "$$unformatted" >&2; \
	  exit 1; \
	fi
	@echo "fmt-check: ok"

lint: ## Run Go vet and frontend Svelte/TypeScript checks
	@go vet -tags "$(GO_TEST_TAGS)" ./...
	@npm --prefix frontend run check

frontend-test: ## Run frontend unit tests with Vitest
	@npm --prefix frontend test

test: ## Run Go unit and integration tests
	@go test -race -tags "$(GO_TEST_TAGS)" -count=1 ./...

test-slow: ## Run extended race stress tests across packages
	@go test -race -tags "$(GO_TEST_TAGS)" -count=5 ./...

bench: ## Run performance benchmarks with enforced <50ms 500 KB render gate
	@mkdir -p reports
	@set -o pipefail; bash scripts/check-perf.sh | tee reports/bench.txt

perf-check: ## Fail if 500 KB Markdown render exceeds the 50ms budget
	@bash scripts/check-perf.sh

build: ## Build production frontend bundle and local Go binary
	@mkdir -p bin
	@npm --prefix frontend run build
	@CGO_ENABLED=0 go build -trimpath -tags "$(GO_BUILD_TAGS)" -ldflags "$(LDFLAGS)" -o bin/downright ./cmd/downright
	@echo "Built bin/downright"

check: fmt-check lint frontend-test test perf-check build repo-check product-check ## Full local & CI merge gate

repo-check: ## Verify baseline files, workflows, and hygiene
	@bash scripts/check-repo.sh

product-check: ## Verify PRODUCT-CHECKLIST.md and static site gates
	@bash scripts/check-product.sh

icons: ## Render assets/brand/icon.png and assets/brand/icon.icns from icon.svg
	@bash scripts/brand-icons.sh

social-card: ## Render assets/social/card.png from assets/social/card.svg
	@bash scripts/social-card.sh

cli: ## Build and run the downright CLI help & version check over internal/ops
	@go run -tags "$(GO_TEST_TAGS)" ./cmd/downright version --json
	@go run -tags "$(GO_TEST_TAGS)" ./cmd/downright themes --json

site: ## Stage static GitHub Pages marketing site into dist/site
	@bash scripts/site-stage.sh dist/site

site-check: ## Verify static site markup, budgets, and SEO metadata
	@bash scripts/site-check.sh

site-preview: site ## Preview staged GitHub Pages site locally on http://127.0.0.1:8099
	@python3 -m http.server 8099 --bind 127.0.0.1 --directory dist/site

release: ## Cross-compile, package, self-sign, and checksum dist/
	@bash scripts/release.sh

publish: ## Verify release artifacts, checksums, and Ed25519 signatures in dist/
	@bash scripts/verify-release.sh dist
	@echo "publish: dist release artifacts verified"
