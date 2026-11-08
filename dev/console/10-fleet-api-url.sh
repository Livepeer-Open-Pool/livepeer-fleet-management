#!/bin/sh
# FLEET_API_URL is fleet control's origin, as https://fleet.example.com: the
# console's /config.json names it, and its Content-Security-Policy lets the
# page call it, both as it is. Anything else stops the console from starting.
set -eu
if ! printf '%s' "${FLEET_API_URL:-}" | grep -Eq '^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?$'; then
	echo "fleet-console: FLEET_API_URL must be fleet control's origin, as https://fleet.example.com, with no path; got \"${FLEET_API_URL:-}\"" >&2
	exit 1
fi
