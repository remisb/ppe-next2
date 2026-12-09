# The staff app, Administration and App Launcher, built and baked into the Caddy image that
# serves them, so a deploy replaces the files in one step. The proxy config (deploy/Caddyfile)
# is mounted from the checkout instead: make prod-up recreates Caddy when it changed.
# Every published app (ADR 0006: an apps/<slug> with public/app.json, such
# as Scan SIMs) rides along at /srv/build/<slug> for `make prod-up` to
# publish to the files store, from which the API serves it on the apps
# origin (API_APPS_URL); none is named here.
# `make prod-publish` builds one app at another commit with the app-dist
# stage. Build context: the web/ directory.
#
# Caddy is the version CI's e2e runs behind and make e2e-caddy uses
# (ci.yml's CADDY_VERSION; cmd/api's TestWebImageRunsCIsCaddy keeps them
# equal), so production never runs a Caddy no test ran.
ARG CADDY_VERSION=2.11.4

FROM node:22-alpine AS build
RUN npm install -g pnpm@12.6.0 && apk add --no-cache git
WORKDIR /web
# The packages first, from the lockfile alone, so this layer is reused until a
# dependency changes. pnpm-workspace.yaml holds settings the install obeys.
# @remisb/foundation-core and -react come from the private repository
# remisb/foundation at a tag, read with the github_token build secret
# (.github-token, as the API image's Go modules): it exists only during this
# RUN, in no layer and no image. The applauncher line is no longer needed
# (A15-3c) and goes with A15-5.
COPY pnpm-lock.yaml pnpm-workspace.yaml ./
RUN --mount=type=secret,id=github_token \
    TOKEN="$(cat /run/secrets/github_token 2>/dev/null)" && \
    GIT_CONFIG_COUNT=2 \
    GIT_CONFIG_KEY_0="url.https://x-access-token:${TOKEN}@github.com/remisb/applauncher.insteadOf" \
    GIT_CONFIG_VALUE_0="https://github.com/remisb/applauncher" \
    GIT_CONFIG_KEY_1="url.https://x-access-token:${TOKEN}@github.com/remisb/foundation.insteadOf" \
    GIT_CONFIG_VALUE_1="https://github.com/remisb/foundation" \
    pnpm fetch
COPY . .
# Every app in apps/ and its workspace packages: not e2e, which pulls in
# Playwright. Linked from the store fetched above, so offline and quick. vite
# build only: CI's web job typechecks (`pnpm typecheck`, `pnpm build`), so tsc
# is not run again on the droplet. Then each published app's dist/ goes to
# /out/build/<slug>.
RUN pnpm install --offline --frozen-lockfile --filter "{./apps/*}..." \
 && pnpm --filter "{./apps/*}" exec vite build \
 && mkdir -p /out/build \
 && for m in apps/*/public/app.json; do \
      [ -e "$m" ] || continue; app="${m%/public/app.json}"; cp -R "$app/dist" "/out/build/${app#apps/}"; \
    done

# One app's dist/ alone: docker build --target app-dist --build-arg APP=<dir> --output …
FROM scratch AS app-dist
ARG APP=sim-scan
COPY --from=build /web/apps/${APP}/dist /

FROM caddy:${CADDY_VERSION}-alpine
COPY --from=build /web/apps/workwear/dist /srv/workwear/dist
COPY --from=build /web/apps/admin/dist /srv/admin/dist
COPY --from=build /web/apps/launcher/dist /srv/launcher/dist
COPY --from=build /out/build /srv/build
# The commit these builds are of: make prod-up publishes them under its name
# only when it is the checkout's (a skipped or failed prod-build would publish
# the previous build as the new commit's version, for good).
ARG WEB_COMMIT=""
RUN echo "$WEB_COMMIT" > /srv/build/.commit
