# One entry point for people, agents and CI. `make check` runs exactly what CI
# runs. README.md lists every target; the docs check holds it to this file.

.DEFAULT_GOAL := help
.PHONY: help check fmt fmt-check vet tidy-check lint test contract real-runner generate generate-check web-deps web-check web-browser journey load devnet cli-binaries docs up down prime ready

GO_DIRS := contracts fleet pool tools
GO_PKGS := $(foreach d,$(GO_DIRS),./$(d)/...)
# Test fixtures keep their exact shape, so formatting skips testdata/.
GO_FILES = $(shell find $(GO_DIRS) -name '*.go' -not -path '*/testdata/*')

help: ## List the targets
	@grep -E '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-15s %s\n", $$1, $$2}'

check: fmt-check vet tidy-check lint test cli-binaries contract generate-check web-check web-browser journey docs ## Run everything CI runs

fmt: ## Format all Go code
	@gofmt -w $(GO_FILES)

fmt-check: ## Fail if any Go file is not formatted
	@unformatted="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: these files are not formatted; run make fmt:"; echo "$$unformatted"; exit 1; \
	fi

vet: ## go vet every module, contract and devnet tests included
	@go vet -tags contract,devnet $(GO_PKGS)

lint: ## Architecture lints: layers, logging, file size
	@go run ./tools/cmd/archlint $(GO_PKGS)

# -count=1: several tests read repository files, which Go's test cache can miss.
test: ## Unit, schema and structure tests; no Docker needed
	@go test -count=1 $(GO_PKGS)

# Each package gets 25 minutes: the fleet's contract tests take 6 to 9, and
# have taken 14 on a slow CI runner.
contract: ## Run fleet components and the redemption reader against the pinned livepeer/node image, the pool's ledger against fleet control, the pool's payout wallet against a dev chain, and the agent's Docker driver against Docker (needs Docker)
	@go test -tags contract -count=1 -timeout 25m ./fleet/contracttest/ ./fleet/internal/agent/store/ ./pool/contracttest/

# The runner's image is another repository's: build or pull it first
# (dev/README.md#a-real-runner).
real-runner: ## Serve a session from a real live runner, the image LFM_LIVE_TRANSCODE_IMAGE names (needs Docker, and that image)
	@test -n "$(LFM_LIVE_TRANSCODE_IMAGE)" || { echo "set LFM_LIVE_TRANSCODE_IMAGE to the live-transcode runner's image: dev/README.md#a-real-runner" >&2; exit 1; }
	@go test -tags contract -count=1 -timeout 20m -run 'ARealLive' -v ./fleet/contracttest/

tidy-check: ## Fail if a module's go.mod or go.sum is not what go mod tidy writes for it alone, as its image builds it
	@for d in $(GO_DIRS); do \
	  (cd $$d && GOWORK=off go mod tidy -diff >/dev/null) || { echo "$$d is not tidy: run (cd $$d && GOWORK=off go mod tidy)" >&2; exit 1; }; \
	done

generate: ## Regenerate Go types and Zod schemas from contracts/schemas
	@go run ./tools/cmd/contractgen

generate-check: ## Fail if generated contract code is out of date
	@go run ./tools/cmd/contractgen -check

web-deps: ## Install the web workspace's dependencies from its lockfile
	@pnpm -C web install --frozen-lockfile --silent

web-check: web-deps ## Typecheck, test and build the web workspace
	@pnpm -C web --silent -r typecheck
	@pnpm -C web --silent -r test
	@pnpm -C web --silent -r build

# Chromium comes from Playwright: pnpm -C web/apps/fleet-console exec playwright install --only-shell chromium
web-browser: web-deps ## Browser tests: the built sites against the fleet controls and pools started for them (needs Go and Chromium)
	@pnpm -C web/apps/fleet-console --silent e2e
	@pnpm -C web/apps/admin --silent e2e
	@pnpm -C web/apps/member --silent e2e
	@pnpm -C web/apps/marketing --silent e2e

journey: web-deps ## The member journey through the member and admin sites, paid on a dev chain (needs Go, Chromium and Docker)
	@pnpm -C web/journey --silent e2e

load: ## Measure what the local stack carries: requests and sessions through a relay, QUIC against TCP under loss, media (needs make up)
	@go run ./tools/cmd/load

# A cold build fetches and compiles the protocol, which takes minutes, so
# devnet is not part of check: .github/workflows/nightly.yml runs it each night.
DEVNET_IMAGE ?= lfm-devnet:local
devnet: ## Build the devnet image, Livepeer's contracts on anvil; read it with the pinned node, run the node paid on it, and the end-to-end run (needs Docker)
	@docker build -q -f dev/devnet/Dockerfile -t $(DEVNET_IMAGE) . >/dev/null
	@LFM_DEVNET_IMAGE=$(DEVNET_IMAGE) go test -tags devnet -count=1 ./tools/devnet/
	@go test -tags contract,devnet -count=1 -timeout 40m -run OnTheDevnet ./fleet/contracttest/

# The CLIs the release ships, each the command of its name: fleet in the
# fleet module, openpool in the pool module. tools/release holds the guides'
# downloads to this list.
CLIS := fleet openpool
CLI_MODULE_fleet := fleet
CLI_MODULE_openpool := pool
# The systems the release ships them for.
CLI_SYSTEMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

cli-binaries: ## Build the fleet and openpool CLIs for each system the release ships, with their SHA-256 sums, into bin/release
	@rm -rf bin/release && mkdir -p bin/release
	@$(foreach cli,$(CLIS),$(foreach system,$(CLI_SYSTEMS),\
		(cd $(CLI_MODULE_$(cli)) && CGO_ENABLED=0 GOOS=$(firstword $(subst /, ,$(system))) GOARCH=$(lastword $(subst /, ,$(system))) \
			go build -trimpath -ldflags='-s -w' -o ../bin/release/$(cli)-$(subst /,-,$(system)) ./cmd/$(cli)) || exit 1;))
	@cd bin/release && sha256sum $(addsuffix -*,$(CLIS)) > SHA256SUMS

docs: ## Check links, indexes, statuses, plans, AGENTS.md, and the make commands the docs give
	@go run ./tools/cmd/docscheck .

up: ## Start this worktree's local stack (node, fleet control, relay, agents, fake apps, pool, logs, metrics, traces)
	@dev/up.sh

down: ## Stop this worktree's local stack and delete its data
	@dev/down.sh

prime: ## Print the beads workflow contract and project memories
	@bd prime

ready: ## Show the work that can be claimed now
	@bd ready
