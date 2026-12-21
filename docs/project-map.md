# Project map: what is built and where

Moved out of CLAUDE.md on 2026-11-27, so it is no longer loaded into every Claude session.
Read the part about the area you are changing. The rules are in the specs in `docs/specs/`
and the ADRs in `docs/architecture/`; this page says where things live and how they connect.
Update a paragraph when its area changes shape (a new package, route family, app or migration
others must know about), not for every feature: the history is in git and the issues.

Early build-out, following the slice plan derived from the Developer Logic Manual.
Implemented: the Go API skeleton, the **user service** (login, roles
`admin`/`manager`/`employee`), and Slice 1 — migrations 0002–0007 (audit, employees,
catalogue, item sets, orders + snapshot lines, confirmations), `internal/audit`,
`internal/domain/size` (vocabulary + resolution rules), entity types for all domains, and
Slice 2 — employee and catalogue services with routes and audit events — and Slice 3:
item sets, Create Order resolution (`order/resolve.go`, read-only), and the
`web/apps/workwear` app (Create Order, People (WARE-83, was Employees) with a per-employee page of items given,
Item Catalogue with each item opened beside the list, Item Sets, and Users for admins) — and
Slice 4: Mark as Ordered (`POST /api/v1/orders`, snapshot copy in one transaction) and
Copy for WhatsApp — and Slice 5: History, the Orders screen at `/orders` (`GET /api/v1/orders`, query-parameter filters
in the organisation timezone `API_ORG_TIMEZONE`, server-computed `usage_months`).
— and Slice 6: confirmation links (hashed tokens, sent in request bodies), paper
confirmation, in-person confirmation on a staff device (hand-over mode, method `IN_PERSON`,
an addition to the manual), idempotent ORDERED → GIVEN, and the locked bilingual receipt with document
hash and A4 print (`order/confirmation.go`, `order/receipt.go`, `web/.../routes/confirm.tsx`).
The public `/confirm/<token>` page renders before the sign-in gate. An administrator starts on the
Dashboard, a manager on the Manager Dashboard and the employee role on the Employee
Dashboard (`internal/domain/dashboard`, read-only figures, `GET /api/v1/dashboard` admins
only, `/dashboard/manager` managers only, `/dashboard/employee` the employee role only, for
the signed-in user's own orders; spec `docs/specs/dashboard-service.md`). Slice 7 added the
Playwright e2e suite (`web/e2e`), CI (`.github/workflows/ci.yml`) and `docs/testing.md`,
which maps every manual §7 rule and status transition to its tests. Administrators set the
supplier's WhatsApp group on Settings (`internal/domain/settings`, migration 0018, one row
at most; spec `docs/specs/settings-service.md`), which Copy for WhatsApp opens for order messages;
the same row holds the SIM providers Add SIM offers, the default one and the default Non-return Value it fills in (migrations 0031, 0033, 0034), listed on Settings; each provider is a row of `sim_providers` (migration 0039, going with the settings row) with the e-mail its SIM emails go to and the default plan Add SIM and Give SIM fill in (one plan for all until 0039).
**Suppliers** (`internal/domain/supplier`, migration 0054, spec `docs/specs/supplier-service.md`): the companies
catalogue items are bought from (internal code unique among live suppliers, name, company and VAT codes, address,
contact, IBAN, notes), managed on Administration's **Suppliers** (`catalogue.supplier.write`, Administrator), read by everyone;
an item names one optionally (`catalogue_items.supplier_id`, chosen on Edit Item, checked through `catalogue.Suppliers`),
and a deleted supplier reads as none (the catalogue's reads join live suppliers only). An item reads its supplier's
name and internal code with it; the staff app shows the code as a tag beside the item's name (`SupplierCode`, WARE-68).
**Companies and employment** (migrations 0057, 0058, 0095; specs `docs/specs/company-service.md` and "Employment" in
`employee-service.md`): the organisation's companies (`internal/domain/company`, Administration's **Companies**,
`workwear.company.write`, Administrator; name required, optional internal code, legal details), one the **default company**
(the first added; **Make Default**), which Add New Employee chooses first and `{{company.name}}` writes (Settings'
Company name became it in 0057). An employee's **employments** (`employments`, a child of the employee under its row
lock: one open per company, none overlapping at a company; several companies at once since WARE-88, migration 0095) make a record an employee, a **candidate** (none; may be employed later, may still
receive orders and assets) or a **former employee** (`Employee.status`, derived; the list's tabs and `?status=`);
Employ…, Move to Another Company…, End Employment… on the employee's page (`components/employment-section.tsx`),
`employee.profile.write`. The names stay `employee*` (the sealed audit trail's events included): People is ADR 0001's
later step. Merge moves the periods and refuses two records employed now by the same company. `TRUNCATE users CASCADE` empties `companies`
too, so a test that adds employees adds a company first (e2e's Companies step does).
**The employee's page** (WARE-47, WARE-65; `docs/ux/employee-page.md`): the People list opens an employee beside it
(`/people/<id>`, one column of closed sections; `/employees/…` still opens it); every other link opens `/people/<id>/page`, the same `EmployeeDetail`
(`ww/routes/employee.tsx`) as an Overview and tabs (`?tab=`; `@ppe/ui`'s `tabs.tsx`). Which tabs a viewer sees and Needs
attention's rows are `ww/lib/employee-page.ts`; the Overview is `ww/components/employee-overview.tsx`. Edit Photo (WARE-67, migration
0088 `edited_from`, `POST /api/v1/employee-photos/{id}/{photo}/edits`): `ww/components/photo-editor.tsx` over `ww/lib/photo-edit.ts`.
**Migris** (WARE-70, migration 0089 `employees.migris_*`, spec `employee-service.md` "Migris"): `internal/domain/employee/migris.go`
(Submit for Migris, Update Migris, for anyone; part of the profile), `POST`/`PUT /api/v1/employees/{id}/migris`; the record header's tag and
the two sheets are `ww/components/migris.tsx`, the actions under Actions ▾'s Person; the People list's rows show the tag too, and its All (was People) and Migris tabs (WARE-72) are `ww/routes/employees.tsx` over `ww/lib/migris.ts`; the waiting weeks, the
indicative decision and the permit's valid until day (WARE-73, migration 0090 `migris_valid_until`) are `lib/migris.ts`' `migrisView`.
**Qualifications topology** (ADR 0011, WARE-76, the Competence context's first module; spec `docs/specs/qualification-topology-service.md`;
slices Q1 to Q6 built): `internal/competence/topology` (the body `ppe.topology.v1`, `Check`, the card's rules `Validate`, the
embedded `seed.json`), schema `competence` (migration 0091: `topology_versions`, published ones guarded by a trigger, one draft; the
Manager's permissions), version 1 seeded by 0092 and put back at start-up (`EnsureSeeded`) after `TRUNCATE users CASCADE`; reads
`GET /api/v1/qualifications/topology[/versions[/{n}]]` (`cmd/api/qualification-routes.go`, `wire_competence.go`); permissions
`competence.qualification.*`, `competence.topology.*` (group Qualifications). `@ppe/topology` (`web/packages/topology`) is the rules'
TypeScript twin; both read `testdata/topology/vectors.json`.
**A person's qualifications** (slice Q2, WARE-77, spec `docs/specs/qualification-service.md`): `internal/competence/qualification`
(migration 0093: `competence.person_tags`, one row per held tag by path, and `person_cards`, the version each card was saved
against), `GET`/`PUT /api/v1/qualifications/employees/{id}`, `competence.qualifications_changed` on the person's Changes (field
group `qualification`), Merge Employees' `moveQualifications`; the staff app's Qualifications tab and Edit Qualifications…
(`ww/components/qualifications.tsx`, edited in place by `useQualificationsEdit` with `@ppe/qualifications`' `QualificationPicker`, the one box to type tags in, over `@ppe/topology`'s `picker.ts` and `card-model.ts`), Needs
attention's `qualifications` row, and
`@ppe/ui`'s `useLongPress`.
**The People list's qualifications** (slice Q3, WARE-78): `GET /api/v1/qualifications/employees` (every live person's tags), the
compact line under each name, the Qualifications filter (`ww/components/qualifications-filter.tsx` over `@ppe/topology`'s `filter.ts`,
in three tabs since WARE-90: B - qualification, the picker's cards as conditions by OR or AND (`matchesPickerFilter`);
A - Tag field, `ww/components/qualifications-tag-field.tsx`; Old, the chips: OR, the Welding Capability tags inside one record) and Export's Qualifications column (`ww/routes/employees.tsx`, `lib/employee-export.ts`).
**Administration's Qualifications topology** (slice Q4, WARE-79): read-only, `/admin/qualifications[/<n>]`
(`apps/admin/src/routes/qualifications.tsx`): a version picker, the outline (`@ppe/topology`'s `outline.ts`) and the card preview
(`@ppe/qualifications`' `QualificationPicker`, unsaved). See the qualifications topology opens it and is in `ADMINISTRATION_PERMISSIONS` and the
Administration tile's audience, so a Manager has Administration with this screen alone (the Overview is not theirs).
**The topology's draft** (slice Q5a, WARE-80): `internal/competence/topology`'s `edit.go` (item saves, `CheckDraft`), `diff.go`
(the changes), `effects.go` (the cards they break, over the port `People`, wired in `cmd/api/wire_competence.go`'s `newCompetence`);
the draft routes under `/api/v1/qualifications/topology/draft`; events `competence.topology_published` and
`competence.topology_draft_discarded` (entity `qualifications_topology`); Administration's editor at `/admin/qualifications/draft`
(`routes/qualifications-draft.tsx`, `lib/topology-draft.ts`); the card's Take away for choices a version took away (`@ppe/qualifications`).
**The topology's canvas** (slice Q5b, WARE-81): xyflow (`@xyflow/react`, Administration's) in `routes/qualifications-canvas.tsx` over
`lib/topology-canvas.ts` (boxes, edges, Tidy layout, Find), on the version view and in the draft (drag, link, Tidy layout); the layout
route `PUT …/draft/layout` (`topology.PutLayout`, `Service.SaveLayout`); `web/spikes/xyflow-csp` (xyflow under the site's CSP).
**The topology's item locks** (slice Q6, WARE-82): migration 0094 `competence.topology_locks`; `internal/competence/topology`'s `lock.go`,
`Service.Lock`/`Unlock`/`TakeOver` (a lock's own id, presented by a renew or save; 2 minutes after the last renewal; Take over recorded as
`competence.topology_lock_taken_over`); the routes under `…/draft/locks/{kind}/{code}`; the inspector's lock (taken on the first change,
renewed every 30 seconds), the Locked mark and Take over in Administration's editor.
**Document Vault**, phase 1 (ADR 0008, migration 0061, spec `docs/specs/vault-service.md`): `internal/vault` (types fixed in code,
`vault.Types()`) and `internal/vault/document` (upload, versions, links, search), schema `vault` with `unaccent`, `pg_trgm` and the
search configuration `vault.ppe`; routes `cmd/api/vault-routes.go`, adapters `cmd/api/wire_vault.go` (the vault imports no domain:
`internal/vault/imports_test.go`); `vault.document.read`/`vault.document.write` (Administrator, Manager). The staff app's **Document Vault**
(`/vault`, a document beside the list at `/vault/<id>`, `routes/vault.tsx`, `lib/vault.ts`) and a **Documents** section on the
employee page and an asset. Versions and files are append-only; Merge Employees moves the links; the upkeep renames them.
Phase 2 (migration 0062): **sealed** Employment documents (`employment.contract`, `.annex`, `.nda`, `.other`), each sealed with a data key
of its own under the optional `API_VAULT_KEY` (`vault.document_keys`; without it they answer 503), for the add-on role **Employment
Documents** alone (`vault.employment.read`/`.manage`, Administrator included only when holding it); a sealed file opens only by
`POST …/versions/{n}/file` behind `sensitive`, recorded first; the upkeep's `ShredDue` keeps each for its type's months after the
employee's employment ended, then shreds it through the owner's `vault.shred_document` (a tombstone stays) unless under a **Legal Hold**.
Phase 3 (migration 0063, spec `docs/specs/document-template-service.md`): **document templates** (`internal/vault/template`: a body of blocks,
`ppe.blocks.v1`, with `{{field}}` placeholders, `internal/placeholder` shared with Mail Templates, and asked fields), edited in Administration's
**Document Templates** (`vault.template.write`, Administrator; a structured editor, no rich-text dependency) and published as versions
that never change; the staff app's **Generate Document…** on the employee page previews, then generates a numbered (`EC-2026-0001`),
hashed, locked PDF (`internal/docpdf` on pdf-mini, fonts `internal/pdffonts`), sealed for employment types. `vault.document_number_counters`
references nothing: Postgres tests and e2e name it in their `TRUNCATE`.
Phase 4 (migration 0064, spec `docs/specs/outbox-service.md`): the **outbox** (`internal/outbox`: `outbox.jobs` written in the change's
transaction, claimed `FOR UPDATE SKIP LOCKED` under a lease, retried with back-off; `outbox.workers` heartbeats) and the **worker**,
`api -worker` in the **docworker** image (the root `Dockerfile`'s `docworker` target: Debian with Poppler and Tesseract eng/lit/rus/osd;
compose service `docworker`, read-only, `API_WORKER_*`): `vault.extract_text` reads every uploaded version's text (`internal/vault/extract`:
`pdftotext`, else `pdftoppm` and OCR) for search, a sealed one's as digit-free words only; Read Again on a version, `api -vault-reindex`,
System's **Worker** card (`GET /api/v1/system/worker`), the Overview's `worker_silent`/`jobs_failed`, and documents in ⌘K. The tools are
not needed locally: their test is `-tags tools` (CI, or a Debian container); e2e runs no worker. Postgres tests empty `outbox.jobs` too.
Phase 5 (migration 0065): Company Assets' **signed copies are kept in the vault**, through the `SignedForms` port
(`asset/signed_copy.go`: `Add`, `Of`, `Open`, `Holding`; adapter `assetSignedForms` in `cmd/api/wire_vault.go`): one `asset.signed_form`
document per assignment (source kind `asset_signed_form`, a type with a `Source` and no `manage`: added by its source alone), each copy
a version whose id is the copy's, the asset's own `asset.signed_copy_uploaded` event recorded in the vault's transaction; routes, JSON
and screens unchanged. The migration's `vault.move_signed_copies()` moved every old row (same ids, keys, hashes; no object copied);
`asset_signed_copies` is frozen (`ppe_app` only reads it) until a later release drops it; `api -vault-backfill [-commit]`
(`make prod-vault-backfill`) checks the move and the files. The asset repository no longer knows whether a copy exists: the
service fills `signed_copy_uploaded` from `Holding` and passes it to the register's `signed_copy=missing` filter.
Phase 6 (no migration): **assignment forms and Items Given Records are archived** as PDFs (types `asset.assignment_form`,
`order.record`, each with a `Source`, no `manage`). Give and a confirmation that gives an order call their domain's `Archiver`
after commit (`asset/archive.go`, `order/archive.go`), which only queues `vault.archive` (adapter `vaultArchiver`); the worker's
handler draws the record through the `Records` port (`vaultRecords`: `formpdf`, and `internal/recordpdf` for the Items Given
Record, also `GET /api/v1/orders/{id}/record.pdf`, Download PDF on the record page) and keeps it once (unique source), with
`vault.document_archived` (no actor). The upkeep sweeps the last 7 days (`sweepArchives`: `FormsSince`, `GivenSince`);
`api -vault-backfill -commit` queues all records before it. **Verify** (`GET /api/v1/vault/documents/{id}/verify`, the document
pane's Verify) hashes the domain's snapshot again and checks the file. The domains' snapshots and hashes stay the truth.
**Retention** (migration 0066, `internal/vault/document/retention.go`): every type's period is Lithuania's minimum (the index for
internal records, "VAD", from 2024-10-01): contracts, annexes, NDAs 50 years after employment; other employment papers, certificates,
training 3; invoices, asset papers 10 after their date; forms and signed copies 10 after the asset's return; Items Given Records 1
after the longest service period (rule `AfterSourceEnds`, `Records.Ended`); each from 1 January after. Every type with a period is
shredded when due by `vault.shred_document`, sealed or not; Legal Hold for any such type (`vault.document.write` for archived ones).
The decisions and sources: `docs/privacy/document-retention-policy.md`.
Phase 7 (no migration): **ID documents beside a search**: a vault reader without `personnel.document.write` gets `identity` with a
search about an employee (filtered by them, or words naming a linked employee; at most 10; first page): their current ID documents'
kind, issuing state and expiry that the hits do not list, read from the vault's tables (`vault/document/identity.go`, `PostgresRepository.IdentityDocuments`).
The Document Vault shows them above its list; the holder opens `/people/<id>/page?tab=person#identity`. By-subject lists none.
**Identity documents into the vault** (ADR 0010, A16): A16-2 (migration 0085) added the vault's person scope, empty and hidden:
`vault.people`, `vault.person_keys`, `vault.identity_details`, `vault.blind_indexes`, `vault.documents.person_id`, copy sides as
`vault.files` roles, `vault.shred_person` and `vault.rewrap_person_key`; the types `identity.*` (`vault.PersonKey`, `NoText`,
`AfterPersonEnds`) whose label `personnel` is not registered until A16-4; storage in `internal/vault/identity`. A16-3 (migration
0086) moved Personnel files' rows there and emptied `personnel.subjects`, `subject_keys`, `identity_documents` and
`document_copies` (only read by `ppe_app` until A16-6 dropped them); `internal/personnel/document`'s repository writes the vault's
tables, `personnel.scans.document_id` points at `vault.documents`, the employee merge's guard reads `vault.people`, and
`api -rewrap personnel` re-seals `vault.person_keys`.
A16-4 (no migration) registered the label: `personnel.document.read` lists ID documents among the vault's search hits (`types` and
`search` are open to it, so Personnel Documents alone opens the Document Vault), with `identity: {issuing_state, superseded}` and no
number; without `personnel.document.write` only those on the Employee Record (D11, also on Personnel files' list and Show,
`document.Reach`); `Get` finds none, so a row and ⌘K open the holder's Identity section; app tokens reach no vault route
(`vaultReader`); `ppe_app` may not delete `vault.documents`.
A16-5 (no migration) moved the shredding and the sealing: `vault/document`'s `ShredPeopleDue` (`people.go`; the upkeep's
"personnel files shredding", `API_PERSONNEL_RETENTION_MONTHS`, AI usage cleared through `WithPersonRetention`) shreds people
as Personnel files' `ShredDue` did; `vault/identity`'s `keys.go` holds the person scope's contexts, HMACs and data keys, which
Personnel files' `Keys` calls.
A16-6 (migration 0087) dropped the four emptied tables and `personnel.rewrap_subject_key` (it refuses while any holds a row; its
down recreates them empty and only readable to `ppe_app`); schema `personnel` keeps `scans`.
Phase 8 (migration 0067): **DOCX templates**: Administration's ⋯ → Upload DOCX Template… makes a Word document the draft
(`internal/vault/docx`: placeholders joined across Word's runs, checked, filled; `template.Service.UploadDocx`, stored as
`vault-templates/<template>/<sha>.docx`; Publish also needs `{{document.hash}}`). Generating from one is asynchronous: the API fills the
DOCX, keeps it as a sealed **render** (`vault.renders`, needs `API_VAULT_KEY`) and answers 202 `{render_id}`; the worker's
`vault.render_docx` converts it with LibreOffice (`docx.Converter`, `soffice` in the docworker image); the app polls
`GET /api/v1/vault/renders/{id}` (`awaitRender`) for the preview's PDF or the document, made once with the PDF as main file and the filled
DOCX as source. The upkeep purges renders after an hour.
**Mail templates** (`internal/domain/mailtemplate`, migration 0040, spec
`docs/specs/mail-template-service.md`): one template per use case fixed in code (`sim.activation`,
`sim.blocking`), To/Cc/Subject/Message with `{{field}}` placeholders, edited on Administration's
**Mail Templates** (`template.email.write`, Administrator); `Render` produces a recipient, Cc, subject and
body and nothing is ever sent from the app (the sheet's **Send Email** is a `mailto:` link to the user's own mail app). Company Assets prepares Prepare Activation Email and Prepare Blocking
Email through it (`GET /api/v1/assets/{id}/emails/{kind}`, `asset.Mailer` adapted in `cmd/api/checkers.go`
with Settings' provider e-mail and the default company's name).
Database backups: the `backup` compose service is the agent from the separate library
`github.com/remisb/dbbackup` (local checkout `../../remis-libs/dbbackup`), which dumps
Postgres on a schedule and records each run in `dbbackup_runs`/`dbbackup_agents`
(migration 0019, dbbackup's schema copied verbatim); administrators read them on the
Backups tab of Administration's System and a Dashboard card (`internal/domain/backup`, `GET /api/v1/backups`, read-only;
spec `docs/specs/backup-service.md`, operations and Postgres upgrades `docs/backups.md`).
Sign-ins are sessions, since A12-4b the foundation's `identity` module's (schema `identity`, migration 0079, which
copied PPE's users, cookie sign-ins and security log into it; spec `docs/specs/session-service.md`): the HttpOnly session
cookie, "Keep me signed in" (30 days, 14 idle; else 12h and the browser's life),
signed-in devices on Account, sessions ended on password change or reset, deactivation and
deletion, and a recent sign-in (password within `API_RECENT_SIGN_IN`) for managing users. The session cookie is the only
sign-in: the JWT access token went at A12-4c, and there are no refresh tokens (`internal/domain/session` is gone;
`POST /auth/session` always answers 401); `API_AUTH_KEY` (else, for a deployment from before it, `API_JWT_SECRET`) keys
only the email hash (`emailKey`). PPE's `users` keeps the name, language and actor keys; its email, password, active and
last sign-in columns, `user_sessions` and `auth_events`, frozen a release, went with 0080 (A12-4d), which first copied the
sign-ins 0079 had not into identity, ended, so the Audit log keeps their browser.
Access is by **permission** (ADR 0002): a fixed catalogue in `internal/domain/role`
(`permission.go`), bundled into **roles** that live in the foundation's `access` module
since A12-2a (schema `access`, migration 0077; `roles`, `role_permissions` and `user_roles` from
migration 0022 dropped by 0078, A12-2c; spec `docs/specs/role-service.md`). The built-in
Administrator, Manager and Employee reproduce the old three roles; administrators add and
change others on Roles & permissions. A request may do what its user's grants in `access` allow
now (A12-2b); the token's `perms` claim is information only. The keys are actions, `<module>.<resource>.<verb>`, since A11-1 (migration
0071; the keys before it lived beside the new ones until A11-5a, migration 0075, and are kept
only in recorded history: `docs/specs/role-service.md`). A fourth built-in, **Equipment Assignments** (migration 0032), alone grants
`asset.equipment.read`: Equipment & Furniture and who holds each item are hidden from everyone
else, administrators included (the Authorizer; the API answers 404 for such an item). Migration 0038 split two
permissions off wider access, granting them to every role that had it: **See Item Sets**
(`catalogue.item_set.read`; the active sets stay open for Create Order) and **Change Item prices**
(`catalogue.item_price.write`, needs `catalogue.item.write`; the Authorizer refuses a price change
without it). **Administration** is a second web app at `/admin/` (`web/apps/admin`:
Overview, Users, Roles & permissions, Audit log, Security, System, Usage, Settings, Mail Templates, Suppliers, Companies, Manage apps, Qualifications topology) on the staff app's origin, sharing its sign-in and
the packages `@ppe/ui`, `@ppe/app-shell`, `@ppe/i18n`, `@ppe/backups` and `@ppe/audit`; the
administrator's Dashboard stays in the staff app. The **Audit log** (`audit.event.read`, migration
0023, spec `docs/specs/audit-service.md`) reads every recorded change with the request,
sign-in and app it was made in; employees, catalogue items and orders show their own
**Changes** in the staff app (the glossary's "History" is Orders, so not that word).
**Security** (`workwear.security_log.read`, migration 0024, spec `docs/specs/security-service.md`, ADR
0003) reads the security log `identity.auth_events` (`internal/security`, read-only): every sign-in, failed
attempt, password set or failed and ended session with its address, written by identity in the
session's own transaction, kept `API_AUTH_EVENTS_RETENTION` (180 days) and purged by the hourly
upkeep (`cmd/api/jobs.go`, `identity.purge_auth_events`, in the API or the worker by `API_UPKEEP`, each run recorded in `upkeep_runs`); identity's per-email sign-in limit counts it. It also lists every
user's signed-in devices (signing one out takes `identity.user.write`) and the access review, whose
Mark as reviewed is an audit event. **System** (`ops.system.read`, migration 0025, spec
`docs/specs/system-service.md`) shows the API (`internal/monitor`: a 24-hour request window
in memory, Prometheus `/metrics` on `API_METRICS_ADDR`), the database, the error list
(`internal/system`, `error_events`: 5xx answers, panics, the apps' browser errors) and Backups as a tab;
the **Overview**, Administration's first screen, lists what needs attention
(`internal/overview`) for whatever areas the reader may open. Every request's ID is on its log
lines (`request_id`) and a 500's `reference`, which the apps show. The **Audit log** is sealed
daily (`audit_seals`, migration 0026: each UTC day's events hashed and chained), each seal
anchored by a trusted timestamp (RFC 3161, `internal/tsa`, `audit_seal_stamps`, migration
0028, `API_AUDIT_TSA_URL`: DigiCert in production, off elsewhere), verified
hourly and on demand, purged after `API_AUDIT_RETENTION` (10 years) and exported by
`audit.event.export` (spec `docs/specs/audit-service.md`). **Usage** (`workwear.usage.read`, migration 0027,
spec `docs/specs/usage-service.md`, `internal/usage`) shows active people per day (from
`user_activity`, written once a day per user and app by the request middleware), sign-ins,
changes per week, devices, languages, the confirmation-link funnel
(`order_confirmations.first_opened_at`, `order.confirmation_link_opened`) and a daily
data-quality sample; its charts are `@ppe/ui/components/charts`, which the Dashboards use too.
**Company Assets** (SIM cards, equipment and furniture, ADR 0004; terms in glossary §12):
the API is built (`internal/domain/asset`, migration 0029, `cmd/api/asset-routes.go`, spec
`docs/specs/asset-service.md`): assets, assignments with one open per asset, the
assignment form as a hashed snapshot; SIM cards seen with `asset.sim.read` and changed with
`asset.sim.write`, Equipment & Furniture changed with `asset.equipment.write` (migration 0049 split SIM cards'
off; the asset service asks the Authorizer; a route serving both kinds is `rt.restrictedAny`, its kind checked by the handler);
Employees' names are everyone's; their profile (code, notes, language, photos, identity details) and
size defaults are `employee.profile.read`/`.manage` and `employee.size.read`/`.manage` (migration 0050,
the Authorizer's field mask blanks the API's answers and the employee's Changes, its write actions: Edit keeps the
sizes without manage; Create Order still resolves from them). Delete employee refuses an
employee who holds assets. **Export** (WARE-43, `docs/ux/list-export.html`): People's rows, ticked or all shown, with chosen columns as
Excel or CSV, built in the browser by `@ppe/ui`'s `table-export.ts` (no dependency: its own stored zip), `ExportSheet` and
`SelectionBar`/`useSelection`; columns offered by permission (`lib/employee-export.ts`). WARE-44 gave every list the same
(each list's columns in a `lib/*-export.ts`, Administration's in `apps/admin/src/lib/list-export.ts`): a list loaded page by page
(Orders, SIM Cards, Equipment) exports "All matching the filters" through `ExportSheet`'s `matching` (every page fetched at export);
Exports are not on the Audit log. Export (every list's: the header button, ⋯ on a phone, select mode, `ExportSheet`) shows only with
**Export data** (`workwear.data.export`, migration 0059: every role but the three add-on ones; no route needs it, so screens check
`session.can('data.export')`; the Audit log's export stays `audit.event.export`). **Select mode** (WARE-45, `docs/ux/export-select-mode.html`): no list shows
checkboxes while browsing; Export (`ExportMode`) and SIM Cards' Change Status… start a mode (`useSelection`'s `mode`, `SelectModeBar`:
above the list from md, pinned above the tab bar on a phone) in which a row click ticks it (`selectRowProps`); Cancel, Esc or the
finished action end it. **Share** (WARE-51, migration 0060, spec `docs/specs/share-service.md`, `internal/domain/share`,
`cmd/api/share-routes.go`): People's Export sheet (`ExportSheet`'s `share`, `ShareOptions`) also offers, to everyone and up to
10 rows, **Copy as Text** (`exportText`, nothing stored) and **Share Link**: the rows as the sharer sees them (their field mask,
the chosen columns' fields alone, `employeeShareFields`) kept 1, 7 or 30 days behind a hashed token, opened by anyone at
`/shared/<token>` (`routes/shared.tsx`, before the sign-in gate; `POST /api/v1/shares/view`, public, rate limited, 410 once
gone); **Shared Links** (`/shared-links`, People's ⋯) lists the user's own open links to Revoke; revoking, or the upkeep once
expired, erases the rows (`shares.rows = '[]'`); events `share.created`, `share.revoked`. Without Export data People's button
reads Share and the sheet offers no files. **Duplicates and merging** (migration 0052, spec "Duplicates and merging" in
`employee-service.md`): Add New Employee warns of alike names (`employee.CompareNames`, `POST …/employees/similar`)
with Use This Employee; People offers possible duplicates (Not the Same Person, `employee_distinct_pairs`) and
**Merge Employees** (`employee.employee.merge`, Administrator and Manager): one transaction moves the removed record's orders,
asset assignments (`asset_assignments_guard` allows it only under `SET LOCAL ppe.employee_merge = on`) and photos,
and removes it with `merged_into_id` (its reads answer 404 with `existing_id`); a record with identity documents is kept. Company Assets is two screens, listed under it in the rail, the sidebar and a phone's More panel: SIM Cards
(`/assets/sim-cards`) and Equipment (`/assets/equipment`). The SIM card register is on screen (`routes/assets.tsx`,
`lib/assets.ts`: tabs with counts that filter, Add SIM, Change Status; a row opens the card
beside the register at `/assets/sim-cards/<id>`, as Orders opens an order, and Equipment's at `/assets/equipment/<id>`) and the asset page (`/assets/<id>`, its detail
`components/asset-detail.tsx` shared with that pane:
Give SIM against a printed form, Return, Mark as Not Returned, Prepare Blocking
Email; `components/asset-sheets.tsx`), Given SIM on the employee page, card numbers in ⌘K and a
Company Assets card on the dashboards, and Equipment & Furniture on the same engine (the Equipment screen,
`components/equipment-form.tsx`; furniture is given without a form, the API's `needs_form`), and
the go-live import of the SIM card list (`api -import-sims`, `make prod-import-sims FILE=… COMMIT=yes`:
a CSV checked in full, then written all or none, held cards given without a form; spec "Import SIM cards"), and
signed copies (slice 5, migration 0030: Upload Signed Form on an assignment, a PDF, JPEG or PNG up to
10 MB kept in object storage by `internal/files`, `API_FILES_TARGET`: a private Spaces bucket in
production, the folder `.files` in development; `components/signed-copies.tsx`). Employees have **photos**
(`internal/domain/employeephoto`, migration 0037, routes under `/api/v1/employee-photos/{employee}`,
spec "Photos" in `employee-service.md`): any number each in the files store, one the default
(`Employee.default_photo_id`, the avatar in the People list), each with optional uses from a
fixed list (`PHOTO_USES`). **Scan SIMs** (ADR 0005, spec "Scan SIM cards" and "PIN and PUK"
in `asset-service.md`) is a **trial app**, published at `/apps/sim-scan/` (`web/apps/sim-scan`, the third on the
origin, reporting as `sim-scan`; its rules, readers, words and review list in
`web/packages/sim-scan`, on `@ppe/scan-kit`'s camera, workers, pictures and reader-files plugin
(shared with docs-import), to merge into the staff app beside SIM Cards once it passes): newly
received SIM cards read from their carriers in the browser (zxing-wasm for the SIM No.'s
barcode, tesseract.js for the PIN and PUK; their files its build's own, under `readers/`), with
the camera (on a phone full screen, as a camera app: `phone-camera.tsx`) or from photos, checked in a review list (`POST /api/v1/assets/sim-cards/batch/check`)
and added all or none (`…/batch`, `asset.Service.AddSIMs`, the import's core), and Show PIN and
PUK (`POST /api/v1/assets/{id}/sim-codes/show`, `asset.sim.read` since migration 0055 retired
`sim_codes.read`, no recent sign-in, `asset.sim_codes_shown`; WARE-37: the staff app's SIM card, pane
and page, has the key too, `components/sim-codes.tsx`, greyed out when the asset's `has_sim_codes` is false). PIN and PUK are sealed by the API (AES-256-GCM, `internal/sealbox`,
`API_SIM_CODES_KEY`, required, never in the database or its backups) in `asset_sim_codes`
(migration 0041, which also makes `…5` and `…5F` the same SIM No.: `asset.simKey`). Slice 8 (go-live
tools) waits for the open decisions.
**Personnel files** (ADR 0007; specs `personnel-service.md`, `ai-usage-service.md`) is being built for the
docs-import app: migration 0048 (schema `personnel`, the role Personnel Documents and its permissions),
**Import Documents** (`web/apps/docs-import`, published, device profile, POC; for `personnel.document.write`) reads
a passport's or ID card's MRZ from photos or the live camera in the browser (`@ppe/mrz/reader`: an image worker and
tesseract.js with the OCR-B model `mrz` committed in `web/packages/mrz/readers`, BSD-3), each photo read twice, a live
reading taken when two frames agree, and saves it through the routes
below; its rules are `@ppe/id-docs` (`flow.ts` and the page, portrait and corner rules, moved from its `src/lib` for docs-scan). The staff app's employee page has an **Identity** section
(`components/identity-section.tsx`): the "valid until" line for everyone, the documents, Show Document, Mark Employment
Ended and Legal Hold for the personnel permissions. `internal/personnel/mrz` (the Go twin of `@ppe/mrz`) and `internal/personnel/document` (per-person data keys
under `API_PERSONNEL_KEY`, blind indexes, Check and Save with sealed Document Copies, Show Document (a recent
sign-in, recorded first), Remove, Mark Employment Ended, Legal Hold, and the upkeep's shredding after
`API_PERSONNEL_RETENTION_MONTHS`; routes `cmd/api/personnel-routes.go`, optional: without the keys Check, Save and Show Document answer 503).
**AI usage** (ADR 0007 D4, D8; spec `ai-usage-service.md`; migration 0051): `internal/aiusage` records every AI call
(`ai_usage`, append-only, its tokens and cost in micro-dollars by Settings' prices, a monthly budget) and keeps Settings → AI
(`ai_settings`: the switch, model, quality, prices, budget, and the company's OpenAI key sealed with the optional
`API_SECRETS_KEY`, never returned); routes `cmd/api/ai-routes.go`; Administration's Settings has the card and Usage the
**AI Usage** section (`workwear.ai_usage.read`). The **AI colour photo** (`internal/personnel/colour`: OpenAI's image edit at
`API_OPENAI_BASE_URL`, then the luminance lock) is Import Documents' Make Colour Photo (AI) on the Portrait step, for
`personnel.portrait.colorize` (no built-in role), with the person's consent; the photo is saved `ai_generated`, labelled
AI-coloured in the staff app and never the ID badge's. e2e runs a fake OpenAI on 18095.
**Scan Document** (plan FR-22), Import Documents' second tab beside **Import to Personnel** (`/scan`,
`routes/scan`, rules `@ppe/id-docs`' `scan.ts`, `page-box.ts`, `corners.ts`, the pipeline `make-page.ts`): up to 10 photos
of one person's document, each turned the way up its MRZ reads (`readPhoto(…, { turns: true })`), its 4 corners found
and flattened by a perspective transform (`@ppe/scan-kit/perspective`: our own edges, Hough lines guided by the MRZ
band, a homography and warp, in a worker), with Turn Left/Right and Adjust Corners; **Download Archive** keeps the
pages as a zip and downloads it, **Save to Personnel** hands them to Import. **Kept scans** (ADR 0007 amendment; spec
"Kept scans" in `personnel-service.md`; migration 0053, `internal/personnel/scan`, `cmd/api/personnel-scan-routes.go`):
the zip is kept `API_PERSONNEL_SCAN_DAYS` (3) days for its uploader alone, sealed under a per-scan data key in
`personnel.scans` and `personnel-scans/{id}`, and erased by the upkeep (`PurgeExpired`).
**Scan Documents** (`docs-scan`, built as a POC published app, device profile, `web/apps/docs-scan`: Scans, Camera, Details,
Find Employee, Update, Merge, Add New, Saved, Adjust Corners as addresses (`lib/router.tsx`, one router in context), its rules
`src/lib/flow.ts`, scans in progress in this tab's memory (`lib/sessions.tsx`); the printed names offered and the date of issue
taken after the MRZ (`@ppe/id-docs` `printed.ts`, `printed-reader.ts`: tesseract.js with `lit`, served from its `readers/`); [plan](docs/apps/docs-scan-plan.md), every decision made 2026-11-21; ADR 0007's
amendment of that day) reads first, then finds the person (`POST …/personnel/documents/match`, built: `document/match.go`, its `People` port
adapted in `cmd/api/checkers.go`), updates, merges or adds them; kept scans gain a state (`unread`/`read`/`saved`), `replaces`,
a page route and a link to the saved document (migration 0056, built; `ppe_app` may update those three columns alone); its mockup is `docs/ux/mockups/docs-scan.html`. It replaces Import
Documents after its trial, sharing `@ppe/id-docs`, and uses ui-sdk only through `@ppe/ui`.
**App Launcher** (ADR 0006, accepted with every recommended decision; phases 1 to 3 built; spec
`docs/specs/app-launcher.md`, guide `docs/ux/app-launcher.html`). Since A15-3c it is the foundation's
`launcher` (`github.com/remisb/foundation/launcher`, `launcherpg`: schema `launcher`, migration 0083,
`launcherhttp`: the routes and the apps origin) in place of `github.com/remisb/applauncher` (ADR 0009's
module, which left `go.mod` and, in A15-5, the build). This site's part is
`cmd/api/launcher.go` (`launcherConfig`, the tiles as `kit.AppSpec`s in `launcherSpecs`, `newLauncher`,
the routes mounted under `/api/v1` by their policies) and `cmd/api/apps-origin.go`: a fourth app at
`/apps/` (`web/apps/launcher`, the foundation's `LauncherScreen` from `@remisb/foundation-react`) showing
every app and shortcut a user sees as big coloured squares in groups (`look="squares"`, WARE-64), with pins (the user's, by the API) and recent
apps (per device). `EnsureDefaults` brings the code's tiles in at start-up (also after a test empties the
database); administrators manage them on Administration's **Manage apps** (`launcher.app.admin`:
register, edit, move, retire, feedback, versions and channels, Changes; events `launcher.*`, entity
`launcher.app`; applauncher's `app.*` still read). Apps in testing (POC, In development) are for the
built-in **Testers** role (`launcher.app.preview`; Admin does not imply it here). `@ppe/launcher` loads
the user's launcher once per user and page (`useLauncher`) for every app's **Apps** entry, the staff app's
⌘K and the landing (someone with several apps who signs in at `/` lands on `/apps/`). Each app sends its
slug as `X-PPE-App`; the audit trail, security log, error list and Usage record it for an app the code
declares. PPE Crew (`../PPE-staff`) is a linked tile opening its own site.
**Published apps** (Scan SIMs, Import Documents, Scan Documents) run on their own origin, `API_APPS_URL`
(`https://apps.gavort.nl`): the API serves their pages and files there (`launcherhttp.AppsOrigin`, by the
request's host, before CORS and the sign-in; Caddy's second site proxies it whole), from the files store
(`launcher/<slug>/<version id>/`), each with its build's profile's policy (`appsPolicies`: the
foundation's, with the theme script's hash). They sign in by an app token their user's session hands over
(below), capped to the actions their spec declares (and their `app.json` names). A build is a `dist/` with
`app.json` (slug, profile `standard` or `device`, actions, devPort), published as an immutable **version**
(`YYYY.MM.DD-<commit>`) by `api -publish-app` (`make prod-up` publishes `PUBLISHED_APPS` to Preview, the
first time also Stable; `make prod-publish APP= REF= [CHANNEL=]` a git ref; `make publish-app` locally),
with **channels** (Stable for whoever sees the tile, Beta and Preview for testers, at `/<slug>/~beta/` …;
Manage apps' Make Stable/Beta/Preview; the Overview's `stable_behind` after 3 days). The upkeep and
`-prune-apps` keep what a channel opens and the newest five. A published app is any `web/apps/<slug>` with
`public/app.json`, found by the Makefile, the web image, the dev proxy and e2e (`published-apps.ts`); `make
new-app` starts one from `web/templates/published-app` with its tile in `launcherSpecs`. Small apps use
`@ppe/launcher`'s `SignedIn` and `AppFrame` (its bar scrolls away; on the apps origin it reads its view of
the launcher by its token, sends a tester on to their chosen channel and anyone else back to Stable, and
shows the foundation's `ChannelStripe`). Their old addresses on the staff origin (`/apps/<slug>/…`) answer a
302 to the apps origin.


**Platform packages** (foundation review P2 and P3, `remisb/foundation` `docs/review/11-ppe-migration.md`): one
implementation of a feature several domains use. Five come from `github.com/remisb/foundation` (private, required at a tag, v0.20.1,
fetched as `GOPRIVATE` with the same read token as `dbbackup`; `docs/deployment.md`), the same code and the same tests
as PPE had: `links` (`NewToken`, `HashToken` only, never its Service or tables): public link tokens (an order's
confirmation link, a Share Link) and the hash stored in their place. `kit.Encode` and `kit.Hash`: the one canonical-JSON
SHA-256 every kept record is hashed with (Items Given Record, assignment form, template body, generated document); its
encoding is part of stored data. `retention`: the one rule for when the Vault's documents and Personnel files are due
(`docs/privacy/document-retention-policy.md`). `jobs`: the hourly upkeep's runner (named tasks in order, one process at a
time by an advisory lock), its runs recorded in `upkeep_runs` and run in the API or the worker (`API_UPKEEP`). And
`kit/apperr` (A11-6): every error the API answers, with a kind and a stable code (`docs/domain-service-contract.md`,
"Errors"), its text read by `internal/platform/errtext` (the detail, never `code: detail`). Its `kit.Auditor` (A11-7) is
`audit.Auditor`, which writes a foundation module's events into `audit_events` as `audit.Insert` does; App Launcher records
through it (`docs/specs/audit-service.md`, "The foundation's modules"). Its `access` (A12-2a) stores the roles, their
permissions and users' roles in schema `access` (migration 0077, the module's tables), behind `role.Service`
(`role.NewAccess`, `AccessRepository`, `role.Grants`; `docs/specs/role-service.md`), and since A12-2b it is the API's
`kit.Authorizer` and every request's permissions: the user's grants now, by cookie or token (`cmd/api/authn.go`), the
route gate and the domains asking it, given the employee's field groups and the vault's labels (`authorization`). One stays
in `internal/platform/sealedtable`, which knows no domain and speaks no HTTP (depguard `platform-is-generic`): a table of
sealed values keyed by a UUID as `api -rewrap` (`sealbox.Rewrap`) reads and writes it. `internal/platform/authz`
(A11-2) was PPE's `kit.Authorizer` until A12-2b; it stays as the domains' default and their unit tests' authorizer,
answering from a principal's actions (`TestCheckDeniesAsAccessDoes` keeps it alike to `access`); `cmd/api/authz.go`
builds each request's `kit.Principal` (`principalOf`: the user, no action ceiling). **Sign-in** (A11-3a): a request is
signed in by the session cookie, its permissions the user's grants now (A12-2b; `cmd/api/authn.go`,
`docs/specs/session-service.md`, "The session cookie"); the apps use the cookie since A11-3b (`@ppe/app-shell`'s
`readSession`, "Web app" there), and since A12-4c it is the only way: the JWT access token is gone and an
`Authorization` header signs nothing in. Since
A12-4b the foundation's `identity` holds the users' sign-in details, the sessions and the security log in schema `identity`
(migration 0079, the module's tables; `remisb/foundation` `docs/review/decisions/D-15-ppe-identity.md`): PPE's routes and
cookies call it in-process (`cmd/api/identity.go`, `cmd/api/auth-routes.go`), the user repository writes it in the
transaction of PPE's row, and `internal/security` only reads it. `internal/platform/ppeidentity` builds it alike for the API
and the Postgres tests (`New`, its `Access` over `access` and `role.Grants`, `NoLinks`, `Config`), and
`internal/platform/identitykeys` is its key ring, whose `identity.email` index is PPE's email hash
(`security.Service.EmailHash`), so the copied security log and the per-email failure counts carry over; since A12-5b it
seals the authenticator app's secret under `API_MFA_KEY` (its key id in the first two bytes; `-rewrap mfa` reseals
`identity.totp`) and indexes recovery codes under a key derived from `API_AUTH_KEY`. **A second factor** (A12-5b):
whoever holds a permission of `role.SecondFactorPermissions` signs in with an authenticator app's code
(`ppeidentity.Access.RequiresMFA`; the routes `POST /api/v1/auth/totp`, `/totp/enroll`, `/totp/confirm`; the steps in
`@ppe/app-shell`'s `sign-in.tsx`; migration 0081 adds `mfa_reset` to the security log); `api -reset-second-factor <email>`
(`make prod-reset-second-factor`) clears one (`cmd/api/reset-second-factor.go`), and since A12-5c an Administrator does on
Administration's Users (`DELETE /api/v1/users/{id}/second-factor`; Users shows "Second factor" or "Not set up yet", Roles which
roles ask for one, workwear's Account the recovery codes left). Spec:
`docs/specs/session-service.md` "Second factor". Its `launcher` replaced `applauncher` in A15-3c
(decided 2026-12-08: the published apps on an origin of their own, Stable follows deploys and Trials dropped, Manage apps
kept in PPE); A11-4 moved only the tiles' audiences to the permission keys. **App tokens** (A15-2): with `API_APPS_URL`, a
published app on that origin is handed an app token by its user's session (`GET /api/v1/apps/authorize`, `POST
/api/v1/apps/token`, `/apps/me`, refresh and revoke; `cmd/api/apps-routes.go`), identity's, capped to the app's
actions its tile's spec declares (`launcherSpecs`) for a tile the user sees (the launcher's `AppFor`, through `launcherApps`, identity's `Apps`); one whose tile it is not is sent to App Launcher. From that origin a
request signs in by its Bearer token alone, never the cookie, needs no CSRF header, never passes a recent sign-in, and
reaches no route any signed-in user may call but those for apps (`rt.forApps`: the three above, and since A15-3b the
reads the apps need with no permission of their own: settings, an asset by number, employees by name and by id, and
client errors). The hand-over's one-time codes are in
schema `links` (migration 0082, the foundation's `linkspg`; `ppeidentity.AppCodeLinks`, purged by the upkeep). Spec:
`docs/specs/session-service.md` "App tokens for published apps". **The web side** (A15-3b; in use since A15-3c, when the
builds are served on the apps origin): `@ppe/routing` reads the apps origin's `app-*` meta tags beside `ppe-*` (`appApi`; a version's
`app-channel` "" reads `@<version>`), and from there links to the staff apps on the API's origin (`staffOrigin`);
`@ppe/app-shell`'s `ApiProvider` then becomes `TokenApiProvider`: the foundation's `createAppClient`
(`@remisb/foundation-core` from `github.com/remisb/foundation` at v0.21.0) hands over, and PPE's client runs on its
`fetch` (`csrfHeader: false`); the session is `/apps/me` (`sessionFromApp`); no sign-in form, Confirm your password or
other tabs; Sign out ends the token and goes to App Launcher. It exposes its app client (`appClient`) to the frame.
`appsCORS` lets the apps origin read `Content-Disposition` (a download's name) and `X-Request-ID`.
