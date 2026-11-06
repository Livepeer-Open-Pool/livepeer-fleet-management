# One entry point for people and agents. `make help` lists what exists today;
# targets arrive with the work that needs them (see docs/PLANS.md).

.DEFAULT_GOAL := help
.PHONY: help prime ready

help: ## List the targets
	@grep -E '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

prime: ## Print the beads workflow contract and project memories
	@bd prime

ready: ## Show the work that can be claimed now
	@bd ready
