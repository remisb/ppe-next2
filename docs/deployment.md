# Deployment

Moved out of CLAUDE.md on 2026-11-27. Read it before deploying, or before changing `deploy/`,
the Dockerfiles, `docker-compose.prod.yml` or the `prod-*` Make targets.

`docker-compose.prod.yml` (project `ppe-next2-prod`, env file `.env.prod` from
`.env.prod.example`) runs db → migrate (`deploy/migrate.sh`, must match `make migrate`)
→ api (scratch image, `Dockerfile`, tzdata embedded, and a writable `/tmp`: uploads over 1 MiB are parsed through temp files, `TestAPIImageHasTmp`) → caddy (`web/Dockerfile` bakes the
built apps into the Caddy image, the staff app at `WEB_ROOT` served at `/`,
Administration at `ADMIN_ROOT` served at `/admin/`,
App Launcher at `LAUNCHER_ROOT` served at `/apps/`, and each published app's build at
`/srv/build/<slug>` for `prod-up` to publish to the files store; `deploy/Caddyfile`, whose
second site, `APPS_ADDRESS` (`API_APPS_URL`), proxies the published apps' origin whole to the
API). Only Caddy publishes ports.
Both builds keep their cache between deploys: the API's Go build cache is a BuildKit cache
mount (the modules stay in a layer, so an emptied cache never needs the token), and the web
image runs `pnpm fetch` from the lockfile alone before copying the sources (`web/.dockerignore`
keeps tests and e2e out) and only `vite build`, since CI's web job typechecks.
`make prod-build` ends by trimming Docker's build cache to the newest `PROD_BUILD_CACHE` (6 GB,
`make prod-prune-cache`): an emptied cache (`docker builder prune` without it) makes the next build
compile the API and the backup agent afresh, about ten minutes on the droplet's one CPU (WARE-53).
Caddy retries a connection the API refused for up to 15 s (the `api` snippet), so the API's restart
in a deploy holds requests rather than answering 502.
Caddy also sends the security headers, including a Content-Security-Policy that allows
`index.html`'s inline theme script, the same in every app, by its hash
(every app's `web/apps/<app>/src/csp.test.ts` keeps them in step; rules in `web/AGENTS.md`);
published apps get their profile's policy, the `device` one (Scan SIMs) alone `'wasm-unsafe-eval'`,
`worker-src 'self'` and the camera (ADR 0005; the API sends the page's, Caddy the files').
`.env.prod` needs `API_SIM_CODES_KEY` (`openssl rand -hex 32`, kept offline too: a restore
needs the same key; `docs/backups.md`), or the API does not start. Changing it: the new key with
`API_SIM_CODES_KEY_ID`, the old in `API_SIM_CODES_PREVIOUS_KEYS`, then `make prod-rewrap PURPOSE=sim_codes`
(`docs/backups.md` "Changing a sealing key", the same for the personnel, vault, secrets and MFA keys).
It needs `API_MFA_KEY` too (A12-5b: it seals the authenticator apps' secrets; another
`openssl rand -hex 32`, kept offline the same way), or neither the API nor any `prod-*` target
that reads the compose file starts: add it to `.env.prod` before deploying A12-5b.
`API_APPS_URL` is the published apps' own origin, `https://apps.gavort.nl`, and **required** since A15-3c (compose
refuses to start without it): the API serves the apps' pages and files there from the files store (`API_FILES_TARGET`,
the Spaces bucket, under `launcher/`), hands them app tokens (`docs/specs/session-service.md` "App tokens for published
apps"), and Caddy's second site (`APPS_ADDRESS`) gets its certificate. It needs a DNS A record, `apps.gavort.nl` →
the droplet, before the deploy. Migration 0082 adds schema `links`, whose rows (one-time codes) the upkeep purges;
0083 moves App Launcher onto the foundation's launcher (`docs/specs/app-launcher.md`). 0084 (A15-5) drops Trials' table
`user_version_activity`, which an older API still writes on a published app's requests: between `migrate` and the new
`api` starting, a few `usage: activity not recorded` ERROR lines are expected, and rolling A15-5 back must first apply
`0084_trials_gone.down.sql` and delete its `schema_migrations` row (as for 0083 below), or the old API logs one on every
such request.

**Deploying A15-3c** (the launcher swap): first the DNS record and the `.env.prod` line
`API_APPS_URL=https://apps.gavort.nl`; check both, and the files store the builds go to
(`grep -c '^API_APPS_URL=https://apps.gavort.nl$' .env.prod` is 1, `grep -c '^API_FILES_TARGET=s3://' .env.prod` is 1,
`dig +short apps.gavort.nl` answers the droplet), then the usual backup, `git pull && make prod-build && make prod-up`
(which applies 0083 and publishes each app to Stable and Preview), `curl -sI https://apps.gavort.nl/sim-scan/` (200,
its Content-Security-Policy; Caddy gets the certificate at the first request) and `curl -sI
https://workwear.gavort.nl/apps/sim-scan/` (302 there), and open each app from App Launcher. The old `published`
volume is no longer mounted; remove it (`docker volume rm ppe-next2-prod_published`) once the apps are checked.

**Rolling A15-3c back**, in this order (the previous commit has no 0083 down file):

1. From the A15-3c checkout, undo 0083 and its record in one transaction:
   `{ echo 'BEGIN;'; cat internal/db/migrations/0083_launcher_module.down.sql; echo "DELETE FROM schema_migrations WHERE filename = '0083_launcher_module.up.sql';"; echo 'COMMIT;'; } | docker compose -f docker-compose.prod.yml --env-file .env.prod exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'`
   (back to 0068's shape with no versions: a published tile opens `/apps/<slug>/` again; feedback whose sender was
   forgotten is not carried back).
2. `git checkout <the previous commit>`, `make prod-build && make prod-up`: the old API republishes each app into the
   `published` volume, mounted again.
3. Empty `API_APPS_URL` (the old API hands no app tokens without it) and `make prod-up` again. Bookmarks of
   `/apps/<slug>/` work again: the redirect to the apps origin was a 302, which browsers do not keep.

**Deploying A16-3** (migration 0086, identity documents into the vault; ADR 0010), after A16-2 (0085) is
deployed: deploy when nobody is scanning documents or merging employees (until the new `api` runs, the old one's
Merge Employees sees no identity documents, so it would let a record that has them be merged away). 0086 locks Personnel files' four tables (waiting at most
10 s, else it fails and nothing changes), moves their rows, checks the copy and empties them. Between `migrate`
and the new `api` starting, the old API lists no identity documents and its saves fail with a permission
error (nothing is lost; the user saves again). Before and after, count with read-only SQL: after, `vault.people`,
`vault.person_keys`, the identity documents (`vault.documents WHERE person_id IS NOT NULL`) and their side files
equal what `personnel.subjects`, `subject_keys`, `identity_documents` and `document_copies` held before, and those
four are 0. Then open a document on an employee's page.

