# ADR 0011: Qualifications as a versioned topology of tag groups and tags

- **Status:** accepted (decisions made 2026-12-15); being built in six slices: Q1 (this record, the
  schema, the seeded version 1, the rule engine in Go and TypeScript, the read routes, WARE-76) built;
  Q2 (a person's card, WARE-77) built; Q3 (the Employees list's compact line and filters, WARE-78) built; Q4 (Administration's
  read-only view, WARE-79) built; Q5a (the draft item by item, Check draft, Publish, WARE-80) built;
  Q5b (the canvas, WARE-81) built; Q6 (item locks, WARE-82) built
- **Date:** 2026-12-15
- **Scope:** backend (Go API, a new Postgres schema `competence`), frontend (a new package
  `@ppe/topology`; later the staff app's Qualifications and Administration's topology screen)
- **Builds on:** [ADR 0001](0001-modular-monolith-with-bounded-contexts.md) (the planned
  Competence context: `internal/competence/<module>`, one schema per context),
  [ADR 0003](0003-audit-integrity-and-retention.md) (event names never change), the vault's
  document templates ([ADR 0008](0008-document-vault.md) decision 6: versions that never change once
  published)

## Context

The organisation records what a person can do: the trades they work in (Pipefitter, Steel Fitter,
Welder, HVAC, Electrician), each Main or Additional, a level, the skills of each trade, the welding
they can do (process, plate or pipe, material) and general skills (gas torch, hydraulics, driving).
The record belongs to the person whatever their status (a candidate, an employee or a former
employee: one `employees` row, `employee-service.md` "Employment") and is changed over time.

The client's requirements (*Kandidatų kvalifikacija*, December 2026) fixed today's lists and their
rules and said that several are not final ("kol kas"): Level 1.5 and 2nd are undefined, HVAC and
Electrician have no qualifications yet, more skills will come. An administrator expects to change
the lists monthly or more often, and other objects (certificate types, equipment, project
requirements) may later use the same kind of list. A fixed catalogue in code would need a release
for every change; a generic form builder would be more than the problem needs.

The decisions below are the client's, as settled in the implementation handoff of 2026-12-15, and
the defaults this record adds where the handoff left a choice (marked *default*).

## Decision

### The topology

1. **A topology of groups and tags.** A *group* is a named set of choices with a rule: **one** or
   **many**, and a minimum (*required* = at least the minimum). It holds tags and may hold child
   groups (Other Skills holds Cutting and working, Systems, …; Welding Capability holds Process,
   Scope and Material). A *tag* is one choice; holding it may **open** groups. Both have a code,
   labels in English, Lithuanian and Russian and a description. The three top-level groups,
   Positions, Welding Capability and Other Skills, are always on a person's card.
2. **Codes are fixed once published**; labels, descriptions and rules may change. Group codes and
   tag codes are two namespaces (`driving` is a group and a tag). A code is `snake_case`, at most 40
   characters.
3. **Shared tags and shared groups.** A tag is defined once and may sit in several groups (MMA,
   MIG/MAG and TIG are in Tack Welding's Methods and in Welding Capability's Process); a filter on it
   matches it wherever it is held. A group may be opened by several tags (Level, by Pipefitter and
   Steel Fitter); it is then filled in separately under each, so a person may be Level 1st as a
   Pipefitter and 2nd as a Steel Fitter.
4. **Order is the parent's.** A group lists its tags and child groups in card order, and a tag the
   groups it opens in card order (Steel Fitter opens Work Type before Level), so a shared tag may
   sit in another place in each group.
5. **Record groups.** A top-level group may be a record group: a person adds it any number of
   times, and each record holds its own choices for its child groups (Welding Capability). Search
   matches a record's choices together.
6. **At most five levels**, counting groups only, the top-level group as the first: Positions ›
   Pipefitter Skills › Methods is three. No loops; every group and tag is reachable from a
   top-level group.
7. **Rules tied to codes** (*default*). Three rules belong to the code `positions` and are not
   attributes an administrator sets: a held position is Main or Additional, exactly one Main when
   any is held, and a person with no position gets a warning. A held `welder` with no Welding
   Capability record (a record of the group `welding`) gets a warning. The topology must keep
   `positions` as a top-level group; the Welder warning lapses if `welder` is retired.
8. **Missing translations fall back to English.** Only the English label is required.

### Versions

