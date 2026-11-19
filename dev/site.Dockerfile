# The pool's admin site or its member site, built and served as
# docs/FRONTEND.md says a host must: /config.json listing the regions, the
# page at each of the site's addresses, and the Content-Security-Policy with
# every region's pool, all from POOL_REGIONS. SITE chooses the site: admin or
# member. Published on each version tag as
# registry.livepeer.tools/livepeer-open-pool/pool-admin and pool-member. Its context is the
# repository, narrowed by site.Dockerfile.dockerignore to what the build
# reads.
FROM node:24.22.1-alpine AS build
ARG SITE
# The same pnpm as web/package.json's packageManager field.
RUN npm install --global pnpm@10.33.2
WORKDIR /src
COPY web/ web/
# The built site carries the config its own development uses; the image
# serves POOL_REGIONS' instead, and never that one.
RUN test "$SITE" = admin || test "$SITE" = member || { echo "SITE must be admin or member, got \"$SITE\"" >&2; exit 1; }; \
    pnpm -C web install --frozen-lockfile --filter "@lfm/$SITE..." && pnpm -C "web/apps/$SITE" build && \
    rm -f "web/apps/$SITE/dist/config.json" && mv "web/apps/$SITE/dist" /site

FROM nginxinc/nginx-unprivileged:1.30.6-alpine
# jq reads POOL_REGIONS when the site starts.
USER root
RUN apk add --no-cache jq
USER nginx
# The image's entrypoint sources this before nginx starts: it refuses a
# POOL_REGIONS that is not a list of regions, writes /config.json from it,
# and gives the template the regions' origins for the policy.
COPY --chmod=0755 dev/site/10-pool-regions.envsh /docker-entrypoint.d/10-pool-regions.envsh
COPY dev/site/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /site/ /usr/share/nginx/html/
