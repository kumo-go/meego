# A Self-Documenting Makefile
# http://marmelab.com/blog/2016/02/29/auto-documented-makefile.html

.DEFAULT_GOAL := help

# Project
MODULE := github.com/kumo-go/melon

# Build variables
BUILD_DIR ?= build
TEST_PKGS ?= ./...
GOARGS ?=
RACE ?= 1
CGO_ENABLED ?= 1
TESTENV ?= .testenv

# Source TESTENV so test recipes inherit its KEY=VALUE pairs.
define load_testenv
	set -a; \
	if [ -f "$(TESTENV)" ]; then . "./$(TESTENV)"; fi; \
	set +a
endef

# Override variables
-include override.mk

# Custom targets
-include custom.mk

.PHONY: all
all: check ## Run all checks

.PHONY: check
check: test lint ## Run tests and linters

.PHONY: build
build: ## Build all packages
	go build $(GOARGS) ./...

.PHONY: test
test: ## Run tests
	@mkdir -p $(BUILD_DIR)
ifeq ($(RACE),1)
	@$(load_testenv); \
	CGO_ENABLED=$(CGO_ENABLED) go test -race -coverprofile=$(BUILD_DIR)/coverage.out -covermode=atomic $(GOARGS) $(TEST_PKGS)
else
	@$(load_testenv); \
	CGO_ENABLED=$(CGO_ENABLED) go test -coverprofile=$(BUILD_DIR)/coverage.out -covermode=atomic $(GOARGS) $(TEST_PKGS)
endif

.PHONY: test-short
test-short: ## Run tests without race detection and coverage
	@$(load_testenv); \
	CGO_ENABLED=$(CGO_ENABLED) go test $(GOARGS) $(TEST_PKGS)

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: fmt
fmt: ## Format Go source files
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*' -not -path './.git/*')

.PHONY: fmt-check
fmt-check: ## Check Go formatting
	@files="$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*' -not -path './.git/*'))"; \
	if [ -n "$$files" ]; then \
		echo "The following files need gofmt:"; \
		echo "$$files"; \
		exit 1; \
	fi

.PHONY: lint
lint: fmt-check vet ## Run formatting and static checks

.PHONY: deps
deps: ## Download Go module dependencies
	go mod download

.PHONY: tidy
tidy: ## Tidy Go module dependencies
	go mod tidy

.PHONY: clean
clean: ## Remove generated build artifacts
	rm -rf $(BUILD_DIR)

.PHONY: clear
clear: clean ## Alias for clean

.PHONY: list
list: ## List all make targets
	@$(MAKE) -pRrn : -f $(MAKEFILE_LIST) 2>/dev/null | \
	awk -v RS= -F: '/^# File/,/^# Finished Make data base/ { \
		if ($$1 !~ "^[#.]") print $$1 \
	}' | \
	grep -v -E '^[^[:alnum:]_-]|^$$' | sort -u

.PHONY: help
help: ## Show available targets
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	awk 'BEGIN {FS = ":.*?## "}; \
	{printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# Variable outputting/exporting rules
.PHONY: var
var-%:
	@echo $($*)

.PHONY: varexport
varexport-%:
	@echo $*=$($*)
