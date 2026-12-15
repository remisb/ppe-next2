# Qualification service

A person's qualifications: the tags they hold from the qualifications topology, one row per tag
by path, checked against the newest published version when saved. Decisions in
[ADR 0011](../architecture/adr/0011-qualifications-topology.md) (14 to 17); the topology, its body
and its rules (`Check`, `Validate`, the findings' codes) in
[qualification-topology-service.md](qualification-topology-service.md).

**Status: slice Q2 built** (WARE-77): storage, the API, Merge Employees, the staff app's
Qualifications tab and Edit Qualifications…. To come: the Employees list's compact line and
filters (Q3).

- **Package:** `internal/competence/qualification` (`qualification.go`: `Card`, `View`, the
  event; `service.go`: `Get`, `Save`; `postgres.go`; `errors.go`: `InvalidError`).
- **Routes:** `cmd/api/qualification-routes.go`; wiring `cmd/api/wire_competence.go`
  (`newQualifications`, over the topology service as its port `Topologies`).
- **Migration:** `0093_competence_person_tags`.
- **Apps:** the staff app's **Qualifications** tab on the employee page and the part beside the
  list (`components/qualifications.tsx`: `QualificationsSection`, `useQualificationsSheet`),
  over `@ppe/topology`'s `buildCard`, `toggle`, `setRole`, `removeRecord`, `draftFindings`,
  `compactLines`; Needs attention's `qualifications` row (`lib/employee-page.ts`).

## Storage

`competence.person_tags`, one row per held tag:

| Column | Notes |
| --- | --- |
| `employee_id` | the person (People's shared kernel: a foreign key to `employees`) |
| `path` | the group's path, `positions/steel_fitter/level` (the topology spec's "A person's choices") |
| `tag` | the tag's code |
| `record` | a record's id inside a record group, else NULL |
| `role` | `main` or `additional`, only on `path = 'positions'` (a CHECK) |
| `added_at`, `added_by_user_id` | when the row was added; a save that keeps a row keeps them |

A unique index allows one row per person, path, tag and record. `competence.person_cards` holds
each saved card's `topology_version` (the newest published version when it was saved) and who
saved it last. `TRUNCATE users CASCADE` empties both.

## Reading and saving

- `GET` answers the card (no holdings and `topology_version` 0 before the first save) with
  `latest_version` and what that version finds in it: `problems` (a rule tightened since the card
  was saved: the card keeps its values, decision 10) and `warnings` (no position; a Welder without
  a Welding Capability record).
- `PUT` replaces the card with `holdings`. Each choice's shape is checked (a `snake_case` path
  and tag, a record that is a UUID, a role `main` or `additional`; at most 500), then the newest
  published version's `Validate`, with the card as last saved as `kept` (a retired tag held
  before may stay, decision 11). A problem refuses the save: 400 `qualification.invalid` with
  `findings`; warnings never do. The rows removed are deleted and the rows added inserted, in one
  transaction under a per-person advisory lock, the person's `employees` row share-locked (Merge
  Employees takes it for update, so the two wait for each other); a person not live is 404
  `qualification.person_not_found`.
- **Audit:** `competence.qualifications_changed` on the person (entity `employee`): before
  `qualifications_removed`, after `qualifications_added` (each left out when there are none; each choice as its codes,
  `positions: pipefitter (main)`, `welding/process: tig [record 1a2b3c4d]`) and
  `topology_version`; nothing when nothing changed. It shows on the person's Changes only to
  readers of qualifications (the employee's field group `qualification`,
  `competence.qualification.read`, as `employee.Changes` masks it).
- **Merge Employees** (decision 16): when the record kept holds no tag, the removed record's tags
  and card move to it (`moveQualifications`; `contents.qualifications` is how many, and
  `employee.merged` records it for readers of qualifications); otherwise the kept record's stay
  and the removed one's stay with it, out of sight.

## Routes

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/qualifications/employees/{id}` | `competence.qualification.read` | the card with `latest_version`, `problems`, `warnings`; 404 for a person not live |
| `PUT /api/v1/qualifications/employees/{id}` | `competence.qualification.write` | Edit Qualifications…: `{holdings}`, every choice; answers as GET; 400 with `findings` |

They sit under `/qualifications/` because the API's router cannot have
`/employees/{id}/qualifications` beside `/employees/by-name/{q}`.

## The staff app

- **Qualifications** tab, after Employment, for See qualifications (`visibleTabs`): one line per
  held position, Main first, per Welding Capability record and for Other Skills, as
  `compactLines` writes them (`Pipefitter · Main — Tack Welding: MMA`); the warnings in amber; a
  note when a rule tightened since the card was saved, which Needs attention also lists (warning,
  **Edit Qualifications…**).
- **Edit Qualifications…** (Manage qualifications), a `FormSheet` built from the newest
  published version (`buildCard`): each position with **Not held**, **Main** or **Additional**
  (choosing Main makes the earlier Main Additional), a held position's groups under it, Work
  Type before Level as the topology orders them; a tag that opens groups shows them nested;
  taking a choice away takes the choices under it; a group of one replaces its choice; Welding
  Capability's records added (**Add Welding Capability**) and removed; Other Skills' groups. A
  tag's description shows on hover (`HelpTooltip`), by its ⓘ (below the group, until closed) and
  by a long press (`@ppe/ui`'s `useLongPress`, 500 ms, which does not toggle the tag). No notes.
  Retired tags show only where held, marked **Retired**. Save shows the problems beside their
  groups (`draftFindings`: `validate`'s, and a record just added with nothing chosen) and stops;
  the API's `findings` are shown the same way.

## Tests

- `internal/competence/qualification`: `service_test.go` (a save and its event, the same choices
  again recording nothing, no Main refused with its finding, no position saved with its warning,
  malformed choices, a retired tag kept or refused, a rule tightened shown and asked to be fixed),
  `postgres_test.go` (rows kept keep `added_at`, a role change, the events, a person not live, a
  stranger as actor).
- `cmd/api`: `TestPostgresQualificationsHTTP` (as `ppe_app`: the empty card's warning, 400 with
  `findings`, a save, the employee role kept out, the event on Changes, the merge moving the
  card), `routes_test.go`, `http_errors_test.go`, `audit-routes_test.go`.
- `@ppe/topology`: `card-model.test.ts` (a Level per position, removing Steel Fitter or Tack
  Welding, a group of one, Main moving, records, the card's tree, the compact line as the handoff
  writes it); `@ppe/ui` `long-press.test.ts`; the staff app's `employee-page.test.ts` (the tab,
  the attention row) and `components/qualifications.test.tsx`.
