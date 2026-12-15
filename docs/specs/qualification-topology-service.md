# Qualification topology service

The qualifications topology: the groups and tags a person's qualifications are chosen from (their
trades, each Main or Additional, levels, skills, welding capabilities and other skills), kept as
versions that never change once published, and the rules that check a topology and a person's
choices against it. Decisions in [ADR 0011](../architecture/adr/0011-qualifications-topology.md);
the client's lists and acceptance checks are the implementation handoff of 2026-12-15.

**Status: slices Q1 to Q4 built**: the schema, version 1 seeded by a migration, the rules in Go and
TypeScript, the read routes and the permissions (Q1, WARE-76); a person's card (Q2) and the Employees
list's compact line and filters (Q3), in [qualification-service.md](qualification-service.md);
Administration's read-only view (Q4, WARE-79, below). To come: the draft, Check draft and Publish
(Q5), item locks (Q6).

- **Package:** `internal/competence/topology` (the Competence context's first module, ADR 0001):
  `topology.go` (the body, `Parse`, `Labels.In`, the embedded `seed.json`), `check.go` (`Check`),
  `card.go` (`Holding`, `Validate`), `version.go`, `service.go`, `repository.go`, `postgres.go`,
  `errors.go`. `internal/competence/imports_test.go` keeps it from importing another context.
- **Twin:** `@ppe/topology` (`web/packages/topology`): `check`, `validate`, `resolvePath`,
  `labelIn`. Both read `testdata/topology/vectors.json` (`vectors_test.go`, `vectors.test.ts`).
  Its `outline` (Q4) lists a version for Administration.
- **Routes:** `cmd/api/qualification-routes.go`; wiring `cmd/api/wire_competence.go`.
- **Migrations:** `0091_competence_topology` (schema `competence`, `competence.topology_versions`,
  the guard, the Manager's three permissions), `0092_competence_topology_seed` (version 1).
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

For Q5: a change that takes a path away (a tag moved to another group, an `opens` link removed)
turns the choices held there into `unknown_path`, which the card cannot fix by a choice. Publish
must say how many people hold such choices, and the card must offer to drop them.

## Routes

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/qualifications/topology` | `competence.qualification.read` or `competence.topology.read` | the newest published version, with its body; 404 `topology.none_published` when there is none |
| `GET /api/v1/qualifications/topology/versions` | `competence.topology.read` | every version, newest first, without bodies |
| `GET /api/v1/qualifications/topology/versions/{n}` | `competence.topology.read` | version n; 404 `topology.not_found` |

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
  nothing is saved. The editor is `@ppe/qualifications`' `CardEditor`, the staff app's too.
- **Who:** `competence.topology.read` is in `ADMINISTRATION_PERMISSIONS` and the Administration tile's
  audience (`cmd/api/launcher.go`'s `administration`), so the built-in Manager has Administration with
  this screen alone (decided 15 Dec 2026); the Overview opens for every other Administration
  permission, not for this one, so a Manager starts here. The canvas (Open the canvas) is Q5's.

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
- Administration: `routes/qualifications.test.tsx` (the outline's words, the empty preview, Russian),
  `lib/router.test.ts` (the version in the address; See the topology alone opens this screen, not the
  Overview); `@ppe/qualifications`' `card-editor.test.tsx`; e2e: a manager's Administration is this
  screen, and it fits a phone, tablet and desktop.
- `cmd/api`: `routes_test.go` (policy), `http_errors_test.go`,
  `qualification_postgres_test.go` (`TestPostgresQualificationTopologyHTTP`, as `ppe_app`).
