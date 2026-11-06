# One entry point for people, agents and CI. `make check` runs exactly what CI
# runs. Targets arrive with the work that needs them (see docs/PLANS.md).

.DEFAULT_GOAL := help
.PHONY: help check fmt fmt-check vet lint test docs prime ready

GO_DIRS := fleet pool tools
GO_PKGS := $(foreach d,$(GO_DIRS),./$(d)/...)
# Test fixtures keep their exact shape, so formatting skips testdata/.
GO_FILES = $(shell find $(GO_DIRS) -name '*.go' -not -path '*/testdata/*')

help: ## List the targets
	@grep -E '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

check: fmt-check vet lint test docs ## Run everything CI runs

fmt: ## Format all Go code
	@gofmt -w $(GO_FILES)

fmt-check: ## Fail if any Go file is not formatted
	@unformatted="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: these files are not formatted; run make fmt:"; echo "$$unformatted"; exit 1; \
	fi

vet: ## go vet every module
	@go vet $(GO_PKGS)

lint: ## Architecture lints: layers, logging, file size
	@go run ./tools/cmd/archlint $(GO_PKGS)

test: ## Unit, contract and structure tests
	@go test $(GO_PKGS)

docs: ## Check links, indexes, statuses, plans and AGENTS.md
	@go run ./tools/cmd/docscheck .

prime: ## Print the beads workflow contract and project memories
	@bd prime

ready: ## Show the work that can be claimed now
	@bd ready
