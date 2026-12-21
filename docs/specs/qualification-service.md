# Qualification service

A person's qualifications: the tags they hold from the qualifications topology, one row per tag
by path, checked against the newest published version when saved. Decisions in
[ADR 0011](../architecture/adr/0011-qualifications-topology.md) (14 to 17); the topology, its body
and its rules (`Check`, `Validate`, the findings' codes) in
[qualification-topology-service.md](qualification-topology-service.md).

**Status: slices Q2 and Q3 built** (WARE-77, WARE-78): storage, the API, Merge Employees, the
staff app's Qualifications tab and Edit Qualifications…; the Employees list's compact line,
Qualifications filter and Export column.

- **Package:** `internal/competence/qualification` (`qualification.go`: `Card`, `View`, the
  event; `service.go`: `Get`, `Save`; `postgres.go`; `errors.go`: `InvalidError`).
- **Routes:** `cmd/api/qualification-routes.go`; wiring `cmd/api/wire_competence.go`
  (`newQualifications`, over the topology service as its port `Topologies`).
- **Migration:** `0093_competence_person_tags`.
- **Apps:** the staff app's **Qualifications** tab on the employee page and the part beside the
  list (`components/qualifications.tsx`: `QualificationsSection`, edited in place by
  `useQualificationsEdit` with `@ppe/qualifications`' `QualificationPicker`, shared with
  Administration's card preview), over `@ppe/topology`'s `picker.ts` (`pickerCards`,
  `pickerOptions`, `pick`, …), `buildCard`, `toggle`, `draftFindings`, `compactLines`; Needs
  attention's `qualifications` row (`lib/employee-page.ts`).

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
| `GET /api/v1/qualifications/employees` | `competence.qualification.read` | every live person's held tags, `[{employee_id, holdings}]`, people with none left out (a merged-away record's too): the Employees list's read (Q3) |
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
- **Edit Qualifications…** (Manage qualifications): **Edit** turns the tab's part into the
  **qualification picker** in place (December 2026, after the client's *Schema autocomplete*
  demo), with **Save** and **Cancel** at its foot (sticky above the phone's bar); Needs
  attention's **Edit Qualifications…** opens the tab and starts it (or returns to the edit in
  progress, its draft kept). The draft is held by the
  employee's record (`useQualificationsEdit`), so it outlives a switch of tabs; choosing another
  person ends it. The picker is `@ppe/qualifications`' `QualificationPicker`, over
  `@ppe/topology`'s `picker.ts`, built from the newest published version:
  - **Cards** (`pickerCards`): each held position, the first **Main** and the rest
    **Additional** (decision 7 kept: exactly one Main), reordered by ↑ ↓ or a drag on a desktop
    (`movePosition`, `placePosition`; the order of the Additional ones is not saved: a card opens
    Main first, then the topology's order, `draftOf`); each record of a record group, titled by
    its heading, its first required group of one (Welding Capability's Process: **TIG**); each
    other top-level group with choices (**Other Skills**). A card's chips are its held tags, each
    under its group's name, with × (`removeChip`: the choices under it go too); × on a card takes it
    away (`removeCard`: a position with everything under it, the next one becoming Main; a record;
    a group's choices). A tag's description shows on hover (`HelpTooltip`), by its ⓘ (below the
    card, until closed) and by a long press (`useLongPress`, 500 ms); retired tags show only where
    held, marked **Retired**. No notes.
  - **One box** to type tags in, adding to a **context**: a card (chosen by its title), a list
    (**Positions**, **Welding Capability**, **Other Skills**: the top-level groups) or **All
    tags**; typing the start of a word of a list's name offers to open it, first (`matchGroups`). It offers (`pickerOptions`)
    a card's tags still to choose (`suggest`: not held, not retired; a group of one's other tags
    **replace** its choice, so a record's Process changes and its Scope and Material stay), the tags
    of a group short of its minimum first, each with the way down to its group (`Pipefitter ›
    Pipefitter Skills › Tack Welding › Methods · required`) and its description; in Positions, a
    position (the first Main); in a record group, its heading's tags, each starting a new record
    (`startsRecord`); in another group, its tags. Typing narrows them (`matchSuggestions`: a label
    in any language, the code, a group on the way). Choosing a position or starting a record makes
    its card the context. A combobox over a list drawn in place under it, opened by a tap or click,
    typing or ↓ (not by tabbing), brought into view as it opens, clear of the sticky Save and Cancel
    (pressing those, or the picker's buttons, while it is open keeps the focus in the box, so the list
    does not close and move them from under the pointer): ↑ ↓ Home End move, Enter chooses
    and keeps the list (it never saves: saves stay explicit), Escape closes the list (never the
    edit). **Required ·** names the cards' groups still short of their minimum (`pickerNeeded`).
  - **Undo last edit** steps back one change (every change, a reorder too); **Start over** returns
    to the card as last saved (itself undone by Undo); **Cancel** drops the edit.
- **Problems and warnings:** Save checks the card (`draftFindings`, `validate`'s) and stops on a
  problem, marking its chips and listing each problem by where it is (`Pipefitter › Level: Choose
  only one.`); a card a tightened rule breaks opens with them shown. Warnings stay amber notes and
  never stop a save. A choice a newer version took away (`unknown_path`, `unknown_tag`,
  `not_opened`), or newly made in a group it retired, is drawn on no card: it is listed under **No
  longer in the qualifications topology**, each with **Take away** (taking away a Main makes the
  next position Main).
- **A version published while the card is open:** the server checks Save against the newest
  version. When it refuses with `findings`, the edit reads the newest version (`GET …/topology`)
  and, if it is newer than the one the page loaded, builds the cards from it, every unsaved choice
  kept, says so above them and brings that note into view; the findings show as above, and the next
  change checks against the new version in the browser too.
- **Administration's card preview** is the same picker, from an empty card, saving nothing (Start
  over and **Clear the card** empty it).

## The Employees list (Q3)

For readers of qualifications, the list loads every person's held tags and the topology once
(`GET /qualifications/employees`, `GET /qualifications/topology`) and does the rest in the
browser, as its tabs do:

- **Compact line** under each name, one line per position (Main first), per Welding Capability
  record and for Other Skills (`compactLines`), wrapping rather than cut short; on a phone, a
  row of the card.
- **Qualifications** filter (`components/qualifications-filter.tsx`, rules `@ppe/topology`'s
  `filter.ts`): a button with how many conditions the open tab's choice makes, opening a sheet of
  three tabs (WARE-90, ways to filter put side by side for the client to choose from), as tall as
  the open tab, up to the screen's height. Each tab keeps its choice while another is open; the
  open tab's filters the list (`PeopleQualificationFilter`, `matchesQualificationFilter`).
  - **B - qualification** (the default): the qualification picker as on Edit Qualifications
    (`QualificationPicker` with `mode="filter"`: no Main or Additional, no reordering, no Required
    line or Start over), each card a condition (`pickerConditions`): a position with each tag on
    its card held under it, at its path (a Pipefitter at Level 1st, not a Steel Fitter at 1st); a
    Welding Capability card, one record holding all its tags (several cards, several records);
    each Other Skills tag, a condition of its own. **OR** (the default) shows people matching any
    card, **AND** only those matching every card (`matchesPickerFilter`). Retired tags and groups
    stay choosable (`unretired`), unmarked.
  - **A - Tag field**: one box with the chosen tags as chips inside it (JetBrains' tag fields),
    the Welding Capability ones together under *Welding Capability, one record*; typing offers
    the tags still to choose, grouped by top-level group, each with its groups (a shared tag, MMA,
    once under Positions and once under Welding Capability), retired ones marked (`tagOptions`,
    `matchTagOptions`). ↑ ↓ move, Enter adds, Backspace on an empty box takes the last added
    away, Escape closes the list. The same choice as Old, under the rules below.
  - **Old**: each top-level group's tags at any depth as toggle chips (`filterSections`), retired
    tags kept and marked. Chosen tags
  combine with OR, each matched wherever it is held (MIG/MAG under Methods finds tack welders
  and welding records alike); the tags chosen under Welding Capability form one condition, met
  by one record holding them all (TIG + Stainless: only a person with one record holding both),
  OR'd with the rest; when every one of those is a shared tag, holding them anywhere meets it
  too (ADR 0011 decision 17). **Clear** empties the open tab's choice; the filter applies on
  every tab of the list with the search and the company.
- **Export**: a **Qualifications** column, the lines joined by "; ", offered to readers of
  qualifications only, not shown at first.

## Tests

- `internal/competence/qualification`: `service_test.go` (a save and its event, the same choices
  again recording nothing, no Main refused with its finding, no position saved with its warning,
  malformed choices, a retired tag kept or refused, a rule tightened shown and asked to be fixed),
  `postgres_test.go` (rows kept keep `added_at`, a role change, the events, a person not live, a
  stranger as actor).
- `cmd/api`: `TestPostgresQualificationsHTTP` (as `ppe_app`: the empty card's warning, 400 with
  `findings`, a save, the employee role kept out, the event on Changes, the merge moving the
  card), `routes_test.go`, `http_errors_test.go`, `audit-routes_test.go`.
- Q3: `@ppe/topology` `filter.test.ts` (no filter, MIG/MAG anywhere, TIG + Stainless in one
  record, Hydraulics OR'd in, shared welding tags under Methods, a retired tag, the sections);
  the staff app's `employee-export.test.ts`; `TestPostgresQualificationsHTTP` (the list, the
  employee role kept out, a merged-away record left out).
- `@ppe/topology`: `card-model.test.ts` (a Level per position, removing Steel Fitter or Tack
  Welding, a group of one, Main moving, records, the card's tree, the compact line as the handoff
  writes it; *suggestions*: each position's own tags at its paths, required first, a group of one's
  replacements, two records, retired tags, typing) and `picker.test.ts` (positions, the first Main,
  ↑ and a drag, removing Main promoting the next; replacements and a chip taking what is under it;
  a Process starting a record, changing it keeping Scope and Material, two records apart; Other
  Skills' card, All tags, a list found by its name; a saved card's order; retired tags never
  offered); `@ppe/ui` `long-press.test.ts`; the staff app's `employee-page.test.ts` (the tab, the
  attention row), `components/qualifications.test.tsx` and `components/qualifications-edit.test.tsx`
  (Edit in place, Save, Cancel sending nothing; a version published while open: the cards rebuilt
  from it, the unsaved edit kept, the stale choice listed and taken away, a choice in a newly
  retired group listed); `@ppe/qualifications` `picker.test.tsx` (Positions first, the first chosen
  Main, two positions and ↑, Required, Enter choosing without submitting, Escape closing only the
  list, a list opened by its name, records and a replaced Process, Undo and Start over, a chip's ⓘ
  and ×, the stale list, Lithuanian) and `text.test.ts`; e2e *Edit Qualifications: one box to type
  tags in…* (from People: the list and Save in view at 375px and on a desktop, two positions and
  ↑, two records and a replaced Process, Undo, save and reload, the compact line and the filter,
  Cancel, a version published by the API while the card is open).
