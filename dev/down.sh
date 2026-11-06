#!/usr/bin/env bash
# Stops this worktree's local stack and deletes its data. Its ports and secret
# stay in dev/.state/env, so the next make up uses the same ones.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
. dev/lib.sh
compose down --volumes --remove-orphans
