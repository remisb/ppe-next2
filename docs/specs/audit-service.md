# Audit service

The trail of every recorded change, and the **Audit log** that reads it: Administration's
screen of every change (`audit.event.read`), and the **Changes** section of an employee, a
catalogue item and an order in the staff app. Phase 1 of
[admin/audit-analytics-monitoring.md](../admin/audit-analytics-monitoring.md).

## What is recorded

`internal/audit` is infrastructure, not a domain: each domain service builds its events and
its repository calls `audit.Insert` (or `InsertAll`) inside the transaction that makes the
change. An event exists exactly when its change committed. The table is append-only
(migration `0002`, a trigger refuses UPDATE and DELETE).

`audit_events(id, actor_user_id, event, entity_type, entity_id, occurred_at, before, after,
request_id, session_id, source)`:

- `before` and `after` hold the changed fields only. A created record has no `before`; a
  deleted, activated or deactivated one usually has neither.
- `request_id`, `session_id` and `source` were added by migration `0023`. They are NULL on
  older rows, meaning "not recorded".
  - `request_id` is the request's `X-Request-ID`, made by the API for every request
    (`cmd/api/request.go`); a client's own value is ignored.
  - `session_id` is the sign-in (`identity.sessions.id` since A12-4b, `user_sessions.id`
    before) of the request. There is no foreign key: the event outlives the session.
  - `source` is one of:
    - `workwear`, `admin` or another registered app's slug (`launcher`, `sim-scan`,
      `docs-import` …): the `X-PPE-App` header that `@ppe/api-client` sends, when it names
      an app App Launcher knows (migration 0042 widened the CHECK to any slug).
    - `public_link`: a `/api/v1/confirmations/` route.
    - `api`: any other client.
    - `system`: work done without a request, such as seeding.
- The HTTP layer puts these on the request's context (`audit.WithRequest`), and `audit.Insert`
  reads them from the context the repository writes with. **Domain services never read
  them**; they only pass their context on.

### The foundation's modules (`kit.Auditor`)

A module of `github.com/remisb/foundation` records its changes through `kit.Auditor`
(`Record(ctx, tx, events...)`). PPE's is `audit.Auditor` (A11-7, `internal/audit/auditor.go`):
it writes each `kit.Event` into `audit_events` with `audit.Insert`, so the row, its seal, the
purge and the Audit log are those of any other event. The foundation's own `auditpg` is not
used: it writes another table.

- **Its transaction:** `Record` needs the change's transaction and refuses none (`nil`), so an
  event still exists exactly when its change committed. Events are written in order; the first
  that fails stops it, with Postgres's error wrapped (a 23503 still reaches the repository's
  `translate`).
- **What it refuses**, before writing any of the batch, as the foundation's own Auditor does: a
  name that is not `<module>.<event>`, no entity type, no actor (`Principal.Kind` empty); and a
  user's, API token's or app token's principal with no user behind it, or a principal kind
  `kit` does not name.
- **The actor:** `actor_user_id` is the principal's **user** (`Principal.UserID`): a
  session's user, an API or app token's owner; for a user principal without `UserID`, its own
  `ID`. It is never a token's or a service's `ID`. A system or service principal records none.
- **The rest:** `Name` is `event` and `At` is `occurred_at`; a missing id gets a new one and a
  missing time the Auditor's clock's (`Auditor.Now`), else the current time in UTC to the
  microsecond. An empty `before` or `after`, or the JSON literal `null`, is NULL. `request_id`, `session_id` and `source` come from the request's context, as for
  `Insert`, so an event recorded outside a request reads `system`.
- **Who uses it:** App Launcher (`cmd/api/launcher-routes.go`, `launcherAudit`) records its
  `app.*` events through it; PPE's own domains keep calling `audit.Insert`. A module's event
  names still go into `audit.Events()` and `AUDIT_EVENTS`.

### Events

The catalogue is `audit.Events()` (`internal/audit/events.go`), in the Audit log filter's
order. `TestEveryDomainEventIsKnown` (`cmd/api`) keeps it equal to the domains' `Event*`
constants. `TestWebClientListsTheEvents` keeps it equal to `AUDIT_EVENTS` in
`@ppe/api-client` (`audit.ts`), which the apps' words are typed against.