**Rolling A16-3 back**: as for 0079 below, keep `0086_vault_identity_move.down.sql` aside first (the A16-2 commit
has none) and build the A16-2 commit's images; then stop the A16-3 `api` and `docworker`
(`docker compose -f docker-compose.prod.yml --env-file .env.prod stop api docworker`), so nothing writes the vault's
identity tables once they are emptied (a document saved then would be lost to A16-2 and fail 0086's check at the next
deploy), run the down with the deletion of its `schema_migrations` row in one transaction, and start the A16-2
commit (`make prod-up`). The down moves every identity document back into `personnel.*` as it stands then (changes and
shreddings since included) and empties the vault's identity tables. Once A16-6 is deployed, roll it back first
(below): 0086's down needs the tables 0087 dropped.

**Deploying A16-6** (migration 0087, Personnel files' old identity tables dropped; ADR 0010), after A16-5: no window
and nothing visible. Before, count the four tables with read-only SQL (`personnel.subjects`, `subject_keys`,
`identity_documents`, `document_copies`: all 0; 0087 refuses, and the deploy fails with nothing changed, while any
holds a row). It waits at most 10 s for its locks: if a backup's `pg_dump` holds them then, it fails with nothing
changed, and deploying again is the fix. After, `to_regclass` is NULL for each, `personnel.rewrap_subject_key` is gone,
and `personnel.scans` and `personnel.rewrap_scan_key` are still there.

**Rolling A16-6 back**: as for 0079 below, keep `0087_personnel_identity_tables_gone.down.sql` aside first (the A16-5
commit has none), build the A16-5 commit's images, run the down with the deletion of its `schema_migrations` row in one
transaction, and start the A16-5 commit (`make prod-up`). The down must come first even though A16-5's code reads none of
the four tables: A16-5's `grants.sql` still revokes on them, so its migrate step fails while they are missing. The
down recreates them empty, only readable to `ppe_app`; nothing reads them, so the running API serves on meanwhile.

`make prod-build`, `prod-up`, `prod-down`, `prod-ps`, `prod-logs`, `prod-seed-admin`, `prod-reset-second-factor`,
`prod-seed-demo`, `prod-import-sims` (the list on standard input), `prod-backup`, `prod-backups`, `prod-restore`, `prod-drill` (the monthly restore drill into a throwaway database, `deploy/restore-drill.sh`); they run compose under `env -i` so `.env` values cannot leak in.
The `backup` service (dbbackup agent) is built by `deploy/backup.Dockerfile`
(`go install` of dbbackup `DBBACKUP_VERSION`) on `POSTGRES_IMAGE`, the image `db` and
`migrate` also use, so `pg_dump` always matches the server; it backs up to `DBBACKUP_TARGET` (default the `backups`
volume, on the droplet only; `docs/backups.md` sets up a Spaces bucket, encryption,
restore and the major-upgrade steps). The db volume is named by `POSTGRES_VOLUME`
(default `ppe-next2-prod_db-data`, the name compose gave it).
dbbackup, pdf-mini (the assignment form's PDF, `internal/formpdf`) and foundation (the platform packages and App
Launcher since A15-3c, `docs/project-map.md`) are **private** repositories: the `api` and `backup` image builds read them with the
`github_token` build secret (and the `caddy` web image too, for `@remisb/foundation-core` and `-react` from
remisb/foundation at a tag), the gitignored file `.github-token` (a fine-grained token, read-only on
remisb/dbbackup, remisb/pdf-mini and remisb/foundation) beside `.env.prod`; CI uses the
`DBBACKUP_READ_TOKEN` secret.
Locally, Go fetches it over your own git credentials with `GOPRIVATE=github.com/remisb/*`.
The DigitalOcean droplet serves it at `https://workwear.gavort.nl` (an A record in
gavort.nl's Hostinger DNS; the domain's own website stays at Hostinger) from
`/opt/ppe-next2`, a git checkout of this repository with `.env.prod` (chmod 600, never
committed or printed) beside it. Its Caddy also serves data-sync-ui at `sync.gavort.nl`
(`deploy/sites/sync.caddy`, basic auth). The old `admin.`/`sync.<ip>.sslip.io` addresses
were redirected until 2026-11-22 and no longer answer. Deploy a pushed commit on the droplet:

```bash
cd /opt/ppe-next2 && git pull && make prod-build && make prod-up
```

`prod-up` runs migrations before the API starts and recreates what changed, Caddy last (WARE-53): it
first brings up `db`, `migrate`, `api` and `backup` (`PROD_BEHIND_CADDY`) while the old Caddy keeps
serving and holds requests through the API's restart, recreates `api` or `backup` if compose left it on
the previous image, waits until the API's `GET /ready` answers (database reachable, every migration the
build embeds applied; `internal/db.Migrations`), else fails with the API's log, and only then replaces
`caddy` on its own (about 2 s without connections; certificates live in the `caddy-data` volume), again
when the Caddyfile (mounted from the checkout, so a change to it alone changes no image) differs from the
checkout's. Recreated with the API, Caddy refused connections from its stop until the
API had started (about 9 s). `db` is recreated only when its config changes. `GET /health` is liveness only. The image's `HEALTHCHECK` runs `/api -healthcheck` (the
binary probes its own `/ready`, as scratch has no curl); Docker shows but never acts on it.
After a deploy, the API's log should hold no `"level":"ERROR"` line since it started
(`docker compose -p ppe-next2-prod logs --since 10m api | grep '"level":"ERROR"'`). One reading
`a channel opens a build from before A11-3b` names an app and a channel still on a build that signs
its users out every 15 minutes: point that channel at a newer version in Manage apps
(`docs/specs/app-launcher.md`, "Channels"). One reading `a tile's audience names no permission the
API knows` names a tile that shows to everyone (`docs/monitoring.md` says what to do).
`make prod-build` stamps `git describe` into the binary (`API_COMMIT` → `-X main.commit`),
shown by `/ready` and `make prod-ready`. Every prod service rotates its logs (`x-logging`, 5 × 10 MB).
The uptime check of `https://<site>/ready` and the droplet's CPU/memory/disk alerts (DigitalOcean Insights, formerly Monitoring; memory and disk need `do-agent` on the droplet)
are account settings, described in `docs/monitoring.md`.
The API connects as `ppe_app` once `.env.prod` has `API_DB_USER=ppe_app` and a generated
`API_DB_PASSWORD` (`docs/monitoring.md` has the steps); until then as the owner, and the
Overview warns. After `make prod-restore`, start again with `make prod-up`: the restore drops
grants and `migrate` puts them back.

