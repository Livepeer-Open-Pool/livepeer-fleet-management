# Sourced by the dev scripts: loads this worktree's settings and wraps Compose.
root="$(git rev-parse --show-toplevel)"
env_file="$root/dev/.state/env"
if [ ! -f "$env_file" ]; then
  echo "dev: no local stack settings in $env_file; run make up first" >&2
  exit 1
fi
set -a
# shellcheck source=/dev/null
. "$env_file"
# Vector reads container logs from the Docker socket: rootless Docker names its
# own in DOCKER_HOST.
case "${DOCKER_HOST:-}" in
  unix://*) LFM_DOCKER_SOCKET="${DOCKER_HOST#unix://}" ;;
  *) LFM_DOCKER_SOCKET=/var/run/docker.sock ;;
esac
# The state folder: the env file, the TLS certificates devenv makes, and the
# servers' credentials devseed writes.
LFM_STATE_DIR="$root/dev/.state"
set +a
# The dev scripts run the whole stack, logs, metrics and traces included.
compose() { docker compose --env-file "$env_file" -f "$root/dev/compose.yaml" --profile observability "$@"; }
