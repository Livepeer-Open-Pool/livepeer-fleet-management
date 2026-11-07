#!/usr/bin/env bash
# Starts this worktree's local stack. Safe to run again: it keeps the same
# project, ports and secret, and rebuilds what changed. See dev/README.md.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
go run ./tools/cmd/devenv
. dev/lib.sh
# The agents read the credentials fleet control issues, so: start everything
# else, seed fleet control (which writes the credentials), then the agents.
# Compose wants each agent's credential file to exist from the start.
for server in gpu-1 gpu-2 gpu-3; do touch "$LFM_STATE_DIR/$server.credential"; done
compose up --detach --build --wait --wait-timeout 180 $(compose config --services | grep -v '^agent')
# gpu-3's agent runs the fake app from its desired state, pinned by digest,
# so the fake app goes to the stack's registry first.
fakeapp_image=$(push_fakeapp)
go run ./tools/cmd/devseed -control "http://127.0.0.1:${LFM_CONTROL_PORT}" -state "$LFM_STATE_DIR" -fakeapp-image "$fakeapp_image"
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