Accounts need a password, so the first admin is created by a person: set
`API_SEED_USER_EMAIL`/`_PASSWORD` in `.env.prod`, run `make prod-seed-admin`, then blank
the password line. `make prod-seed-demo` needs only the email and refuses a non-empty database.

**A second factor** (A12-5b). Whoever's roles hold a sensitive permission (managing users or
roles, identity or employment documents: `role.SecondFactorPermissions`) signs in with an
authenticator app's code after the password; the first admin too, who sets one up at the first
sign-in. Someone who lost their phone and their recovery codes is let back in with
`make prod-reset-second-factor EMAIL=<their email>`: it clears their authenticator app and
recovery codes and ends their sign-ins (recorded as `user.second_factor_reset` with no actor, and
`mfa_reset` in the security log), and their next sign-in sets up a new one. It is the way back for
the last Administrator; anyone else is reset by an Administrator on the Users screen (⋯, Reset
authenticator…, A12-5c), recorded with that administrator as the actor. Sign-ins made before A12-5b are left to end on their own. A rollback past migration
0081 deletes every authenticator (`docs/backups.md`). The apps from A12-5b send `second_factor`
with every sign-in, which the API before it refuses (400, an unknown field): after a rollback to
A12-4d, a page loaded before it cannot sign in until it is reloaded, and in the seconds of the
deploy itself before the API restarts, a sign-in from the new apps may need a second try.


