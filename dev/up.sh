#!/usr/bin/env bash
# Starts this worktree's local stack. Safe to run again: it keeps the same
# project, ports and secret, and rebuilds what changed. See dev/README.md.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
go run ./tools/cmd/devenv
. dev/lib.sh
compose up --detach --build --wait --wait-timeout 180
# The node's image has no health check, so wait here for its readiness probe.
for _ in $(seq 1 60); do
  if curl -fsS "http://127.0.0.1:${LFM_NODE_METRICS_PORT}/readyz" >/dev/null 2>&1; then
    exec dev/q urls
  fi
  sleep 1
done
echo "up: the node was not ready within a minute; read its logs with: dev/q logs 'container_name:~\"node\"'" >&2
exit 1
