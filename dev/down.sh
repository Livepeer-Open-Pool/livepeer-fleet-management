#!/usr/bin/env bash
# Stops this worktree's local stack and deletes its data. Its ports and secret
# stay in dev/.state/env, so the next make up uses the same ones.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
. dev/lib.sh
# With every profile the stack's commands start services from: make load
# starts agent-tcp (fallback), and down removes only what its profiles name.
compose --profile fallback --profile load down --volumes --remove-orphans
# What gpu-3's agent ran from its desired state, and the fake app it pushed.
docker compose -p "${LFM_PROJECT}-gpu-3" down --volumes --remove-orphans
docker image rm "127.0.0.1:${LFM_REGISTRY_PORT}/fakeapp:dev" >/dev/null 2>&1 || true