9. **Versioned, immutable once published.** The topology is one JSON document per version
   (`ppe.topology.v1`), in `competence.topology_versions`; a trigger refuses changing or deleting a
   published version, as for document templates. The staff app always uses the latest published
   version. There is one shared draft at a time.
10. **Publishing never rewrites people's data.** A person's choices that break a newer rule (a group
    became **one**, or required) keep their values until that person's card is next saved, which then
    asks to fix them.
11. **Retire, don't delete.** A retired tag leaves the card's choices but stays in the Employees
    filters, marked retired; people who hold it keep it, shown retired. A later draft can restore it.
12. **Version 1 is seeded by a migration** (0092) from the client's lists; nobody holds a tag.
13. **Editing** (Q5, Q6): anyone with **Manage the qualifications topology** edits the draft item by
    item and publishes it. An item being edited is **Locked** for others, with **Take over**, which
    ends the other editor's lock and drops their unsaved edits to that item; they are told at their
    next action. **Check draft** refuses loops, chains deeper than five, unreachable items and
    duplicate codes. The Publish dialog lists every change and its effect. There is no push channel
    to the browser (*default*): an editor's lock is renewed every 30 seconds and lapses 2 minutes
    after the last renewal (a closed tab included), and an open editor reads the draft again every
    15 seconds.

### A person's qualifications (Q2, Q3)

14. **One row per held tag, by path.** Each choice is stored with its path: the top-level group,
    then each tag and group down to the group that holds it (`positions/steel_fitter/level`), and a
    record id inside a record group. Removing a tag removes the choices under it, nothing else.
15. **The card** shows only the groups a held tag opens, nested under it; no free-text notes. A tag's
    description shows on hover, by its ⓘ button and by a long press.
16. **Merge Employees** (*default*): the record kept keeps its qualifications; when only the record
    removed has any, they move to the one kept, as Migris does. Joining both would break exactly one
    Main and every `one` group.
17. **Filters** combine the selected tags with OR; the selected Welding Capability tags form one
    condition, matched inside one record, OR'd with the rest (*default*: when every selected
    welding tag is a shared one, MMA, MIG/MAG or TIG, holding them under Tack Welding's Methods
    matches too, so a filter on TIG alone finds tack welders and TIG + Stainless does not).

### Where it lives

18. **The Competence context** (*default*), as ADR 0001 planned it: `internal/competence/topology`
    (this slice) and `internal/competence/qualification` (Q2), schema `competence`, wiring in
    `cmd/api/wire_competence.go`. It imports no other context; it reaches a person by
    `employee_id` (People's shared kernel).
19. **Its own permissions** (*default*): **See qualifications** and **Manage qualifications**
    (`competence.qualification.read`, `.write`), **See the qualifications topology** and **Manage the
    qualifications topology** (`competence.topology.read`, `.write`); Administrator holds all four
    and Manager all but managing the topology. A person's qualifications are personal data, not
    special care.
20. **One rule engine, twice.** Go decides on save and publish; `@ppe/topology` gives the browser the
    same answers for the card and the filters (Check draft, the draft's changes and their effects are
    the server's alone, answered with each save of the draft: Q5a). Both read the cases in
    `testdata/topology/` (as `@ppe/mrz` and `internal/personnel/mrz` share `testdata/mrz/`).
21. **Audit events** (*default*): `competence.qualifications_changed` on a person (the tags added and
    removed), and the topology's Publish, Discard draft and Take over. Edits inside the draft are not
    recorded one by one: Publish records every change the draft holds.

## Consequences

- The client changes the lists without a release; a change reaches every card at once, and a rule
  that tightens is fixed person by person, when their card is next saved.
- The card, its rules and the filters are written once, against the topology, not per trade; the
  three code-bound rules (decision 7) are the exceptions and are named.
- A topology change and a person's data never migrate each other: codes stay, retired tags stay
  held.
- Two engines must agree; the shared cases keep them so, and Go's is the one that decides.
- The draft's item-by-item editing (Q5) is an exception to the domain contract's "update replaces
  every field", named in the spec when it is built.

## Alternatives considered

- **A fixed catalogue in code.** Simplest and typed, but every monthly change would need a release.
- **Tables per kind (positions, welding capabilities, skills).** Clear, but each new kind of list
  would need a migration and code; the topology covers them with one shape.
- **Normalised topology tables (groups, tags, links per version).** Integrity in the database, but a
  version is read whole and never changed, and Go checks the rules a database cannot (loops, depth,
  reachability); one JSON document per version is simpler and diffs cleanly.
