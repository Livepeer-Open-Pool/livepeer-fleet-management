# The pool's public site, prerendered and served as docs/FRONTEND.md says a
# host must. Its pages hold its config: the regions, the member site and its
# own origin, which canonical addresses and the sitemap name. So the image
# holds the client build and the code that renders the pages, and prerenders
# when it starts, from POOL_REGIONS, MEMBER_SITE and SITE_ORIGIN. Published
# on each version tag as registry.livepeer.tools/livepeer-open-pool/pool-site. Its context
# is the repository, narrowed by public-site.Dockerfile.dockerignore to what
# the build reads.
FROM node:24.22.1-alpine AS build
# The same pnpm as web/package.json's packageManager field.
RUN npm install --global pnpm@10.33.2
WORKDIR /src
COPY web/ web/
# The client build, then the packages the server needs and no others (CI
# lets pnpm remove the rest without asking). The
# development config goes: the image renders with its environment's alone.
RUN pnpm -C web install --frozen-lockfile --filter "@lfm/marketing..." && \
    pnpm -C web/apps/marketing exec vite build && \
    CI=true pnpm -C web install --frozen-lockfile --prod --filter "@lfm/marketing..." && \
    rm web/apps/marketing/public/config.json

FROM node:24.22.1-alpine
# The workspace's own layout, so that Node runs the workspace's TypeScript
# as it does in development: it strips types from files outside node_modules
# only, and the workspace's packages are linked from there, not copied.
COPY --from=build /src/web/package.json /src/web/pnpm-workspace.yaml /site/web/
COPY --from=build /src/web/node_modules /site/web/node_modules
COPY --from=build /src/web/packages /site/web/packages
# The site's own folder is its user's: prerendering writes the pages there.
COPY --from=build --chown=node:node /src/web/apps/marketing /site/web/apps/marketing
COPY --chmod=0755 dev/public-site/start.sh /usr/local/bin/pool-site
WORKDIR /site/web/apps/marketing
ENV NODE_ENV=production HOST=0.0.0.0 PORT=8080
USER node
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/pool-site"]
