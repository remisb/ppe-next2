# Qualification topology service

The qualifications topology: the groups and tags a person's qualifications are chosen from (their
trades, each Main or Additional, levels, skills, welding capabilities and other skills), kept as
versions that never change once published, and the rules that check a topology and a person's
choices against it. Decisions in [ADR 0011](../architecture/adr/0011-qualifications-topology.md);
the client's lists and acceptance checks are the implementation handoff of 2026-12-15.

**Status: slices Q1 to Q6 built**: the schema, version 1 seeded by a migration, the rules in Go and
TypeScript, the read routes and the permissions (Q1, WARE-76); a person's card (Q2) and the Employees
list's compact line and filters (Q3), in [qualification-service.md](qualification-service.md);
Administration's read-only view (Q4, WARE-79) and the draft, item by item, Check draft, Publish and
Discard draft (Q5a, WARE-80), the canvas (Q5b, WARE-81) and item locks with Take over (Q6, WARE-82),
below.

- **Package:** `internal/competence/topology` (the Competence context's first module, ADR 0001):
  `topology.go` (the body, `Parse`, `Labels.In`, the embedded `seed.json`), `check.go` (`Check`),
  `card.go` (`Holding`, `Validate`), `version.go`, `service.go`, `repository.go`, `postgres.go`,
  `errors.go`. `internal/competence/imports_test.go` keeps it from importing another context.
- **Twin:** `@ppe/topology` (`web/packages/topology`): `check`, `validate`, `resolvePath`,
  `labelIn`. Both read `testdata/topology/vectors.json` (`vectors_test.go`, `vectors.test.ts`).
  Its `outline` (Q4) lists a version for Administration.
- **Routes:** `cmd/api/qualification-routes.go`; wiring `cmd/api/wire_competence.go`.
- **Migrations:** `0091_competence_topology` (schema `competence`, `competence.topology_versions`,
  the guard, the Manager's three permissions), `0092_competence_topology_seed` (version 1),
  `0094_competence_topology_locks` (the draft's item locks, Q6).
- **Client:** `@ppe/api-client`'s `qualifications` (`topology`, `versions`, `version`) and the
  `Topology*` types.

## Version

`competence.topology_versions`, one row per version:

| Column | Notes |
| --- | --- |
| `number` | 1, 2, …; the primary key |
| `state` | `draft` (one at most: a unique index) or `published` |
| `body` | the topology, `ppe.topology.v1` (below); a CHECK reads its `format`; at most 1 MB |
| `note` | `seeded by migration` for version 1, else empty |
| `created_*`, `updated_*`, `published_*` | the user columns are NULL for a version no user made (the seed); `published_at` is set exactly when published |

A trigger (`competence.topology_versions_guard`) refuses changing or deleting a published version.
The staff app uses the newest published version. `TRUNCATE users CASCADE` empties the table through
its actor keys, so the API's start-up (`Service.EnsureSeeded`) writes version 1 from the embedded
`seed.json` when the table is empty, as `launcher.EnsureDefaults` does its tiles; Postgres tests
and e2e get it back that way. `TestMigrationSeedIsTheSeed` keeps 0092's body and `seed.json` equal.

## Body: `ppe.topology.v1`

```json
{
  "format": "ppe.topology.v1",
  "groups": [{ "code": "level", "labels": { "en": "Level" }, "description": { "en": "…" },
               "choice": "one", "min": 0, "top": false, "record": false,
               "groups": [], "tags": ["l1", "l15", "l2"], "retired": false }],
  "tags":   [{ "code": "steel_fitter", "labels": { "en": "Steel Fitter" }, "description": {},
               "opens": ["work_type", "level", "sf_skills"], "retired": false }],
  "layout": {}
}
```

- **Group:** `choice` `one` or `many`; `min` (required = at least `min`, 0 to the number of its
  live tags, at most 1 for `one`); `top` (always on the card; the top-level groups in the order
  `groups` lists them); `record` (a top-level group a person adds any number of times, each record
  with its own choices; it holds child groups, no tags); `groups` (child groups) and `tags`, each in
  card order.
- **Tag:** `opens`: the groups shown under it while it is held, in card order. One tag may sit in
  several groups (MMA, MIG/MAG, TIG in Methods and Process), each listing it in its own order.
- **Codes:** `snake_case`, at most 40 characters (`^[a-z][a-z0-9_]{0,39}$`); unique among groups
  and among tags, the two being separate (`driving` is both); fixed once published.
- **Labels and descriptions:** `en` required for a label; `lt` and `ru` fall back to English
  (`Labels.In`, `labelIn`).
- **Layout:** the editor's canvas positions by group code; no part of the rules.
- Parsing refuses unknown fields and another format.

## Check

`Check(t)` lists what keeps a topology from being published (Check draft, Publish), each a code and
its item (`group:<code>`, `tag:<code>`):

| Code | Meaning |
| --- | --- |
| `format` | the body is not `ppe.topology.v1` |
| `bad_code` | a code that is not `snake_case` within 40 characters |
| `duplicate_code` | a group code twice, or a tag code twice |
| `no_label` | no English label |
| `bad_rule` | a choice other than `one` or `many`; `min` below 0, above 1 for `one`, or above the group's live tags |
| `unknown_group`, `unknown_tag` | a reference to no such group or tag (item: the referrer) |
| `ambiguous` | a group with a child group and a tag of the same code |
| `top_referenced` | a top-level group named as a child or opened by a tag |
| `record_rule` | a record group that is not top level, or holds tags |
| `positions_required` | no top-level, non-record, live `positions` group (ADR 0011 decision 7) |
| `empty_group` | a group with neither tags nor child groups |
| `loop` | a group reached again on its own path (child groups and opened groups) |
| `too_deep` | a group more than five groups deep, the top-level group the first |
| `unreachable` | a group or tag no top-level group reaches |

Version 1 passes it (`TestPostgresTopology`, the vectors).

## A person's choices

A **holding** is one tag a person holds (ADR 0011 decision 14), stored in Q2:

| Field | Notes |
| --- | --- |
| `path` | the top-level group's code, then each step down to the group the tag is held in: a child group's code, or a held tag's code and a group it opens. `positions`, `positions/steel_fitter/level`, `positions/pipefitter/pf_skills/tack_welding/methods`, `welding/process`, `other/cutting` |
| `tag` | the tag held there |
| `record` | a record's id inside a record group (Welding Capability), else absent |
| `role` | `main` or `additional` on a position (a tag held at `positions`), else absent |

`Validate(t, holdings, kept)` answers problems, which refuse a save, and warnings, which do not;
`kept` is the person's choices as last saved:

| Code | Kind | Meaning |
| --- | --- | --- |
| `unknown_path`, `unknown_tag` | problem | a path the topology has not; a tag not in that group |
| `retired` | problem | a retired tag or group newly chosen (one held before stays, decision 11) |
| `not_opened` | problem | a choice under a tag that is not held (removing a tag removes the choices under it) |
| `duplicate` | problem | the same path, record and tag twice |
| `record_missing`, `record_unexpected` | problem | a choice in a record group without a record, or a record elsewhere |
| `role_missing`, `role_unexpected` | problem | a position without Main or Additional, or a role on anything else |
| `main_twice`, `main_missing` | problem | positions are held and not exactly one is Main |
| `too_many` | problem | more than one tag in a `one` group (per path, per record) |
| `too_few` | problem | fewer than `min` in a group shown on the card (its opening tag held; each record) |
| `no_position` | warning | no position is held |
| `welder_without_welding` | warning | Welder is held and no Welding Capability record |

A rule a newer version tightened (a group became `one`, or required) is found the same way: the
person's data keeps its values (Publish never rewrites it, decision 10) until their card is next
saved, which then asks to fix it.

A change that takes a path away (a tag moved to another group, an `opens` link removed) turns the
choices held there into `unknown_path` (or `unknown_tag`, `not_opened`), which the card cannot fix
by a choice: Publish counts the cards it breaks (below), and the card lists such choices with
**Take away** ([qualification-service.md](qualification-service.md), "The staff app").

## Routes

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/qualifications/topology` | `competence.qualification.read` or `competence.topology.read` | the newest published version, with its body; 404 `topology.none_published` when there is none |
| `GET /api/v1/qualifications/topology/versions` | `competence.topology.read` | every version, newest first, without bodies |
| `GET /api/v1/qualifications/topology/versions/{n}` | `competence.topology.read` | version n; 404 `topology.not_found` |
| `GET /api/v1/qualifications/topology/draft` | `competence.topology.write` | the draft as its editors read it (below); 404 `topology.no_draft` |
| `POST /api/v1/qualifications/topology/draft` | `competence.topology.write` | Edit draft: the draft, started from the newest published version when there is none |
| `DELETE /api/v1/qualifications/topology/draft` | `competence.topology.write` | Discard draft; 204 |
| `PUT /api/v1/qualifications/topology/draft/groups/{code}` | `competence.topology.write` | a group saved whole (the body's code is the address's); a new one when the code is new; answers the draft |
| `DELETE /api/v1/qualifications/topology/draft/groups/{code}` | `competence.topology.write` | a group new in the draft, and every list naming it; 409 `topology.published_item` for a published one |
| `PUT /api/v1/qualifications/topology/draft/tags/{code}` | `competence.topology.write` | a tag saved whole, likewise |
| `DELETE /api/v1/qualifications/topology/draft/tags/{code}` | `competence.topology.write` | a tag new in the draft, likewise |
| `POST /api/v1/qualifications/topology/draft/publish` | `competence.topology.write` | `{seen}`: Publish the draft as last read (its `updated_at`); answers the version |
| `POST /api/v1/qualifications/topology/draft/locks/{kind}/{code}` | `competence.topology.write` | `{lock}`: take the item's lock (`lock` null; 409 `topology.locked` while another editor's is live) or renew it (409 `topology.lock_lost` when it is no longer the item's); answers the lock, its holder's name |
| `DELETE /api/v1/qualifications/topology/draft/locks/{kind}/{code}?lock=` | `competence.topology.write` | give up one's lock; 204, also when it is gone already |
| `POST /api/v1/qualifications/topology/draft/locks/{kind}/{code}/take-over` | `competence.topology.write` | a new lock for the caller, ending another editor's; recorded |
| `PUT /api/v1/qualifications/topology/draft/layout` | `competence.topology.write` | `{code: {x, y}}`: where groups sit on the canvas (Q5b); no change, and the draft's `updated_at` stays; 400 `topology.invalid_item` for a group the draft lacks or a place beyond ±100000 |

## Administration's view (Q4)

**Qualifications topology** in Administration (`web/apps/admin/src/routes/qualifications.tsx`, at
`/admin/qualifications` and `/admin/qualifications/<n>`), opened by **See the qualifications
topology**, read-only; in More on a phone.

- **Version:** the newest published one, or the one the address names; the picker lists every
  version (`GET …/topology/versions`), each as its number and when it was published, or draft;
  version 1 says it was seeded by migration. No version published: an empty state.
- **Outline** (`@ppe/topology`'s `outline`): each top-level group, then depth first each group a
  tag opens, the first time it is reached; child groups nested under their parent (Welding
  Capability's Process, Scope, Material). Each group: its label, rule (One, Many, One, required,
  Many, at least n), top level or record, its code, Retired, the tags that open it (several: filled in
  separately under each), its description; each tag: its label, code, Retired, → the groups it
  opens, the other groups a shared tag sits in, its description. A group nothing reaches (a draft's)
  comes last, marked.
- **Card preview:** Edit Qualifications as the version builds it, from an empty card, with the
  problems and warnings as on the staff app and the Employees list's compact line; **Clear the card**;
  nothing is saved. The editor is `@ppe/qualifications`' `QualificationPicker`, the staff app's too.
- **Who:** `competence.topology.read` is in `ADMINISTRATION_PERMISSIONS` and the Administration tile's
  audience (`cmd/api/launcher.go`'s `administration`), so the built-in Manager has Administration with
  this screen alone (decided 15 Dec 2026); the Overview opens for every other Administration
  permission, not for this one, so a Manager starts here. The canvas (Open the canvas) is Q5's.

## The draft (Q5a)

ADR 0011 decision 13. One shared draft (the unique index), for **Manage the qualifications
topology**; Q5b adds the canvas, Q6 item locks and Take over.

- **Edit draft** (`StartDraft`) copies the newest published version's body into a draft numbered
  after the last version; two at once meet the unique index and both answer the same draft.
- **Item by item** (`edit.go`): a group or tag is saved whole by its code (`PutGroup`, `PutTag`), the
  other items as they are, under the draft's row lock (`UpdateDraft`, `FOR UPDATE`), so two editors
  of different items never overwrite each other: an exception to the domain contract's "update
  replaces every field" (ADR 0011, Consequences). A save refuses only what no draft may hold
  (`topology.invalid_item`: a bad code, a choice other than one or many, a negative minimum, an item
  listed twice, a label over 120 or a description over 1000 characters in a language); the rest is
  Check draft's. Only an item new in the draft is deleted
  (`DeleteGroup`, `DeleteTag`, which also take it out of every list naming it); a published one is
  retired. Codes cannot change (the code is the item's address). Edits record no event.
- **The draft as read** (`DraftView`): the version, `base` (the published version it is compared
  with), `problems` (`CheckDraft`: Check, and `published_removed` for a published item the draft no
  longer has), `changes` (`Diff`: `new`, `retired`, `restored`, `edited` with fields `labels`,
  `description`; `rule` with `choice`, `min`, `top`, `record`; `links` with `tags`, `groups`, `opens`;
  the groups first, each in the draft's order), each with its effect, and `cards_to_fix`.
- **Effects** (`effects.go`, over the port `People`, which `cmd/api/wire_competence.go` answers from
  the qualification module's list): every live person's choices are checked against the published
  version and the draft (`Validate`, all held choices kept); a card with a problem the draft finds
  and the published version does not is one to fix. A retired tag counts its holders; any other
  change but `new`, `edited` and `restored` counts the cards whose new problems lie under its item
  (a path naming its code).
- **Publish** (`Publish`, `{seen}`) refuses a draft changed since it was read (409
  `topology.draft_changed`), one Check draft finds a problem in (400 `topology.not_publishable` with
  `topology_problems`), and one that changes nothing (400 `topology.no_changes`; the canvas's layout
  is not a change), all checked again under the draft's lock; then the draft becomes published (the
  guard allows a draft's one change to published) and `competence.topology_published` records it.
  People's choices are not touched (decision 10).
- **Discard draft** deletes it; `competence.topology_draft_discarded` records its number and changes.
- **Audit:** both on entity `qualifications_topology`, id `topology.AuditEntityID` (one topology), in
  the Audit log's Settings area. Publish: before `{version}` (the version replaced), after
  `{version, changes, cards_to_fix}`; Discard: before `{version, changes}`.

### The editor

Administration's `/admin/qualifications/draft` (`routes/qualifications-draft.tsx`, helpers
`lib/topology-draft.ts`); the version view's **Edit draft** starts the draft and opens it.

- The **outline** with each group's and tag's name a button, marked New, Restored, Changed or
  Problem; tags no group lists below it. The **inspector** beside it (sticky from `lg`; on a phone
  brought into view when an item is chosen): the labels and description in English (required),
  Lithuanian and Russian; a group's choice (One, Many) and minimum, or that it is a record group; its
  tags and groups inside it, or the groups a tag opens, each in card order (up, down, take out), one
  added from a list or **New tag…** / **New group…** (English label and code, the code made from the
  label until typed; a new group inside the group or opened by the tag; **New top-level group…**
  under the outline);
  **Save** and **Undo changes** for the form; **Retire** / **Restore** and, for an item new in the
  draft, **Delete…** at once.
- **Check draft**, **Changes in this draft** with each change's effect, **Publish…** (a sheet: every
  change and its effect, the cards to fix, **Publish version n**, refused while Check draft finds a
  problem or nothing changed; a draft changed since it was read is read again and said so) and
  **Discard draft…** (asks first) in the header's ⋯.
- The draft is read again every 15 seconds while the page is in view; a failed re-read keeps the
  draft shown, one someone else published or discarded is said to be gone, and a form someone else's
  save changed under an unsaved edit says so (Q6 adds locks). While the form holds unsaved changes,
  choosing another item or leaving asks first, and New… and Publish… wait for Save or Undo.
- Check draft, the changes and their effects are decided by Go alone (`CheckDraft`, `Diff`,
  `effects`, no TypeScript twin, unlike Check and Validate, ADR 0011 decision 20): the editor shows
  the server's answer to each save.

## The canvas (Q5b)

WARE-81. The topology drawn with xyflow (`@xyflow/react`, Administration's dependency):
`routes/qualifications-canvas.tsx`, the model `lib/topology-canvas.ts`.

- **Under the site's Content-Security-Policy** (`style-src 'self'`, no inline styles): xyflow adds no
  `<style>` and sets its styles from script, which the policy allows; its stylesheet is bundled into
  Administration's CSS. `web/spikes/xyflow-csp` serves it built under the policy (launch config
  `xyflow-csp-spike`): dragging, zooming, fitting, connecting and the minimap meet no violation,
  while an inline `<style>` and a `style` attribute are refused. Light or dark follows
  `<html data-theme>`, which xyflow reads.
- **Outline / Canvas** on the version view and in the draft's editor (`useTopologyView`), remembered
  on the device; at first the canvas from 1024px wide, the outline below.
- **What it draws** (`canvasGroups`, `links`): each group a box (its name, rule, top level; its tags
  in card order, Retired struck through), an edge from each tag to each group it opens (from every
  group the tag sits in) and from a group to each group inside it. A box sits where the body's layout
  says, by group code, else where **Tidy layout** would put it (`tidyLayout`: each top-level group's
  tree in a band of its own, side by side; in a band, a column per step from the top-level group).
  Zoom, Fit View, the minimap, and **Find** (`findItems`, by label in any language or code; Enter
  zooms to the boxes found). A published version's canvas is read-only.
- **In the draft:** a box or tag chosen opens it in the inspector, with the outline's marks; dragging a
  group saves its place (`saveLayout`); a link drawn from a tag's dot adds the group to what the tag
  opens, from a group's lower dot puts the group inside it (`canLink`: not to a top-level group, not
  to itself, not twice), saved at once as the server has the item (refused while the inspector holds
  unsaved changes); **Tidy layout** saves every group's place. Links are taken away in the inspector.

## Item locks (Q6)

ADR 0011 decision 13, WARE-82: `lock.go`, `Service.Lock`, `Unlock`, `TakeOver`; migration 0094
(`competence.topology_locks`: the draft's number, the item, the lock's own id, its holder, when taken
and last renewed).

- **An item being edited is Locked for others.** The inspector takes the item's lock on the form's
  first change, renews it every 30 seconds while it holds it, and gives it up on Save, Undo or leaving
  the item. A lock lapses `LockTTL` (2 minutes) after its last renewal, by the service's clock (a
  closed tab, a sleeping laptop); a lapsed lock frees the item to the next editor. One's own live lock
  is answered as it is (another tab).
- **Each lock has an id**, which a renew and a save present (`?lock=` on the item's PUT and DELETE).
  A renew or save with a lock is refused (`topology.lock_lost`) unless the item's lock row is that one
  and the caller's (live or lapsed but not replaced), so an editor taken over is refused even after the
  new holder has saved and let go. A lock's id is answered only to its holder. A save without a lock
  (New…, a canvas link, Retire, Delete…) is refused (`topology.locked`) while another editor holds the
  item, and ends another editor's lapsed lock on it, so the sleeper's later renew or save is refused
  instead of overwriting it; the editor builds such a save from the item as the draft has it then, not
  as last read.
- **Take over** gives the caller a new lock on an item another editor holds; their next renew or save
  is refused, which drops their form's unsaved changes and says who took over.
  `competence.topology_lock_taken_over` records it (before: the version, the item, `held_by_user_id`;
  after: the item); taking a lapsed lock records nothing. The "taken over" notice stays until the next
  edit; the form is not locked again while it is set back.
- **What editors see:** `DraftView.locks` are the live locks on items the draft has, each with its
  holder's `name` (filled in by the API from the users, which Competence may not read; empty when the
  holder cannot be read) and `mine`. Another's lock marks the item Locked in the outline and on the
  canvas; its inspector is read-only, with a note naming the editor and **Take over**. The Publish dialog
  lists who is still editing: Publish and Discard draft clear the locks (Discard by the cascade,
  Publish in its transaction), dropping their unsaved changes. Locks are never in `versions/{n}`.
- Lock changes run under the draft's row lock, so they serialise with Publish and Discard.

## Permissions

`competence.qualification.read` (**See qualifications**), `competence.qualification.write`
(**Manage qualifications**, needs the first), `competence.topology.read` (**See the qualifications
topology**), `competence.topology.write` (**Manage the qualifications topology**, needs the third),
group **Qualifications**. Administrator holds all four (from the code at start-up); migration 0091
gives the built-in Manager all but `competence.topology.write` and bumps its holders' access
versions (an existing built-in keeps its stored permissions).

## Tests

- `internal/competence/topology`: `vectors_test.go` (the shared cases: Check's loop, six levels,
  unreachable items, duplicate codes and the rest; Validate's acceptance checks), `topology_test.go`
  (0092 is the seed; the seed's lists; labels fall back to English; parsing), `service_test.go`,
  `postgres_test.go` (version 1, the guard, one draft, the seed put back).
- `@ppe/topology`: `vectors.test.ts` (the same cases), `labels.test.ts`, `outline.test.ts` (Q4: the
  order, the tags that open a group, shared tags, nesting, a group nothing reaches, a loop once).
- Q5a: `edit_test.go` (`TestEdits`: what an item save refuses, deletes cleaning every list,
  `CheckDraft`'s `published_removed`, `Diff`'s kinds and fields); `service_test.go` (`TestServiceDraft`: Edit draft once, item saves and
  refusals, the changes and their effects, Check draft, deleting only a new item, Publish only of the
  draft as read, a later draft restoring, Discard); `postgres_test.go`
  (`TestPostgresTopologyDraft`, as `ppe_app`: two Edit drafts at once, Publish and its guard, Discard,
  the events, an unknown actor); `cmd/api` `TestPostgresQualificationTopologyDraftHTTP` (the
  acceptance checks: Material made one keeps a two-Material card until saved, retired Plastic stays
  held and listed, restored by a later draft; a link taken away counted, reported `unknown_path`
  after Publish, saved without), `routes_test.go`, `http_errors_test.go`;
  Administration's `lib/topology-draft.test.ts`; `@ppe/audit` `describe.test.ts` (a Publish's changes).
- Q5b: `edit_test.go` (`TestPutLayout`), `service_test.go` (a layout save leaves the changes and
  `updated_at`), `TestPostgresQualificationTopologyDraftHTTP` (the layout route, a place for no
  group refused); Administration's `lib/topology-canvas.test.ts` (the edges, Tidy layout's bands
  and columns, places from the layout, Find, what may be linked); e2e: a manager's screen opens on
  the canvas behind Caddy, whose CSP violations the run's last step counts; `spikes/xyflow-csp`.
- Q6: `service_test.go` (`TestServiceLocks`: a lock keeps others' locks and saves out, its id hidden
  from them and refused from them; a second tab; renew; Take over recorded; a taken-over editor's renew
  and save refused, also once the new holder let go; a lapsed lock freed, and ended by a save over it;
  Publish clearing), `postgres_test.go` (Discard with a live lock, as `ppe_app`), `cmd/api` `TestPostgresQualificationTopologyLocksHTTP`
  (as `ppe_app`, two administrators: Locked by name, Take over, the stale save refused, a lapsed lock,
  Publish clearing the locks), `routes_test.go`, `http_errors_test.go`; Administration's
  `lib/topology-draft.test.ts` (the Locked mark).
- Administration: `routes/qualifications.test.tsx` (the outline's words, the empty preview, Russian),
  `lib/router.test.ts` (the version in the address; See the topology alone opens this screen, not the
  Overview); `@ppe/qualifications`' `picker.test.tsx`; e2e: a manager's Administration is this
  screen, and it fits a phone, tablet and desktop.
- `cmd/api`: `routes_test.go` (policy), `http_errors_test.go`,
  `qualification_postgres_test.go` (`TestPostgresQualificationTopologyHTTP`, as `ppe_app`).
