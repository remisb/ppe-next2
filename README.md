# Workwear & Equipment App

An internal tool for ordering workwear, PPE and equipment for one employee at a time, then
recording that the employee received it.

1. **Create Order.** Pick the employee (*Assigned to*). Add items one by one or apply an
   *Item Set*. Sizes are filled in from the employee's saved sizes, and clothing sizes (EU
   44–66, even) can be suggested from height.
2. **Mark as Ordered.** The order becomes an immutable `ORDERED` record. Each line stores a
   snapshot of the item, size, quantity, price (EUR) and service period. Later changes to
   the catalogue or to employee sizes never change existing orders. *Copy for WhatsApp*
   formats the order for the supplier.
3. **Confirm receipt.** The employee confirms through a one-time link (*Open Employee
   Confirmation*) or on a signed paper record. Either way the same record becomes `GIVEN`,
   with a locked receipt in English and Russian that can be printed on A4.
4. **History** lists every record, newest first. It filters by employee, date and status,
   and shows usage time for items already given.

The product rules come from the *Workwear & Equipment App — Developer Logic Manual*
(`../PPE-documents/`). [docs/testing.md](docs/testing.md) maps each rule to the tests that
cover it.

## Stack

| Part | Technology |
|---|---|
| API | Go 1.27.3 with stdlib `net/http` (no framework) and [muxstack](https://github.com/remisb/muxstack) middleware; JWT (HS256) auth with bcrypt passwords |
| Database | PostgreSQL 18; plain SQL migrations in `internal/db/migrations` |
| Web | pnpm workspace in `web/`: React 19, TypeScript 7, Vite 8, Tailwind 4 and shadcn/ui |
| Tests | Go unit tests plus Postgres tests, Vitest, and Playwright end-to-end tests |
| CI | GitHub Actions ([.github/workflows/ci.yml](.github/workflows/ci.yml)) |

### Roles

| Role | Can do |
|---|---|
| `employee` | Staff who prepare orders: employees and sizes, Create Order, History, confirmation links, paper confirmation |
| `manager` | Everything above, plus the Item Catalogue (items and prices) and Item Sets |
| `admin` | Everything, including user management |

The public confirmation page needs no sign-in. The token in its link is the only
authorisation.

## Repository layout

```
cmd/api/                 HTTP server: config, routes, auth, error mapping
internal/domain/<name>/  domain services (user, employee, catalogue, itemset, order, size)
internal/audit/          append-only audit events
internal/db/migrations/  NNNN_name.up.sql / .down.sql
docs/                    domain-service contract, per-service specs, test map
web/apps/workwear/       the staff app, at /
web/apps/admin/          Administration, at /admin/
web/apps/sim-scan/       Scan SIMs, a trial app, published at /apps/sim-scan/
web/apps/launcher/       App Launcher, at /apps/
web/packages/            shared code: api-client (typed, hand-written), app-shell, ui, i18n, launcher, routing…
web/e2e/                 Playwright suite
```

## Prerequisites

- Go 1.27.3+ (the version in `go.mod`)
- Docker with Compose (for local Postgres)
- Node.js 22+ and pnpm 12 (`corepack enable` picks up the pinned version)
- `make`

## Getting started

PPE-next2 uses its own ports so that it can run alongside the sibling PPE-next project
without either one reaching the other's services:

| Service | Port |
|---|---|
| Postgres | 5442 |
| API | 8090 |
| Staff app dev server (open every app through it) | 5180 |
| Administration, Scan SIMs, App Launcher dev servers | 5182, 5184, 5186 |
| End-to-end tests | 18090 (API), 5181 (web), 5183, 5185, 5187 |

The Docker names are also separate: the compose project is `ppe-next2` and the data
volume is `ppe-next2-pgdata`. The database user and names are `ppe2`, `ppe2` and
`ppe2_test`.

```bash
cp .env.example .env
```

Edit `.env` and set at least `API_JWT_SECRET`, which must be 32 bytes or more. You can
generate one with `openssl rand -base64 48`.

```bash
make db-up
```

```bash
make migrate
```

```bash
make seed-admin
```

`make seed-admin` creates the first admin from `API_SEED_USER_*`. Change that password
after signing in, on the **Account** page. Other accounts are added under **Users**, which
only administrators see.

To try the app with data, fill the empty database with demo content:

```bash
make seed-demo
```

`make seed-demo` goes through the same services as the app, as the seed admin. It adds:
- 10 catalogue items, including one without a price and one inactive
- 2 item sets
- 6 employees, one without a shoe size and one without a clothing size (190 cm, so 62 is
  suggested)
- 6 orders over the last four months: three GIVEN (two on paper, one electronically) and
  three ORDERED

It refuses to run if any catalogue items or employees already exist. To seed again, reset
the database first with `make migrate-down && make migrate && make seed-admin`.

Start the API:

```bash
make run
```

The API listens on port 8090. If that port is taken, run `make run API_ADDR=:8091` and
create `web/apps/workwear/.env.local` containing `VITE_API_TARGET=http://localhost:8091`.

The API inserts App Launcher's default tiles when it starts. After pulling changes that add
migrations, run `make migrate` again and restart the API: a running API keeps its old code.

In a second terminal, install the web dependencies:

```bash
cd web && pnpm install
```

Then start the four apps, each in its own terminal, from `web/`:

```bash
pnpm --dir apps/workwear dev
```

```bash
pnpm --dir apps/admin dev
```

```bash
pnpm --dir apps/sim-scan dev
```

```bash
pnpm --dir apps/launcher dev
```

Open every app through the staff app's dev server on 5180, which proxies `/admin`,
`/apps/sim-scan` and `/apps` to the others and `/api` to the Go API. That way they share one
origin and one sign-in, as behind Caddy in production, and no CORS setup is needed:

| App | Address |
|---|---|
| Workwear & Equipment, the staff app | http://localhost:5180/ |
| App Launcher | http://localhost:5180/apps/ |
| Administration (Manage apps is in its menu) | http://localhost:5180/admin/ |
| Scan SIMs | http://localhost:5180/apps/sim-scan/ |

Sign in with the seeded admin. Someone with more than one app who signs in at `/` lands on
App Launcher. Apps in testing (POC, In development) show only to users with the **Testers**
role (given on Administration → Users), after they turn on **Show apps in testing**.

If the `pnpm` on your `PATH` fails, check that `corepack enable` installed pnpm 12, or
put corepack's pnpm 12 directory first on your `PATH`.

`make help` lists every Make target.

## Testing

### Go

```bash
make vet
```

```bash
make test
```

`make test` runs the unit tests only; tests that need Postgres are skipped. To run the
Postgres tests too, create the separate test database once (named `<POSTGRES_DB>_test`)
and then run the full suite:

```bash
make db-test-create
```

```bash
make test-db
```

The Postgres tests truncate tables, each package in a database of its own cloned on
`API_TEST_DB_DSN`'s server (`internal/db/dbtest`), so packages run in parallel; `make
db-test-clean` drops those databases. `make test-db` refuses to run if `API_TEST_DB_DSN`
equals `API_DB_DSN`.

### Web

```bash
cd web && pnpm typecheck && pnpm test && pnpm build
```

### End-to-end

One serial Playwright spec drives the whole order lifecycle through the real UI, the API
and the `_test` database. The setup empties that database first. The suite starts its own
API on port 18090 and Vite on port 5181.

To test the production setup instead, run `make e2e-caddy`: it builds the bundle and serves it
through `deploy/Caddyfile` on port 5181, as CI does, with Caddy from its official image (CI's
pinned version) in Docker. With `caddy` on your `PATH`, `pnpm build` then
`E2E_WEB_SERVER=caddy pnpm e2e` in `web/e2e` does the same without Docker.

```bash
cd web/e2e && pnpm exec playwright install chromium
```

```bash
make e2e
```

Do not run `make e2e` and `make test-db` at the same time, because both use the test
database.

### CI

Every push to `main` and every pull request runs three jobs on `ubuntu-24.04`:
- **Go**: vet, plus tests against a Postgres 18 service.
- **Web**: typecheck, test and build.
- **End-to-end**:
  1. Installs a pinned, checksum-verified Caddy.
  2. Checks that `deploy/Caddyfile` is formatted and valid.
  3. Builds the web bundle.
  4. Runs the Playwright suite against it, served through Caddy.

  The report is uploaded when the job fails.

There is no CD job yet: deployment is manual (see below).

## Configuration

The API reads environment variables, and `.env` is exported by the Makefile. Only
`-addr` and `-seed-admin` are also available as flags. Secrets have no flags.

| Variable | Default | Notes |
|---|---|---|
| `API_ADDR` | `:8090` | Listen address |
| `API_DB_DSN` | — | **Required.** Postgres connection string |
| `API_DB_MAX_CONNS` | `10` | Pool size |
| `API_JWT_SECRET` | — | **Required**, at least 32 bytes |
| `API_JWT_ISSUER` | `ppe-next2` | |
| `API_JWT_TTL` | `15m` | Between 1m and 24h |
| `API_LOGIN_RATE_LIMIT` / `API_LOGIN_RATE_INTERVAL` | `5` / `1m` | Login attempts per client IP |
| `API_TRUSTED_PROXIES` | empty | Comma-separated IPs or CIDRs of reverse proxies, such as Caddy. Requests from these addresses are counted by the client address in `X-Forwarded-For`. Set it when the API runs behind a proxy |
| `API_REQUEST_TIMEOUT` / `API_SHUTDOWN_TIMEOUT` | `10s` / `10s` | |
| `API_ALLOWED_ORIGINS` | empty | Comma-separated CORS origins. Leave empty when the web app is served from the same origin |
| `API_ORG_TIMEZONE` | `Europe/Vilnius` | History date filters and usage time count days in this zone. Timestamps are stored in UTC |
| `API_PUBLIC_BASE_URL` | `http://localhost:5180` | Where the web app is served. Confirmation links are `<this>/confirm/<token>` |
| `API_CONFIRM_TTL` | `168h` | How long a confirmation link stays valid (1m–2160h) |
| `API_SEED_USER_EMAIL` / `_PASSWORD` / `_NAME` | — / — / `Administrator` | Used only by `-seed-admin` |
| `API_TEST_DB_DSN` | — | Test database for the Postgres tests. It must differ from `API_DB_DSN` |

The API checks every setting at startup and exits with a list of problems if any are
invalid.

## Building and deploying

There is no Dockerfile or deployment pipeline yet. A deployment has three parts:
Postgres, the API binary, and the static web build behind one reverse proxy.

1. **Database.** Provision PostgreSQL 18. Apply the migrations with the same Make target,
   pointing psql at the server:

   ```bash
   make migrate PSQL='psql -d postgres://user:pass@host:5432/ppe2 -v ON_ERROR_STOP=1 -q'
   ```

   Each migration runs in its own transaction and is recorded in `schema_migrations`, so
   re-running only applies new files.

2. **API.** Build a static binary. For a Linux server, cross-compile it:

   ```bash
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o api ./cmd/api
   ```

   Run it as a service (for example with systemd) with the environment variables above.
   In production, use a random `API_JWT_SECRET` and set `API_PUBLIC_BASE_URL` to the
   public URL of the web app. With Caddy on the same host, set
   `API_TRUSTED_PROXIES=127.0.0.1,::1`. Otherwise every request reaches the API from
   Caddy's address, and all users share one login rate limit. Leave the API port
   unreachable from outside, so that requests can only arrive through Caddy. Create the first admin once with `./api -seed-admin`, then
   remove the `API_SEED_USER_*` variables. `GET /health` returns 200 once the API is
   serving, which you can use for the proxy or orchestrator health check. The API shuts
   down gracefully on SIGINT or SIGTERM.

3. **Web app.** Build the static bundle:

   ```bash
   cd web && pnpm install --frozen-lockfile && pnpm build
   ```

   Serve `web/apps/workwear/dist/` from the same origin as the API:
   - Proxy `/api/` and `/health` to the API.
   - Serve every other path from `dist/`, falling back to `index.html` for client-side
     routes such as `/history` and `/confirm/<token>`.

   To serve the app under a sub-path, build it with Vite's `--base`, for example
   `pnpm --dir apps/workwear exec vite build --base /workwear/`. The router picks up the
   base path automatically.

   [deploy/Caddyfile](deploy/Caddyfile) is the [Caddy](https://caddyserver.com)
   configuration that does this. It is the same file the CI end-to-end job runs against, so
   CI tests it on every push. Three environment variables adjust it:

   | Variable | Default | Notes |
   |---|---|---|
   | `SITE_ADDRESS` | `localhost` | The public domain, such as `workwear.example.com`. Use `http://host:port` for plain HTTP |
   | `API_UPSTREAM` | `127.0.0.1:8090` | Where the API listens |
   | `WEB_ROOT` | `/srv/workwear/dist` | Where the web build is copied |

   Copy it to `/etc/caddy/Caddyfile`, and set the variables for the Caddy service (for
   example in a systemd drop-in with `Environment=SITE_ADDRESS=workwear.example.com`).
   Then reload Caddy:

   ```bash
   sudo systemctl reload caddy
   ```

   Set `API_PUBLIC_BASE_URL=https://workwear.example.com` so that confirmation links point
   at the site.

Caddy gets and renews a TLS certificate automatically when the site address is a public
domain. The domain's DNS must point at the server, and ports 80 and 443 must be open.
Confirmation links carry a bearer token, and the page sets a `no-referrer` policy, but the
links should still only be served over HTTPS.

**Published apps** (App Launcher phase 3, `docs/specs/app-launcher.md`): Scan SIMs, Import
Documents and Scan Documents are not baked into the web image's site but published as versions
to the files store (`API_FILES_TARGET`), served by the API on their own origin, `API_APPS_URL`
(`https://apps.gavort.nl`, since A15-3c). On the droplet, `make prod-up` publishes the deployed
commit's build to Preview (and to Stable the first time); Stable and Beta move on
Administration → Manage apps → Scan SIMs → Versions and channels. To publish another commit,
fetch it and run:

```bash
make prod-publish APP=sim-scan REF=<commit, tag or branch> CHANNEL=beta
```

Locally, behind Vite, each published app is its own dev server at `/apps/<slug>/`, signed in by
the cookie. To try a build on an apps origin as deployed, set `API_APPS_URL` in `.env` (an origin
of its own, such as `http://localhost:8091`, forwarded to the API with its Host kept, as
`web/e2e/apps-proxy.ts` does) and restart the API; `make publish-app APP=sim-scan` then builds it
and publishes it to `API_FILES_TARGET`.

**Backups:** the order records, confirmation evidence and audit trail exist only in
Postgres. The `backup` service in `docker-compose.prod.yml` backs it up nightly and
administrators see the result on the Backups screen; set an off-server target (a Spaces
bucket) as described in [docs/backups.md](docs/backups.md).

## Further reading

- [CLAUDE.md](CLAUDE.md): architecture notes and conventions for contributors
- [docs/architecture/](docs/architecture/): the context map and architecture decision records
- [docs/domain-service-contract.md](docs/domain-service-contract.md): rules every Go
  domain service follows
- [docs/specs/](docs/specs/): per-service requirements
- [docs/testing.md](docs/testing.md): which tests cover which manual rules
- [web/AGENTS.md](web/AGENTS.md): frontend rules
