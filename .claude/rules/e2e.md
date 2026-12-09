---
paths:
  - "web/e2e/**"
  - "deploy/Caddyfile"
  - ".github/workflows/**"
---

# End-to-end rules (`web/e2e`)

One serial spec drives the whole lifecycle through the real UI, API and a `*_test`
database. Playwright starts its web servers before global setup, so the API's command
first runs `web/e2e/prepare-db.ts` (empties the database, gives `ppe_app` its test password:
the API connects as it); global setup then seeds a test admin via `api -seed-admin`. Run
`pnpm exec playwright install chromium` once. It waits while another e2e run (or `pnpm guide`)
holds the test database's lock (CLAUDE.md, "One e2e run at a time"). `E2E_DB_DSN` points a run at
another database (else `API_TEST_DB_DSN`'s); `prepare-db.ts` refuses one whose name does not end in `_test`.
The web server is Vite by default. With `E2E_WEB_SERVER=caddy` (which CI uses), it serves
the `pnpm build` output through `deploy/Caddyfile`, the production proxy config. That mode
needs `caddy` on your `PATH`, or `make e2e-caddy`, which runs it from Docker (`E2E_CADDY=docker`).
In both modes global setup publishes each published app's `pnpm build` as `2027.01.01-e2e` to the run's files
store (`ppe-next2-e2e-files`, whose `launcher/` `prepare-db.ts` empties first, as it empties the database), and the
steps open the apps on the apps origin, `http://localhost:18096`: with Vite `web/e2e/apps-proxy.ts` forwards it to
the API, behind Caddy it is Caddy's second site. Not `apps.localhost`: the session cookie is SameSite=Strict, and
`apps.localhost` is another site than `localhost`, so the hand-over would never see it (production's two origins
share `gavort.nl`). `make e2e` builds the published apps first. CI pins the Caddy version and its SHA-512 checksum in
`ci.yml`, so a Caddy upgrade must update both, and `web/Dockerfile`'s `CADDY_VERSION`, the
production image's (`TestWebImageRunsCIsCaddy` keeps them equal).
The Vite web servers are started from `apps/<app>/node_modules/.bin/vite`, not `pnpm exec`:
pnpm 12 detaches the child, so Playwright could not stop it and the run hung after the last test.
With Vite, Administration runs on 5183 and the staff app's server proxies `/admin` to it, so
tests open it at `webURL/admin/` on one origin, as behind Caddy.

**Signing in with a second factor** (A12-5b). Whoever's roles need one (the Administrator, a
Personnel or Employment Documents holder) gets a code step after the password, so e2e and guide
steps sign in through `web/e2e/second-factor.ts`'s `signInWith(page, email)` after filling the
email and password, never a bare click on Sign in. It reads login's answer: the first time it
sets up the authenticator app (and keeps it for the run, which starts on an empty database), later
it types the app's code, or with `recoveryCode` one of the recovery codes; the guide passes
`text` (its language's `@ppe/app-shell` words). Each 30-second code is taken once, so several
sign-ins of one person within half a minute wait for the next step (the test's time limit is
raised by as much).
