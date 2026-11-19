# The fleet console, built and served as docs/FRONTEND.md says a host must:
# /config.json naming fleet control, the page at each of the console's
# addresses, and the Content-Security-Policy with fleet control's origin,
# which FLEET_API_URL gives. Published on each version tag as
# registry.livepeer.tools/livepeer-open-pool/fleet-console. Its context is the repository,
# narrowed by console.Dockerfile.dockerignore to what the build reads.
FROM node:24.22.1-alpine AS build
# The same pnpm as web/package.json's packageManager field.
RUN npm install --global pnpm@10.33.2
WORKDIR /src
COPY web/ web/
RUN pnpm -C web install --frozen-lockfile --filter @lfm/fleet-console... && pnpm -C web/apps/fleet-console build

FROM nginxinc/nginx-unprivileged:1.30.6-alpine
# The image's entrypoint runs these before nginx starts: the check refuses a
# FLEET_API_URL that is not an origin, then the template becomes nginx's
# config with it filled in.
COPY --chmod=0755 dev/console/10-fleet-api-url.sh /docker-entrypoint.d/10-fleet-api-url.sh
COPY dev/console/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /src/web/apps/fleet-console/dist/ /usr/share/nginx/html/