| Area | Entity type | Events | Payload |
| --- | --- | --- | --- |
| `users` | `user` | `user.created`, `user.updated`, `user.roles_changed`, `user.activated`, `user.deactivated`, `user.password_changed` (by its user), `user.password_reset` (by an administrator), `user.second_factor_reset` (the authenticator app cleared: by the reset command, no actor, A12-5b; by an administrator, A12-5c), `user.deleted` | created: name, email, role_ids, is_active; updated: the changed name, email or language; passwords and the second-factor reset: none |
| `users` | `role` | `role.created`, `role.updated`, `role.deleted` (until A12-2a) | name, description, permissions |
| `users` | `access.role` | `access.role_created`, `access.role_updated`, `access.role_deleted`, `access.builtin_synced` (the foundation's `access`, since A12-2a, through `audit.Auditor`) | key, name, description, actions |
| `users` | `access.grant` | `access.grant_added`, `access.grant_removed` (a user given or taken a role; `user.roles_changed` beside them) | principal, role_id, scope; named "role → user" |
| `employees` | `employee` | `employee.created`, `employee.updated`, `employee.sizes_changed`, `employee.deleted`, `employee.merged`, `employee.merged_away`, `employee.marked_distinct` (migration 0052), `employee.photo_added`, `employee.photo_uses_changed`, `employee.photo_default_changed`, `employee.photo_removed` | updated: the changed first and last name, code and preferred language, and `notes_changed: true` (never the notes text); sizes as before; merges and Not the Same Person: [employee-service.md](employee-service.md) "Duplicates and merging"; photo events: `photo_id` with the file's name, type, size, hash and uses (uses_changed: before and after) |
| `employees` | `employee` | `personnel.document_recorded`, `personnel.document_superseded`, `personnel.document_updated`, `personnel.document_shown`, `personnel.document_removed`, `personnel.employment_ended`, `personnel.employment_end_cleared`, `personnel.hold_set`, `personnel.hold_cleared`, `personnel.file_shredded` (migration 0048, ADR 0007) | on the person's employee record: the document's kind, issuing state and dates, never a number, code, name or image from it ([personnel-service.md](personnel-service.md)) |
| `catalogue` | `catalogue_item` | `catalogue.created`, `catalogue.updated`, `catalogue.price_changed`, `catalogue.activated`, `catalogue.deactivated`, `catalogue.deleted` | updated: the changed name, details, picture (with the size group it brings; before migration 0036 the item's own size group), display rank, supplier (`supplier_id` and `supplier`, its name then; migration 0054); price events: purchase and accounting price, currency, service period (events before migration 0021: `unit_price_cents`) |
| `catalogue` | `catalogue_picture` | `catalogue.picture_changed` (migration 0036) | `icon` and `size_group`, before and after |
| `catalogue` | `supplier` | `supplier.created`, `supplier.updated`, `supplier.deleted` (migration 0054; [supplier-service.md](supplier-service.md)) | created: every field but the notes; updated: the changed ones and `notes_changed: true`; deleted: `code` and `name`. The Audit log names a supplier by its name |
| `item_sets` | `item_set` | `item_set.created`, `item_set.updated`, `item_set.deleted` | name, description, active, lines (`catalogue_item_id`, `default_quantity`), the changed ones on update |
| `orders` | `order` | `order.ordered`, `order.confirmation_link_created`, `order.confirmation_link_opened` (the employee's first opening, no actor, migration 0027), `order.given`, `order.deleted`, `order.employee_merged` (Merge Employees moving it, written by the employee domain, migration 0052) | as before; opened has none; merged: before/after `employee_id` |
| `assets` | `asset` | `asset.registered`, `asset.updated`, `asset.status_changed`, `asset.given`, `asset.returned`, `asset.marked_not_returned`, `asset.signed_copy_uploaded`, `asset.form_printed`, `asset.activation_email_prepared`, `asset.blocking_email_prepared`, `asset.sim_codes_changed`, `asset.sim_codes_shown` (migration 0041, never the codes) ([asset-service.md](asset-service.md)) | registered: the asset's details (never its comment); updated: the changed ones and `comment_changed: true`; status: `connection_status`; given, returned, marked: `assignment_id`, `employee_id`, `employee_name`, and `given_date` with `document_hash`, `returned_date` or `whereabouts`. The Audit log names an asset by its inventory number |
| `settings` | `settings` | `settings.company_changed` (migration 0039), `settings.supplier_chat_changed`, `settings.sim_providers_changed`; `settings.default_sim_provider_changed` (recorded from migration 0031 until 0033, still read) | supplier chat as before; SIM providers: `providers` (the list), `default_provider` (`''` for none) and `default_non_return_value_cents` (cents or `null`, from migration 0034) and `default_plan` (`''` for none, from migration 0035); the old default provider: `provider`; company: `name` |
| `settings` | `settings` | `settings.ai_changed`, `settings.ai_key_set`, `settings.ai_key_removed` (migration 0051) | Settings → AI ([ai-usage-service.md](ai-usage-service.md)); never the key |
| `settings` | `app` | `app.registered`, `app.changed`, `app.audience_changed`, `app.moved`, `app.version_published`, `app.channel_moved`, `app.versions_pruned`; `app.channel_changed` (named variants, until migration 0047, still read) | App Launcher's tiles and published versions ([app-launcher.md](app-launcher.md)); the Audit log names a tile by its English name |
| `settings` | `mail_template` | `mail_template.changed` (migration 0040; [mail-template-service.md](mail-template-service.md)) | `recipient`, `cc`, `subject`, `body`, before and after; the entity id is `mailtemplate.EntityID(key)` |
| `employees` | `employee` | `competence.qualifications_changed` (migration 0093, ADR 0011; [qualification-service.md](qualification-service.md)) | before `qualifications_removed`, after `qualifications_added` (each left out when none) and `topology_version`; shown to readers of qualifications only |
| `settings` | `qualifications_topology` | `competence.topology_published`, `competence.topology_draft_discarded` (WARE-80), `competence.topology_lock_taken_over` (WARE-82: before the version, the item and `held_by_user_id`, hidden; after the item; [qualification-topology-service.md](qualification-topology-service.md)) | published: before `version` (replaced), after `version`, `changes` (kind, item, fields, holders, affected), `cards_to_fix`; discarded: before `version`, `changes`; one entity id, `topology.AuditEntityID` |
| `audit` | `audit_log` | `audit.exported` (by its actor), `audit.purged` (by the system) | exported: the format, from, to and the filters given; purged: `older_than` (the first day kept) and `rows` |
| `security` | `access_review` | `access_review.completed` | after: how many `users`, `active_users`, `administrators`, `dormant` and `no_sign_in` accounts there were; a fresh entity id per review (`docs/specs/security-service.md`) |

**One save can record several events.** An employee edit can record `employee.updated`
and `employee.sizes_changed`. An item edit can record `catalogue.price_changed`, an
activation event and `catalogue.updated`. A user edit can record `user.updated`,
`user.roles_changed` and an activation event. Each event names one kind of change. The
mutations return `[]audit.Event`.

A save that changes nothing records nothing.

Sign-ins and sessions are not audit events: they are the security log
(`identity.auth_events` since A12-4b, which the foundation's identity writes; ADR 0003),
shown on Security.

**Not recorded yet:**
- writes the data sync makes directly in the database as the sync user (migration `0011`).
  It should import through the API instead.

## API

| Route | Permission | Notes |
| --- | --- | --- |
| `GET /api/v1/audit-events` | `audit.event.read` | the Audit log, newest first, a page at a time |
| `GET /api/v1/audit-events/{id}` | `audit.event.read` | one event (single object, 404 on miss) |
| `GET /api/v1/audit-events/employees/{id}` | any signed-in user | an employee's Changes |
| `GET /api/v1/audit-events/catalogue/{id}` | any signed-in user | a catalogue item's Changes |
| `GET /api/v1/audit-events/item-sets/{id}` | `catalogue.item_set.read` | an item set's Changes (Item Sets, under each set's ⋯) |
| `GET /api/v1/audit-events/orders/{id}` | any signed-in user | an order's Changes |
| `GET /api/v1/audit-events/assets/{id}` | any signed-in user | an asset's Changes, its assignments' events included |
| `GET /api/v1/audit-events/users/{id}` | `identity.user.read` | a user's Changes |
| `GET /api/v1/audit-events/apps/{id}` | `launcher.app.admin` | an App Launcher tile's Changes (Manage apps) |
| `GET /api/v1/audit-events/integrity` | `audit.event.read` | the seals, stamps, retention and purges, and the latest Verify, for the Audit log's Seals panel |
| `POST /api/v1/audit-events/verify` | `audit.event.read` | Verify now (below) |
| `GET /api/v1/audit-events/export` | `audit.event.export` | Export (below) |

**Changes routes:**
- They ask the record's own service first, so a record that does not exist or is deleted is
  a 404, as its page is.
- They return the newest `audit.HistoryLimit` (100) events, as a list.
- They sit under `/audit-events/` because `/employees/{id}/…` would clash with
  `/employees/by-name/{q}` in ServeMux.
- Each takes the permission that opens the record, not `audit.event.read`: whoever can open an
  employee can see who changed them.
- An employee's Changes show only what the reader may see (`employee.Sight`), and include
  those of the records merged into it. An asset's include its assignments' events; an
  equipment item's need `asset.equipment.read`.

**List:** `GET /api/v1/audit-events?area=&event=&actor=&entity_type=&entity_id=&from=&to=&after=&page_size=`.
- It is a filter. No match is `200 {"events": [], "next": null}`.
- Its filters combine freely, so it uses query parameters, the contract's exception for
  paged search lists (as `GET /api/v1/orders`).
- An unknown parameter, a repeated one or a malformed id is 400. An unknown area, event or
  entity type, an entity id without its type, or a type outside the area is 400 too.
- `from` and `to` are inclusive days in `API_ORG_TIMEZONE`. `to` before `from` is 400.
- `page_size` is 1–200, default 50.
- Paging is keyset on `(occurred_at, id)`. `next` is an opaque cursor that `after` takes,
  and it is null on the last page.

**Entry** (`audit.Entry`):
- The stored row, plus `area`.
- `entity_label`: the record's name now. That is an employee's full name, an item, set, user
  or role name, an order's record number, an asset's inventory number, a catalogue picture's
  icon, a mail template's use case key or an App Launcher tile's English name. Deleted
  records keep it, with `entity_deleted: true`.
- `actor_name`: the user's current name.
- `session_user_agent`: from `identity.sessions` while that row is kept (identity's purge
  deletes it 30 days after the sign-in ended). The sign-ins migration 0079 did not copy are
  there too, ended, since 0080.

Indexes (migration `0023`): `(occurred_at DESC, id DESC)`, `(actor_user_id, occurred_at
DESC, id DESC)` and `(event, occurred_at DESC, id DESC)`, beside `0002`'s
`(entity_type, entity_id, occurred_at)`.

## Seals and Verify (migration 0026)

The append-only triggers stop honest mistakes. They do not stop someone who can switch
them off. Seals make such a change visible.

- **Sealing.** After each UTC day ends, plus an hour's grace (`SealGrace`), the hourly
  upkeep (`cmd/api/jobs.go`) hashes that day's events in `(occurred_at, id)` order into
  `audit_seals(day, rows, hash, prev_hash, sealed_at)`:
  - Each row's canonical form is a JSON array of every column, with `before` and `after` as
    Postgres prints `jsonb` and the time in UTC to the microsecond.
  - `hash` is SHA-256 over the previous seal's hash, the day, the count and the rows'
    digest.
  - A day without events is sealed too, so the chain has no holes. The first seal is the
    day of the oldest event.
  - With several instances, a second seal of a day is refused by its primary key
    (`ErrSealed`), and that instance stops.
- **`audit_seals` and `audit_purges`** are append-only like the trail.
- **Verify** (`Service.Verify`, the hourly upkeep, `POST /api/v1/audit-events/verify`, or
  `api -verify-audit`, which prints the result as JSON for the restore drill) recomputes
  every seal, oldest first. It reports the first day that differs:
  - `rows`: an event added or removed;
  - `hash`: an event altered;
  - `chain`: a seal does not follow the one before;
  - `gap`: a seal is missing.
- It also counts the events since the last sealed day, not yet sealed. The latest result is
  kept in memory and recorded with each upkeep run (`upkeep_runs`): a process reads the newer
  of its own and the last run's, so the API knows of a mismatch when the worker runs the
  upkeep (`API_UPKEEP=worker`). The Overview raises `audit_seal_mismatch` (critical) from it for `audit.event.read`.
- An old backup holds the seals it was taken with, so it is a second witness.

## Timestamps (migration 0028)

Seals alone cannot catch someone with the owner's password who rewrites the whole chain.
Each seal is therefore anchored outside the database by a **trusted timestamp** (RFC 3161,
proposal 3.5 C, ADR 0003). A public timestamp service signs "this hash existed at this
time" with a certificate that chains to a public root, so a token cannot be made later with
an earlier time.

- **Where:** `API_AUDIT_TSA_URL`. Production defaults to DigiCert
  (`http://timestamp.digicert.com`, in `docker-compose.prod.yml`); empty turns timestamps
  off, which is the default in development, tests and e2e.
- **What leaves the server:** only the seal's 32-byte hash. The request is plain HTTP, as
  DigiCert's service is; the token is signed, so the transport does not matter.
- **Stamping.** After sealing, the hourly upkeep asks for a token for every seal without
  one, oldest first (`Service.StampDays`, `internal/tsa`). It stops at the first failure
  (`audit timestamping failed`) and carries on next hour.
  - The token is checked before it is stored: it must be a timestamp of that hash, signed
    for timestamping by a certificate chaining to Mozilla's roots (built into the binary,
    `x509roots/fallback/bundle`), valid at the time it states.
  - Tokens go to `audit_seal_stamps(day, tsa, token, stamped_at, recorded_at)`, which is
    append-only and refuses TRUNCATE like the seals.
- **Verify** checks each seal's token as well:
  - `stamp`: the token is not a trusted timestamp of the seal's hash, as after a rewrite;
  - `late`: it was made more than `StampGrace` (7 days) after the day could be sealed;
  - `unstamped`: the seal has no token after `StampGrace`.
  - The last two apply from `StampsFrom` (8 Oct 2026, when stamping began). The seals before
    it were stamped on its first run. The first seal stamped in time covers them all, through
    the chain.
  - Each problem is a mismatch: critical on the Audit log and the Overview.
- **Waiting.** A seal still waiting is counted (`stamps_waiting`). After a day
  (`StampOverdue`), the Overview warns `audit_not_timestamped`, so an unreachable service is
  put right before the grace ends.
- **Checking a stamp yourself**, independently of the app, with OpenSSL and any CA bundle:

  ```bash
  psql -Atc "SELECT encode(a.hash, 'hex'), encode(s.token, 'hex') FROM audit_seal_stamps s JOIN audit_seals a USING (day) WHERE day = '2026-10-08'" |
    { IFS='|' read -r hash token; echo "$token" | xxd -r -p > stamp.der
      openssl ts -verify -token_in -in stamp.der -digest "$hash" -CAfile /etc/ssl/certs/ca-certificates.crt; }
  openssl ts -reply -token_in -in stamp.der -text | grep 'Time stamp'
  ```

## Retention

- **`API_AUDIT_RETENTION`:**
  - default `87672h` (10 years, pending the accountant's word, ADR 0003);
  - from `8784h` to `175680h` (1–20 years);
  - set in configuration, never on a screen.
- **The hourly upkeep purges** the events before the first kept UTC day, and only days
  already sealed (`Service.PurgeExpired`).
  - It deletes through `purge_audit_events(boundary)`, a `SECURITY DEFINER` function owned
    by the owner, because the API's role has no DELETE. The function refuses a boundary
    under 365 days old.
  - It runs under an advisory lock, and in one transaction it:
    - deletes the events;
    - records `audit_purges(before_day, rows)`;
    - writes `audit.purged`.
  - Verify then checks the purged days by their seals' chain only.

## Export

`GET /api/v1/audit-events/export?format=csv|jsonl&from=&to=&<the list's filters>`
(`audit.event.export`, which needs `audit.event.read`):
- `from` and `to` are required, at most 366 days apart.
- **CSV:** columns `occurred_at` (organisation timezone), `event`, `area`, `entity_type`,
  `entity_id`, `entity_label`, `entity_deleted`, `actor_id`, `actor_name`, `source`,
  `request_id`, `session_id`, `before`, `after`, `id`. Names starting with `= + - @` get a
  leading apostrophe, against formula injection.
- **JSONL:** one `Entry` a line.
- Newest first, read a thousand at a time. `Content-Disposition` names it
  `audit-log-<from>-<to>.<format>`.
- **The export is recorded first** (`audit.exported` with its filters), so an export cut
  short is on the trail too. A refused one (400) records nothing.

## The API's database role

- The API connects as **`ppe_app`** (`internal/db/grants.sql`, ADR 0003 item 5) once
  `API_DB_USER=ppe_app` and `API_DB_PASSWORD` are set in production. `deploy/migrate.sh`
  gives the role that password.
- What `ppe_app` may do:
  - it may: SELECT, INSERT, UPDATE and DELETE the business tables; INSERT and SELECT only
    on the append-only tables (`grants.sql`'s REVOKE lines: `audit_events`,
    `audit_seals`, `audit_seal_stamps`, `audit_purges`, `order_lines`, `asset_numbers`,
    `ai_usage`, the vault's versions and files, `identity.auth_events`); SELECT only on
    `asset_signed_copies`, frozen since signed copies moved into the vault (migration 0065);
    DML on the rest of schema `identity`, and EXECUTE on `identity.purge_auth_events`;
  - it may not: truncate, alter, or create anything.
- The owner runs the migrations, the backups and the purge functions.
- `grants.sql` is applied after the migrations on **every** run. That keeps it right for
  every table, and puts the grants back after a restore, since dbbackup restores with
  `--no-acl`.
- System shows the role the API connects as. The Overview raises
  `database_owner_rights` (warning) when it is the owner or a superuser.

**TRUNCATE guard.** A statement trigger refuses TRUNCATE on the five trails (`audit_events`,
`audit_seals`, `audit_purges`, `order_lines`; `audit_seal_stamps` from migration 0028; PPE's
`auth_events` had one too until 0080 dropped it), which a cascade from `users` would reach, unless the transaction says
`SET LOCAL ppe.allow_truncate = on`. Test setup does. `identity.auth_events` has identity's
own guard (`SET LOCAL identity.allow_truncate = on`); no cascade from `users` reaches
identity's tables, so test setup names `identity.users` and `identity.auth_events` too.

## Permission

`audit.event.read` (group administration) opens the Audit log; `audit.event.export` (migration 0026,
needs `audit.event.read`) adds Export. Migration `0023` grants it to the
built-in Administrator, and `ADMINISTRATION_PERMISSIONS` lists it, so the staff app links to
Administration for whoever holds it.

## Screens

**Administration → Audit log** (`/admin/audit`, `web/apps/admin/src/routes/audit.tsx`):
- **Seals**: through which day the log is sealed, whether the latest check found every
  sealed day whole (or an alert naming the day that is not), through which day the seals
  are timestamped and by which service (or that they are not), how many years changes are
  kept, and **Verify** to check now.
- **Export** (with `audit.event.export`): a sheet with from and to (the filter's days, else the
  last 30 ending today, chosen each time it opens in the organisation's calendar, as the API reads
  days: `lib/audit-export.ts`, not the browser's, a day off around midnight) and CSV or JSON lines;
  the file downloads, and the export is on the log.
- **Filters**: area, change (narrowed to the area), person (with `identity.user.read`), from and to.
  They live in the address, so a filtered view can be bookmarked or sent.
- **Record filter**: `entity_type` and `entity_id` narrow the list to one record. It is shown
  as "Record: …" with All records beside it, and reached from a change's "All changes to
  this record" and from a user's ⋯ → Changes on Users.
- **The list**: when, change (and the record's name), who, made in. Older pages load with
  Show older changes.
- **One change** opens at `/audit/<id>`: beside the list from `lg`, in its place below. It
  shows:
  - the record, linked to its page in the staff app (Roles and the access review here; none
    for users, settings and deleted records);
  - when (absolute, in the organisation's timezone), who, made in, device, reference, event;
  - every field it changed.

**Changes** on the staff app's employee page, catalogue item page, item set, order (beside
Orders) and asset, and on Administration's users and Manage apps:
- the record's changes, newest first;
- loaded again when the record changes on the page.

`@ppe/audit` holds the words for both apps, in EN/LT/RU:
- each event as an action ("Price changed"), shown beside the record's name rather than
  inside a sentence, so names are never inflected;
- field names, and values in the language in use: euros, months, sizes, languages, roles
  and permissions by name where the app knows them.

The glossary's "History" means Orders, so a record's section is called Changes.

## Not here yet

- A second timestamp service, as a fallback when the first does not answer.
