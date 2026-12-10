# ADR 0010: Identity documents in the Document Vault

- **Status:** accepted (decisions made 2026-12-10); being built as A16, in six steps: A16-1 (this
  record and the tests that pin today's behaviour) built; A16-2 (the vault's identity schema,
  empty and hidden) built; A16-3 (the move, migration 0086, and Personnel files' storage on the
  vault) built; A16-4 (the vault lists them; D11 on the server) built; A16-5 (the shredding and
  the keys in the vault's code) built; A16-6 (the old tables dropped, migration 0087) in review
- **Date:** 2026-12-10
- **Scope:** backend (Go API, Postgres schemas `personnel` and `vault`, the files store), frontend
  (the staff app's Document Vault; Import Documents, Scan Documents and the employee page keep
  their routes), deployment (a data move in one migration)
- **Supersedes:** [ADR 0008](0008-document-vault.md) decision 5 ("Personnel files is not
  refactored; identity documents are linked, metadata only") and the alternative it rejected
  ("Moving Personnel files' documents into the vault ... Rejected for now")
- **Amends:** [ADR 0007](0007-personnel-files-identity-documents.md) decision 1 ("Other contexts
  never read Personnel files' tables"): its identity documents are stored in the vault's tables
- **Builds on:** [ADR 0003](0003-audit-integrity-and-retention.md) (event names never change),
  [ADR 0007](0007-personnel-files-identity-documents.md) (sealing per person, blind indexes,
  retention, Legal Hold), [ADR 0008](0008-document-vault.md) (the vault's document model);
  the foundation's decision D-07 (`remisb/foundation` `docs/review/decisions/D-07-personnel-vault.md`)

## Context

PPE has two document models. Personnel files (`internal/personnel/document`, schema
`personnel`) keeps identity documents: one data key per person under `API_PERSONNEL_KEY`, blind
indexes of the number and the personal code under `API_PERSONNEL_INDEX_KEY`, up to four JPEG
copies per document (page, front, back, portrait), retention 36 months after the exact day
employment ended, a Legal Hold per person. The Document Vault (`internal/vault/document`, schema
`vault`) keeps every other document: one data key per document under `API_VAULT_KEY`, a plain
number, one main file per version, text read by the worker, retention counted from the next
1 January, a Legal Hold per document. The vault only lists identity documents' metadata,
through a port (ADR 0008 decision 5).

The foundation's review decided on 2026-11-29 to `merge` them (D-07): one document model with
labels, one retention, one key scheme, one Legal Hold, with one condition: identity documents
keep their per-person keys and blind indexes. Its step P2 (remisb/ppe-next2#88 to #93) shared the
engines underneath, the envelope helper (`internal/sealbox`), the sealing keys' configuration and
`api -rewrap`, and the retention rule (`github.com/remisb/foundation/retention`), and left the two
models apart. This record decides how they become one.

## Decision

1. **Identity documents become vault documents, sealed per person.** The vault gains a person
   key scope beside its per-document keys: a person's data key, sealed by `API_PERSONNEL_KEY` as
   today, seals every field and copy of their identity documents. Shredding a person stays one
   key deletion. The blind indexes stay HMAC-SHA256 under `API_PERSONNEL_INDEX_KEY`, kept in the
   vault with their purpose (a document number, a personal code) and their uniqueness (one live
   document per number and issuing state, one person per personal code).

2. **The data moves by SQL, untouched.** Every id, sealed byte, object key, key id, date and
   actor is kept, as the signed copies moved in (migrations 0065 and 0076). The sealing contexts
   stay `ppe.personnel.subject_key.v1|<employee>`, `ppe.personnel.document.v1|<document>` and
   `ppe.personnel.copy.v1|<copy>`: they are the person scope's contexts, so a document is the
   same id in the vault and each copy file the same id as its copy. Nothing is opened or sealed
   again, and no object is copied. The move checks every count and byte and fails the deploy on
   any difference; its down migration writes everything back.

3. **Same flows, and the vault lists them.** Import Documents, Scan Documents and the employee
   page's Identity section keep `/api/v1/personnel/...` and `@ppe/api-client`'s shapes; Personnel
   files keeps Check, Match, Save and its rules (MRZ, supersede, Add to Employee Record, Show
   Document with a recent sign-in) and stores through the vault. The Document Vault lists
   identity documents to holders of `personnel.document.read` through a label of their own,
   `personnel`, never with their number: they are vault documents, as D-07 asks, and are
   opened on the employee page as today.

4. **Today's due days are kept.** Identity documents keep Personnel files' rule: the months of
   `API_PERSONNEL_RETENTION_MONTHS` (36) from the exact day employment ended
   (`retention.ExactDay`), that day being the one Mark Employment Ended recorded, or else the
   day, in UTC, the employee was deleted; a Legal Hold on the person keeps all their documents;
   shredding deletes everything, leaves no tombstone, clears the person from AI usage and erases
   the kept scans saved as their documents. No identity document's shredding day moves.
   `TestPostgresRetentionDueDays` pins it.

5. **The trail does not change.** Identity documents' events keep their names, entity and
   payloads (`personnel.document_recorded` … `personnel.file_shredded`, on entity `employee`),
   whoever records them (ADR 0003). `TestPostgresEventsKeepTheirPayloads` pins them, and the
   answers' shapes are pinned by `TestPostgresPersonnelAnswersKeepTheirShape`.

6. **Kept scans stay in Personnel files** (`personnel.scans`, sealed with keys of their own);
   a saved scan's document is the vault document of the same id.

7. **Two "employment ended" dates stay as they are.** Identity documents count from
   Personnel files' date (Mark Employment Ended, or the deletion); the vault's other types from
   the employment periods (`employments.ended_on`). Making them one is a later step.

## Steps

Each is a pull request that deploys alone and rolls back by redeploying the one before.

| Step | Change |
| --- | --- |
| A16-1 | This record; the tests that pin due days, events, answers, sealing and index vectors |
| A16-2 | The vault's person scope, empty and hidden (migration 0085): people, person keys, blind indexes, identity details, copy sides; identity types with no text reading, a label no one holds yet |
| A16-3 | The move (migration 0086) and Personnel files' storage on the vault; nothing visible |
| A16-4 | The label `personnel` given to `personnel.document.read`: the vault lists identity documents |
| A16-5 | The person rule in the vault's shredding; the keys and contexts in the vault's code |
| A16-6 | The old `personnel` tables dropped (migration 0087), a release after A16-3 |

## Consequences

- One document model, one shredding loop and one place that seals documents; the vault's
  search finds identity documents for those who may see them.
- The vault holds the most sensitive data the app keeps. Its label, its route lists and its
  tests must keep identity documents from anyone without `personnel.document.read`; their
  number is never shown in the vault, and no text is read from them.
- The vault has two key scopes, per document and per person, and two master keys stay apart
  (`API_VAULT_KEY`, `API_PERSONNEL_KEY`), so `api -rewrap personnel` re-seals the person keys
  wherever they are kept.
- Corrections to ADR 0008, found while planning this, left in that record as written: the
  re-sealing command is `api -rewrap vault` (not `-reseal-vault-keys`); there is one envelope
  helper, `internal/sealbox`, since remisb/ppe-next2#90; search filters on documents' labels
  (since A11-2b), not `requires`. ADR 0007's `api -reseal-personnel-keys` is likewise
  `api -rewrap personnel`, and its permission names are `personnel.document.read` and
  `.write` since A11.

## Alternatives considered

- **Re-sealing each identity document under a vault key of its own.** One key scheme, but every
  field and copy opened and sealed again in Go and each image uploaded again, a riskier move;
  and shredding a person would mean deleting each of their documents' keys. D-07 asks to keep
  the per-person keys.
- **Keeping two models on shared engines** (D-07's `keep`). Less work now, but two document
  models, two shredding loops and two Legal Holds stay.
- **Moving the vault's rule onto identity documents** (from the next 1 January, the employment
  periods). Simpler, but every due day would move later, and a deleted employee's documents
  would never be due.

## Open questions

1. **Who sees an identity document's row in the vault**: the employee page shows documents not
   on the employee record only to `personnel.document.write` (D11, enforced in the browser
   today). A16-4 enforces it in the server for the vault's list.
2. **A Personnel files DPIA** is still to write (ADR 0007, PR-10); the vault's note defers to it.
