#!/bin/sh
# Starts the pool's public site: renders every page with the config the
# environment gives, then serves them. POOL_REGIONS is the pool's regions, as
# the admin and member sites take them; MEMBER_SITE is where people apply,
# and SITE_ORIGIN the site's own public origin, as https://open-pool.com.
# SITE_CONFIG gives all three at once, as the site's /config.json holds them.
# Without a config the site does not start: it has none of its own.
set -eu
if [ -z "${SITE_CONFIG:-}" ] && [ -z "${POOL_REGIONS:-}" ]; then
	echo "pool-site: set POOL_REGIONS, MEMBER_SITE and SITE_ORIGIN: the pool's regions as JSON, where people apply, and this site's own origin" >&2
	exit 1
fi
node server/prerender.ts
exec node server/serve.ts
