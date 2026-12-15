# Architecture

How the system is divided and why.

- [C4 model](c4-model.md) (and [`.html`](c4-model.html)): the system context, the containers,
  and the components of the API, the worker, the web apps, and App Launcher and the foundation
  modules, with every package's edges in tables.
- [Context map](context-map.md): the bounded contexts, what each owns, and how they depend
  on each other.
- [Order ER diagram](order-er-diagram.md) (and [`.html`](order-er-diagram.html)): the Order
  aggregate's tables, their keys and the constraints the diagram cannot show.
- [Order state machine](order-state-machine.md) (and [`.html`](order-state-machine.html)): an
  order's statuses and transitions, and the confirmation link's lifecycle.
- [SIM Card ER diagram](sim-card-er-diagram.md) (and [`.html`](sim-card-er-diagram.html)): a
  SIM card's tables in Company Assets, with its assignments, signed copies, numbers and the
  Settings defaults, and the constraints the diagram cannot show.
- [Equipment ER diagram](equipment-er-diagram.md) (and [`.html`](equipment-er-diagram.html)):
  the same tables for Equipment & Furniture, with the role that lets a user see them.
- [SIM card state machine](sim-card-state-machine.md) (and
  [`.html`](sim-card-state-machine.html)): a card's connection status and where
  it is, which change independently, and the lifecycles of its assignments and signed copies.
- Architecture decision records (`adr/`), one decision each, numbered in order. A decision
  is changed by a new record that supersedes it, never by editing an accepted one.

| ADR | Decision | Status |
| --- | --- | --- |
| [0001](adr/0001-modular-monolith-with-bounded-contexts.md) | Bounded contexts in a modular monolith, one staff app of modules | proposed |
| [0002](adr/0002-permissions-and-administration-app.md) | Editable roles of permissions; Administration as its own app | accepted |
| [0003](adr/0003-audit-integrity-and-retention.md) | Security events apart from the audit trail; retention | accepted |
| [0004](adr/0004-company-assets.md) | Company Assets: individual items, one open assignment each; register-first UI | accepted |
| [0005](adr/0005-sim-codes-and-scan-sims-trial.md) | SIM cards' PIN and PUK sealed by the app; Scan SIMs as a trial app with its own CSP | accepted |
| [0006](adr/0006-app-launcher.md) | App Launcher: hosting tiers by trust, a registry of apps, versions and channels | accepted (phases 1–2 built) |
| [0007](adr/0007-personnel-files-identity-documents.md) | Personnel files: identity documents read in the browser, sealed per person, kept employment + 3 years; AI usage and the OpenAI key | accepted (being built) |
| [0008](adr/0008-document-vault.md) | Document Vault: typed documents, sealed types with retention, templates made into locked PDFs, Postgres search, a worker on an outbox | accepted (built) |
| [0009](adr/0009-app-launcher-as-a-reusable-module.md) | App Launcher as a reusable module (Go and npm, registry and releases) embedded in each client's application | accepted (built: `remisb/applauncher` v0.3.0, the reference host `remisb/launcher-demo`); superseded in PPE by the foundation's `launcher` (A15-3c), both repositories archived after A15-5 |
| [0010](adr/0010-identity-documents-in-the-document-vault.md) | Identity documents in the Document Vault, sealed per person, moved by SQL untouched, today's due days kept; supersedes 0008's decision 5 | accepted (being built, A16) |
| [0011](adr/0011-qualifications-topology.md) | Qualifications as a versioned topology of tag groups and tags, read by one engine in Go and TypeScript; the Competence context's first module | accepted (being built, Q1 to Q6) |