**Rolling back across a migration that moves data** (such as 0079, A12-4b: users, sign-ins and
the security log into the foundation's `identity` schema). The older image cannot read what the
newer one wrote: after 0079, users made since have no email or password in `users`. So first
build the older commit's images while the running API serves on (the older commit has no down
file: keep it aside first). Then run the migration's down as the owner and forget it, in one
transaction (as `make migrate-down` does), and start the older images straight after, only if
that succeeded: the running API fails every signed-in request from the down until it is replaced.

```bash
cd /opt/ppe-next2 && make prod-backup \
  && cp internal/db/migrations/0079_identity.down.sql /tmp/0079_identity.down.sql \
  && git checkout <the older commit> && make prod-build \
  && test -s /tmp/0079_identity.down.sql \
  && { echo 'BEGIN;'; cat /tmp/0079_identity.down.sql; echo "DELETE FROM schema_migrations WHERE filename = '0079_identity.up.sql';"; echo 'COMMIT;'; } \
  | docker compose -p ppe-next2-prod exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  && make prod-up
```

It is one command: a failed backup or build stops it before the down, and `test -s` stops it if
the kept down file is missing. To go on from there (after a reboot, which clears `/tmp`, say),
write the file again with `git show main:internal/db/migrations/0079_identity.down.sql >
/tmp/0079_identity.down.sql` and run the command from `test -s` on; never run the rest without
it, or 0079 is forgotten with nothing reverted.

A failure anywhere in the down leaves the database as it was and the running API serving; the
older images are built but not started. Either way the checkout is now on the older commit, off
any branch, where `git pull` refuses to run: to deploy main again (the fix, once merged, or
after a failed down), use `git checkout main && git pull` in place of `git pull`.

0079's down gives `users` back each user's email, password hash, activity and last sign-in from
identity (users made since included); sign-ins and security events made since are lost, so those
browsers sign in again. A sign-in 0079 copied keeps what identity did to it: one ended since
(signed out, by an administrator or a new password) stays ended, and one whose token was rotated
(Confirm your password) is good only with the new token. A sign-in identity no longer holds stays
signed out: one held by a refresh token alone, which 0079 did not copy, and one ended since that
the upkeep has deleted. While `migrate` runs, the old API still serves for a few seconds: a
sign-in or user change in that moment may fail or be lost, so deploy such a migration when
nobody is changing users.

**After 0080 (A12-4d)**, which dropped PPE's own sign-in tables and columns, the same command
with `0080_frozen_sign_in_gone` in place of `0079_identity` (its down file and its
`schema_migrations` row) and A12-4c's commit takes production back to A12-4c: 0080's down
recreates the dropped tables and columns, empty, and A12-4c reads users and sign-ins from
identity, so nobody is signed out. Going on to A12-3 runs the 0079 command after it, from
A12-4c's checkout, but every browser signs in again and A12-3's security log starts empty;
to keep them, restore the backup taken before 0080 instead (`docs/backups.md`).

Deploying 0080 itself: while `migrate` runs it, the old API still serves for a few seconds,
and its Audit log and Usage read `user_sessions`, which 0080 has just dropped. A request to
either in that moment answers 500 and lands on System's error list; count the API's errors from
when the new API is ready (`api ready` in `make prod-up`'s output), not from before.
