# App Launcher

The front door of the company's apps (ADR 0006): every app and shortcut a user's roles
open, as big tiles in groups, at `/apps/` on the staff app's origin. Phases 1 to 3 are
built: the launcher, its tiles kept by the API and managed on Administration's **Manage
apps**, and published apps' versions and channels, served on their own origin
(`API_APPS_URL`, `https://apps.gavort.nl`) since A15-3c. Phase 5's Trials view and Stable
follows deploys went with A15-3c (decided 2026-12-08), and Trials' table `user_version_activity`
with A15-5 (migration 0084). Phase 4 (the sandbox domain) follows
ADR 0006 and `docs/ux/app-launcher.md`.

Code (A15-3c, the foundation's launcher in place of `github.com/remisb/applauncher`): the
module `github.com/remisb/foundation/launcher` (the service), `launcherpg` (schema
`launcher`, migration 0083) and `launcherhttp` (the routes, and `AppsOrigin`, the apps
origin's pages and files); this site's part is `cmd/api/launcher.go` (the configuration,
the tiles as `kit.AppSpec`s, `newLauncher`, the routes mounted by policy) and
`cmd/api/apps-origin.go` (the apps origin, its policies, the old addresses' redirect). The
web: `@remisb/foundation-core` (the wire types, the rules over tiles and channels, the
words in EN, LT and RU) and `@remisb/foundation-react` (`LauncherScreen`, `ChannelStripe`),
installed from `remisb/foundation` at a tag, `web/packages/launcher` (`@ppe/launcher`: them
bound to this site's session, language, routing and group names, with PPE's own
`AppFrame`, `SignedIn`, the icons and the published apps' tooling), the app
`web/apps/launcher` (the sign-in gate around `LauncherScreen`) and Administration's
`routes/apps.tsx`. Terms: `docs/ubiquitous-language.md` §13. How people use it, how a new
app is built for it, and a critique: `docs/ux/app-launcher-handbook.md` (written for
applauncher; its routes and addresses are this spec's now).

## The tiles

`launcher.apps` (schema `launcher`, migration 0083, launcherpg's SQL with this site's
foreign keys to `users`): one row per tile, in `position` order. The launcher knows no
site: `launcherConfig` (`cmd/api/launcher.go`) gives it the languages (EN, LT, RU), the
groups, the pictures and the apps origin; the registry (`launcherRegistry`: PPE's actions,
launcherpg's migrations and `launcherSpecs`) gives it the actions an audience may name and
the tiles the code declares. Its events go on the audit trail (`audit.Auditor`, in the
change's transaction) as the foundation's `launcher.*`, entity `launcher.app`. The API
brings the tiles in line with the code at start-up (`EnsureDefaults`), and Postgres tests
and e2e get them back after emptying the database (`TRUNCATE users CASCADE` reaches them
through the users keys). **Code owns a tile until an administrator changes it**: a missing
one is inserted, last; one no administrator has touched (`updated_by` NULL) takes the
code's fields when they differ, recorded as `launcher.app_changed` (and
`launcher.app_audience_changed`) by the system; one an administrator edited, moved or
switched is never overwritten (Manage apps shows it as *changed here*), and one the code
owned and no longer declares is retired. So a tile renamed in `cmd/api/launcher.go`
reaches every installation where no one changed it, and is audited.

**Audiences** name the registry's actions, PPE's permission keys: an audience naming
another is refused (422 `launcher.invalid`), as a key from before A11-1 is. A role's
audience changes in the audit log keep the keys they were made with. Tiles are never
deleted: **Retired** takes one away from everyone. **Admin does not imply Preview** here:
PPE registers `launcher.app.admin` and `launcher.app.preview` itself (the catalogue's), not
`launcher.Module`, so an administrator who is not a tester sees no app in testing and opens
no version by its own address (`@<version>`).

A tile: a **slug** (`kit.AppSlug`, `^[a-z][a-z0-9-]{1,30}$`, set once; `assets`, `files`
and `api` are reserved, `launcher.ReservedSlugs`), a **kind** (app or shortcut, set once),
a shortcut's **app**, names in EN, LT and RU (1–60 characters each), a **group**, an icon
from a fixed list (`launcherConfig`'s Icons, `APP_ICONS`), a colour white text passes 4.5:1
against, **where it runs** (here: a path on this site; linked: an https address; published:
on the apps origin, its address empty; a shortcut's is its app's, here or published, with a
path inside it), a **stage** (Live, Pilot, POC, In development, Retired) and **who sees it**
(any of some actions, and all of others; none: everyone signed in).

The code's tiles (`launcherSpecs`):

| Tile | Kind | Group | Opens | Seen by (any of) |
| --- | --- | --- | --- | --- |
| Workwear & Equipment | app | Workwear & PPE | `/` | every signed-in user |
| Dashboard | shortcut | Workwear & PPE | `/` | `dashboard.overview.read`, `dashboard.manager.read`, `dashboard.employee.read` |
| Create Order, Orders, Employees, Help | shortcuts | Workwear & PPE | their screens | every signed-in user |
| SIM Cards | shortcut | Company Assets | `/assets/sim-cards` | `asset.sim.read` |
| Equipment | shortcut | Company Assets | `/assets/equipment` | `asset.equipment.read` |
| Scan SIMs | app, Pilot, published | Company Assets | `<API_APPS_URL>/sim-scan/` | `asset.sim.write` |
| PPE Crew | app, Pilot, linked | People & Crew | `https://crew.167.71.68.195.sslip.io/`, a new tab | `dashboard.overview.read`, `dashboard.manager.read` |
| Administration | app | Administration | `/admin/` | `ADMINISTRATION_PERMISSIONS` |
| Import Documents | app, POC, published | People & Crew | `<API_APPS_URL>/docs-import/` | `personnel.document.write` |
| Scan Documents | app, POC, published | People & Crew | `<API_APPS_URL>/docs-scan/` | `personnel.document.write` |

- A tile is seen by a user who holds its actions. Seeing is not doing: inside an app, the
  API's permissions decide.
- A **linked** app is another site with its own sign-in: it opens in a new tab.
- A **POC** or **In development** tile is seen only by holders of **See apps in testing**
  (`launcher.app.preview`, the built-in **Testers** role), and shown only when they turn on
  **Show apps in testing**. A shortcut is seen only when its app is.
- A **published** app's spec declares its `Actions`: what its app token may do at most
  (A15-2), its user's grants still deciding; its build's `app.json` names the same
  (`TestPublishedAppsDeclareTheirActions`). A published tile an administrator added has no
  spec, so it hands over nothing and publishes nothing.
- `GET /api/v1/launcher` answers the signed-in user's tiles (with the address each opens: a
  published app's on the apps origin, on a tester's chosen channel), their pins and
  `preview`; an app token may not read it.

## Manage apps

Administration's **Manage apps** (`/admin/apps`, `/admin/apps/<slug>`; `launcher.app.admin`,
Administrator's; in More on a phone): every tile in order, retired ones dimmed, each opened
beside the list with its facts (who keeps it: the code, or Manage apps), **Move earlier** /
**Move later**, a published app's **Versions and channels**, its **Feedback** (an app's) and
**Changes**. **Register app** and **Edit** open one form: kind and slug (register only; the
slug follows the English name until typed), names, app or where it runs, address, group,
stage, picture, colour and who sees it. A published app stays published (its builds are the
code's); a new tile is here or linked. "Every one of these" (`all_of`) is kept as it is.

| Route | Permission | Audit event |
| --- | --- | --- |
| `GET /api/v1/launcher/apps`, `GET /api/v1/launcher/apps/{slug}` | `launcher.app.admin` | |
| `POST /api/v1/launcher/apps` | `launcher.app.admin` | `launcher.app_registered` |
| `PUT /api/v1/launcher/apps/{slug}` (every field but slug and kind) | `launcher.app.admin` | `launcher.app_changed`, `launcher.app_audience_changed`; none when nothing changed |
| `POST /api/v1/launcher/apps/{slug}/move` `{before}` (`''`: last) | `launcher.app.admin` | `launcher.app_moved` (its place before and after) |
| `GET /api/v1/launcher/apps/{slug}/feedback` | `launcher.app.admin` | |
| `GET /api/v1/launcher/apps/{slug}/releases`, `PUT …/channels/{name}` | `launcher.app.admin` | `launcher.channel_moved` |
| `GET /api/v1/audit-events/apps/{id}` | `launcher.app.admin` | (a tile's Changes: `app.*` before A15-3c, `launcher.*` since) |
| `GET /api/v1/launcher`, `PUT /api/v1/launcher/pins` `{slugs}`, `POST /api/v1/launcher/feedback`, `PUT /api/v1/launcher/channels/{slug}` | signed in (no app token) | |
| `GET /api/v1/launcher/app` | an app token (`forApps`) | |

The routes are launcherhttp's, mounted under `/api/v1` by their policies on this API's
router (`registerLauncherRoutes`): an action is a permission (`rt.restricted`), Apps a route
for app tokens (`rt.forApps`), none any signed-in user (`rt.authenticated`), so this API's
gate (the sign-in, the CSRF header, the permission) runs first and `TestRoutePolicy` pins
them. **Their errors are problem+json** (RFC 9457: `title`, `detail`, `code`, `errors`;
invalid input is 422), which `@ppe/api-client` reads as it reads `{"error"}`. Audit events
are of entity type `launcher.app` (before A15-3c `app`), in the Audit log's Settings area,
named by the tile's English name.

## Pins and feedback

- **Pins** are the user's (`launcher.pins`), on every device: `PUT /api/v1/launcher/pins`
  replaces them, in order, each a tile the user sees, at most 50. Saving pins or a channel
  choice that fails puts them back as they were and says so (**Your pins could not be
  saved.**, **Your choice of version could not be saved.**). **Recent** apps stay on the device
  each user's alone (the foundation's `launcher:recent:<user id>`, as `LauncherScreen` gets the
  user's id; v0.20.1; App Launcher drops PPE's old marker `launcher:recent:user`). A deleted user's pins go, and their feedback keeps its rating alone
  (`ForgetUser`, called after the user's delete).
- **Feedback** (`launcher.feedback`): from an app's ⋯ in the launcher, **Works well**,
  **Confusing** or **Something broke**, with what they were trying to do (at most 2000
  characters), sent with the device (by the window's width) and the language. Only on an
  app the user sees (else 404), and with the version their tile opened. Read on Manage apps,
  newest first, with who sent it.

## Apps by name in records

Each app sends its slug as `X-PPE-App` (`workwear`, `admin`, `launcher`, `sim-scan`,
`docs-import`, `docs-scan`). The API records it as the request's source when it is one of
the first three or an app the code declares (`isLauncherApp`, from `launcherSpecs`), else
`api`; an app token's request is its app's whatever the header says. The
audit trail, the security log, System's error list and Usage keep any slug-shaped source
(migration 0042). The apps name a source by `@ppe/audit`'s words, else by the app's name
from the user's launcher list (`setAppNames`), else its slug.

## Several apps, or one

`hasSeveralApps(tiles)` (`@remisb/foundation-core`): more than one **app** (shortcuts aside) among the user's tiles.

- **Landing.** Someone with several apps who signs in with the form at the staff app's start
  (`/`) goes to `/apps/` (`ApiProvider`'s `onSignedIn`, which asks `GET /api/v1/launcher`,
  `apps/workwear/src/main.tsx`); the staff app shows *Checking your sign-in* until it knows. A deep link, a reload of a
  signed-in page, a sign-in in another app, and anyone with one app (the employee role,
  Equipment Assignments) stay where they are (decision D10). `/apps/` works for everyone.
- **The way back.** No app gains a row (decision D12): an **Apps** entry sits in each app's
  own menu, for users with several apps: in the staff app the phone's More panel and the
  rail's or sidebar's foot, in Administration the same places, in Scan SIMs an icon in its
  frame (`several`, by its token, on the apps origin). The staff app's ⌘K lists the other apps
  and App Launcher by name (group *Apps*).

## The launcher

- Sign in, the gates, Confirm your password, theme and density are `@ppe/app-shell`'s; it
  shares the staff app's sign-in, so signing in or out there does so everywhere.
- **Search** narrows the tiles by name, app or group in the language in use, ignoring case
  and Lithuanian and Russian marks; Enter opens the first. ⌘K, Ctrl+K or `/` puts the cursor
  in it.
- **Pinned** tiles first (the API's), then **Recent** apps (the last six opened, per user on
  the device: `localStorage` `workwear.launcher.<userId>`), then the groups. A tile the user
  no longer sees drops out of both.
- The foundation's `LauncherScreen` (A15-3c), with this site's groups, pictures, words, mark,
  account link, dates and errors: one page at every width, the header (the mark, **Apps**,
  the account and Sign out), the search, then the tiles; groups are headings on the page.
  Tiles are drawn as a till's buttons (`look="squares"`, foundation-react 0.13.0, WARE-64; rows
  between A15-3c and it): each a square in its colour with its picture, name and badges (the
  stage, a chosen channel), a linked site's mark, ⋯ in the corner; three a row on a phone, four
  on a tablet, six to eight on a desktop. Recent is a line of chips. A tile is pinned from ⋯.
- **⋯**, or a right-click on a tile, opens a dialog: where it runs (*On this site, with your
  sign-in*, *Another site, with its own sign-in* or *An address of its own, with your
  sign-in*), its stage, its address, **Open** and **Pin** / **Unpin**, for an app
  **Feedback**, and for a tester's published app **Versions** (below).
- A tile's badge (its stage, its channel) is read apart from its name, after a hidden comma,
  by the foundation's screen since v0.20.1 (Chrome names the link `Scan SIMs , Pilot`).

## Serving

`deploy/Caddyfile` serves App Launcher's build at `/apps/` and `/apps/assets/*` on the staff
origin (`LAUNCHER_ROOT`, baked by `web/Dockerfile`) with the staff app's
Content-Security-Policy; every other `/apps/…` address goes to the API, which sends a
published app's old address on (below). In development the staff app's Vite server
proxies `/apps` to the launcher's (port 5186, `VITE_LAUNCHER_TARGET`); e2e runs it on 5187.

## Published apps: versions and channels

An app on this site may be **published** (ADR 0006, phase 3): built with Vite's
`base: './'` and an `app.json` (`{"slug", "profile", "actions", "devPort"}`, from its
`public/`) in its `dist/`, each build a **version** that never changes, and **channels**
that point at versions. Scan SIMs, Import Documents and Scan Documents are; every other app
keeps its fixed address. Since A15-3c a published app runs on **its own origin**
(`API_APPS_URL`, `https://apps.gavort.nl`), where the staff origin's session cookie never
comes: it signs in by an app token its user's session hands over (A15-2, `@ppe/app-shell`'s
`TokenApiProvider`, A15-3b), capped to the actions its tile's spec declares.

**A published app is found from its manifest**: every `web/apps/<slug>` with a
`public/app.json` (`@ppe/launcher`'s `published-apps.ts`, which also checks the slug is the
folder's and that no two share a port, nor one of the fixed apps': `fixedApps`). The
Makefile's `PUBLISHED_APPS`, the web image (each published app's `dist/` at
`/srv/build/<slug>`), the staff app's dev proxy and e2e read it. The API takes only `slug`,
`profile` and `actions` (and ignores `devPort`), refusing any other field. **`make new-app
SLUG= NAME= [NAME_LT= NAME_RU=]`** starts one (`new-app.ts`): `web/apps/<slug>` from
`web/templates/published-app` with the next free even `devPort` from 5188, and its tile in
`launcherSpecs` above the marker line, published, in POC (Testers only), its `Actions`
Item Sets' read until replaced by what its screens call (in `app.json` too). CI's web job
runs `pnpm check:new-app`: an app started from the template must typecheck, pass its tests
and build.

- **Storage** (migration 0083, launcherpg's 0002): `launcher.versions` (app, version
  `YYYY.MM.DD-<commit>`, profile, commit, files, bytes, published, by whom: nobody for a
  deploy's), `launcher.version_files` (each file's path, type, size and SHA-256),
  `launcher.channels` (app, `stable`, `beta` or `preview`, version) and `launcher.choices`
  (a tester's channel per app). The files are in the **files store** (`API_FILES_TARGET`, the
  Spaces bucket) under `launcher/<slug>/<version id>/…`, through the foundation's
  `files.Open`. Events `launcher.version_published`, `launcher.channel_moved`,
  `launcher.versions_pruned` (applauncher's `app.version_published`, `app.channel_moved`,
  `app.versions_pruned` still read in older trails). Versions from before A15-3c were not
  carried over: the deploy published each app's build again.
- **Channels.** Stable is seen by whoever sees the tile, Beta and Preview by testers
  (`launcher.app.preview`). **The audience decides who sees a channel and is sent to it,
  not who may open it**: the pages and files are public (the data behind them is the API's,
  by permission and the token's cap), so anyone with a channel's or a kept version's address
  can load that build. Do not put anything in a build that its audience alone may see. An
  app's own screen may not be named `~stable`, `~beta`, `~preview` or start with `@`.
- **Profiles.** `app.json` names its profile: `standard` or `device` (WebAssembly, workers
  from its own files and `blob:`, media from `blob:`, the camera). Each profile's policy is the
  foundation's (`launcherhttp.DefaultPolicies`: the app's own files, the API's origin to call
  and load pictures from, no framing, no form posts) with the theme script allowed by its hash
  (`appsPolicies`, `cmd/api/apps-origin.go`; `TestAppsPoliciesAllowTheTheme` and each app's
  `csp.test.ts`); a version whose profile has no policy answers 404, never another's.
- **Addresses** on the apps origin (`launcherhttp.AppsOrigin`, `appsOrigin` in `routes()`:
  a request whose host is `API_APPS_URL`'s, inside `Recoverer` and `observe`, before CORS
  and the sign-in): `/<slug>/` opens Stable, `/<slug>/~beta/` and `/<slug>/~preview/` a
  channel, `/<slug>/~stable/` Stable on purpose (a tester is not sent on to their choice),
  `/<slug>/@<version>/` one version; anything after is the app's own screen. A page is the
  version's `index.html` with its `./` links made `/files/<slug>/<version>/…` and the meta
  tags `app-mount`, `app-files`, `app-version`, `app-channel` and `app-api` (the API it signs
  in to, `API_PUBLIC_BASE_URL/api/v1`), `no-cache`, an `ETag`, the profile's policy,
  `nosniff`, `no-referrer` and `same-origin` opener policy; a file is cached for a year. A
  page has the request timeout, a file none, nor the server's write deadline (the readers are
  many megabytes). Nothing of the API answers on that host, nor any address whose first
  segment is not a published app's or `files` (404; launcherhttp itself redirects only a valid slug since v0.20.1). Caddy proxies the whole site to the API and sets no policy
  there (`TestCaddyLeavesTheAppsToTheAPI`). `assets`, `files` and `api` are reserved slugs.
  **A published app's old address** on the staff origin (`/apps/<slug>/…`, a bookmark, the
  installed home-screen app's start) answers 302 to the same on the apps origin
  (`registerPublishedAppRedirect`; 302, not 301, so a rollback can serve the apps here again).
- **In the app.** `@ppe/routing`'s `basePath`, `filesBase`, `appVersion` and `appChannel`
  read the meta tags (else Vite's `BASE_URL`); `appApi` and `staffOrigin` make the staff apps'
  links absolute. Without `API_APPS_URL` (development) a published app's tile opens
  `/apps/<slug>/` on this site (`launcherAppsURL`), Vite's dev server. `@ppe/launcher`'s `AppFrame` reads its view of the launcher by its token
  (`GET /api/v1/launcher/app`: `several`, `preview`, the app's channels and the tester's
  choice): the way to App Launcher is its `several`; it sends a tester who opened Stable on to
  the channel they chose, on the same screen (`chosenHref`), and a page on an address its user
  is not given (a channel, a version) back to `~stable`, as it does when the view cannot be
  read (`mayStay`, fail closed); it shows the foundation's `ChannelStripe` off Stable (the
  channel and version, a switch between channels, **Back to Stable**). In development (Vite,
  the staff origin, the session cookie) it reads the user's launcher instead and shows no
  stripe. A user whose tile it is not (its audience, or a POC for a non-tester) gets no
  token: the hand-over sends them to App Launcher.
- **Publishing.** `api -publish-app <slug> -version <v> [-channel <name>] [-from-commit
  <sha>]` (`launcher.Service.Publish` as the system) reads a tar of `dist/` on standard input
  (at most 2000 files and 100 MB), needs `API_FILES_TARGET`, and refuses a build that is not
  a published app the code declares, whose `app.json` is another's or asks for an action its
  spec does not declare, whose `index.html` has no `</head>` or links a file from `/` (it must
  be built relative). Its files go to the store, then the version is recorded and the channel
  pointed at it; the first version of an app becomes Stable too. Publishing a recorded version
  again only points the channel, and puts back files the store lost. `make prod-up` publishes
  each app in `PUBLISHED_APPS` from the image's `/srv/build/<app>` to Preview (and Stable for
  an app with none), not from a checkout with local changes or from a web image built from
  another commit, then runs `api -prune-apps`; `make prod-publish APP= REF= [CHANNEL=]` builds
  the app at a git ref (`deploy/build-app.sh`); `make publish-app APP= [CHANNEL=]` publishes a
  local `pnpm build` to the development files store.
- **Who chooses.** A tester's tile carries the app's channels; `PUT
  /api/v1/launcher/channels/{slug}` `{"channel"}` keeps their choice (`stable` removes it). The
  launcher opens the tile on the chosen channel; its **Versions** tab lists the channels with
  their versions and dates.
- **Manage apps.** A published app has **Versions and channels**: each version (its profile,
  files and size, commit) has **Make Stable**, **Make Beta** and **Make Preview** (promoting,
  or rolling back by making an older one Stable again). While Preview has a newer version than
  Stable a note says so; after `overview.StableBehindAfter` (3 days) Administration's Overview
  does too (`stable_behind`, `launcher.Service.StableBehind`).
- **Pruning.** The upkeep and `api -prune-apps` remove, per app, the versions no channel
  opens beyond the newest five (`launcher.KeepVersions`), with their files
  (`launcher.versions_pruned`, the system's).
- **Development.** Vite serves each published app at `/apps/<slug>/` behind the staff app's
  dev server, signed in by the cookie, as before. e2e runs them as their builds on the apps
  origin in both modes (`localhost:18096`, the same site as the staff origin's
  `localhost:5181`: the session cookie is SameSite=Strict; `web/e2e/apps-proxy.ts` with Vite,
  Caddy's apps site behind Caddy), published by global setup, and drives the hand-over, Beta
  for a tester, Back to Stable, Make Stable and its roll-back.
- **Backups.** Published builds are in the files store, which is not in the database backup
  (`docs/backups.md`); they are rebuilt from git, and publishing a recorded version again
  writes its missing files.
