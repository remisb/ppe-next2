# Employee service

The people the organisation keeps (employees, candidates who may be employed later, and former
employees), the companies they are employed by, and their reusable size defaults. Package
`internal/domain/employee`, routes in `cmd/api/employee-routes.go`, table from migration
`0003_employees` (clothing size made numeric by `0012_numeric_clothing_size`, preferred
language added by `0017_employee_language`, access split into profile and sizes by 0050,
`merged_into_id` and `employee_distinct_pairs` added by 0052, `employments` by 0058). Manual §3.2
and §4.1. The names stay `employee` (the table, the package, the routes, the permissions and
the sealed audit trail's `employee.*` events) although a record may be a candidate's: renaming
them to People is ADR 0001's later step.

## Entity

| Field | Notes |
| --- | --- |
| `first_name`, `last_name` | Required (Add New Employee needs nothing else) |
| `code` | Optional; unique among live employees, case-insensitive |
| `height_cm` | Optional, 100–250; used only to *suggest* a clothing size |
| `clothing_size` | Optional EU size, a JSON number: even, 44–66 (else 400 "is not a known clothing size"; a string is refused) |
| `shoe_size` | Optional: 39–46 |
| `notes` | Optional free text |
| `preferred_language` | Optional: `en`, `lt` or `ru`, the languages the app speaks (else 400); `null` when not recorded. A CHECK in migration `0017_employee_language` holds it too. Update replaces every field, so a PUT without it clears it. The confirmation page and hand-over mode open in it when it is `en` or `ru` (order records carry it as `employee_language`) |
| `birth_date`, `nationality`, `sex` | Response only, `null` until an identity document saved with Add to Employee Record fills them (Personnel files, [personnel-service.md](personnel-service.md); migration 0048). The employee's routes never accept or change them |
| `full_name` | Derived, response only |
| `status` | Derived from the employments, response only: `employee`, `candidate` or `former` (Employment, below) |
| `company` | The open employment's company `{id, name, code}` (`code` its internal code, `''` when it has none), or `null`; response only |
| `employments` | The periods, open first, then newest; response only, on `GET /employees/{id}` and the employment routes (lists leave it out) |
| `migris` | `{submitted_on, status, responded_on, notes}` or `null` before Submit for Migris; response only, changed by the Migris routes (Migris, below) |

There is no glove size: gloves and similar PPE are no-size items.

Sizes are **defaults for future orders**. Orders snapshot the size they used, so editing an
employee never alters an existing order.

Clothing sizes were letters (S … 3XL) until migration 0012, which converted saved sizes
S→46, M→50, L→54, XL→58, 2XL→62, 3XL→66. Order lines are immutable and keep the letters
they were ordered in; new lines hold the number as a string code (`"54"`). Audit events
written before 0012 likewise keep `clothing_size` as a letter string.

## Access

An employee's **name** is every signed-in user's: Create Order, Orders, search and the
dashboards need it. The rest has two pairs of permissions (migration 0050):

- **Profile**: the code, notes, preferred language, photos, Migris, and the birth date,
  nationality and sex from an identity document. Seen with `employee.profile.read` (**See employee
  profiles**); Add New Employee, Edit (name, code, notes, language) and the photos' changes
  take `employee.profile.write` (**Manage employee profiles**, which needs it).
- **Sizes**: height, clothing and shoe size. Seen with `employee.size.read` (**See employee
  sizes**); Edit Sizes, Create Order's Save as Employee Default and the sizes on Add and Edit
  take `employee.size.write` (**Manage employee sizes**, which needs it).

Without a read permission its fields are blank (`null`, notes `""`) in every employee the API
answers, as if never recorded (`employee.Show` and `employee.Changes` with the Authorizer's field mask for `employee`: groups `profile` and `size`, A11-2), and
the employee's Changes leave them out: no `employee.sizes_changed` and no sizes on
`employee.created` without Sizes; without Profile no code, language or notes in
`employee.updated` (an event left with nothing is left out), no `employee.photo_*` and no
`employee.migris_*`.
Personnel files' own events (`personnel.*`) are theirs to decide. Create Order still resolves
lines from the size defaults on the server; the lines' sizes are the order's. Without
`employee.size.write`, Add New Employee starts with no sizes and Edit keeps the sizes as they
are, whatever the body says (the Authorizer's `employee.size.write`; the writer may not even see them). The
Assigned to search still matches a code. The migration kept every role's access: all four for
every role but the add-on roles Equipment Assignments, Testers and Personnel Documents.

## Routes

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/employees` | any authenticated | list, each as the reader may see it; `?status=employee\|candidate\|former` and `?company=<id>` (the open employment's) narrow it, an unknown status is 400 |
| `GET /api/v1/employees/{id}` | any authenticated | 404 on miss; as the reader may see it |
| `GET /api/v1/employees/by-name/{q}` | any authenticated | **filter** (the employee picker's search, ⌘K, Import Documents' person step): matches first, last, full name or code, case-insensitive substring, max 50; no match is `200 []` |
| `POST /api/v1/employees` | `employee.profile.write` | body: all entity fields except derived; the sizes only with `employee.size.write`; `employment: {company_id, started_on?}` adds an employee, without it a candidate |
| `PUT /api/v1/employees/{id}` | `employee.profile.write` | full replace of the same body; the sizes kept without `employee.size.write` |
| `PUT /api/v1/employees/{id}/sizes` | `employee.size.write` | Edit Sizes / the **Save** button of Create Order's size pop-up (`item-set-service.md`): `{height_cm, clothing_size, shoe_size}`, all three replaced |
| `POST /api/v1/employees/{id}/employments` | `employee.profile.write` | Employ, and Move to Another Company with `end_current: true`: `{company_id, started_on?, end_current?}`; answers with the employee and their employments; 409 while employed (without `end_current`) or for an overlap, 400 for a company not live |
| `PUT /api/v1/employees/{id}/employments/{eid}` | `employee.profile.write` | Edit Employment: `{company_id, started_on, ended_on}`, all replaced; 409 for an overlap or a second open period |
| `POST /api/v1/employees/{id}/employments/{eid}/end` | `employee.profile.write` | End Employment: `{ended_on}`, the day they left; 409 when it has ended |
| `DELETE /api/v1/employees/{id}/employments/{eid}` | `employee.profile.write` | removes a period entered by mistake (soft); answers with the employee |
| `POST /api/v1/employees/{id}/migris` | `employee.profile.write` | Submit for Migris, anyone: `{submitted_on}`, required; the status becomes `waiting` and an earlier answer, its day and notes are cleared; answers with the employee |
| `PUT /api/v1/employees/{id}/migris` | `employee.profile.write` | Update Migris: `{status, responded_on, notes}`, all replaced; 409 (`employee.migris_not_submitted`) before a submission, 400 for an answer before the submission; answers with the employee |
| `DELETE /api/v1/employees/{id}` | `employee.employee.delete` | soft delete; 409 (`employee.ErrHoldsAssets`, naming them) while they hold company assets, checked under the employee's row lock, which giving an asset share-locks |
| `POST /api/v1/employees/similar` | `employee.profile.write` | Add New Employee's check (and Merge with…'s, which passes the employee being merged as `except_id`), body `{first_name, last_name, except_id?}` (names in the body, out of the address and logs): `[{employee, kind}]`, at most 5, `same_name` first |
| `GET /api/v1/employees/possible-duplicates` | `employee.employee.merge` | `[{a, b, kind}]`, the older record as `a`; pairs marked Not the Same Person left out |
| `POST /api/v1/employees/distinct-pairs` | `employee.employee.merge` | Not the Same Person, `{employee_a, employee_b}`; 204, again changes nothing |
| `GET /api/v1/employees/{id}/merge/{remove}` | `employee.employee.merge` | Merge Employees' review: `{keep, remove, contents}` |
| `POST /api/v1/employees/{id}/merge/{remove}` | `employee.employee.merge` | Merge Employees: the record kept as chosen (the Edit body); answers with it |

A read of a record merged into another (`GET /employees/{id}`, its Changes) is a 404 whose
`existing_id` is the record kept; the app opens that one. Adding or editing with a code a live
employee has is a 409 whose `existing_id` is that employee.

## Audit

`employee.created` (after = sizes), `employee.updated` (the changed first and last name, code
and preferred language before/after, and `notes_changed: true` when the notes changed, never
their text), `employee.sizes_changed` (before/after sizes, only when a size default actually
changes, from either PUT), `employee.deleted`; `employee.merged`, `employee.merged_away`,
`employee.marked_distinct` and, on orders, `order.employee_merged` (Duplicates and merging);
`employee.employed`, `employee.employment_changed`, `employee.employment_ended` and
`employee.employment_removed` (Employment); `employee.migris_submitted` and
`employee.migris_updated` (Migris). One PUT that changes both details and sizes
records both events. Each is written in the same transaction as the change, from the row read
under `FOR UPDATE`. They read on the Audit log and the employee's Changes
([audit-service.md](audit-service.md)).

## Employment

A person is employed by the organisation's companies ([company-service.md](company-service.md))
for **periods** (`employments`, migration 0058), a child of the employee: each period is
changed only through the employee, under the employee's row lock. A person may be employed by
several companies at the same time (WARE-88, migration 0095).

| Column | Notes |
| --- | --- |
| `company_id` | A company, live when the period is opened or moved to it (checked under the company's row share lock, so Delete company cannot pass it); a company deleted since keeps being named |
| `started_on` | The first day, `YYYY-MM-DD`; `null` when not recorded (the periods migration 0058 opened) |
| `ended_on` | The day the person left; `null` while open. Not before `started_on` (`employments_dates_check`) |

- **Status**, derived and never stored: any open period is an **employee**, only ended ones a
  **former employee**, none a **candidate**. The reads take it with the open periods' companies
  (`status`; `companies`, every open period's company, the one started last first, `[]` for none;
  `company`, the first of them, `null` for none). A period is read with its company's
  `company_name` and `company_internal_code` (the internal code, `''` when none; not the
  registration number). The employments are read open first, the one started last first, then
  the ended ones, newest first.
- **One open period per company** (`employments_open_company_idx`, migration 0095; until then
  one per employee, `employments_open_idx`); periods **at the same company** never **overlap**,
  read as `[started_on, ended_on)` with a missing start reaching back and a missing end forward,
  so the next period may start the day the last ended (checked by the service, `ErrOverlap`).
  Periods at different companies may overlap. Migration 0095's down refuses while anyone is
  employed by two companies.
- **Add New Employee** adds an employee of a company (the default company chosen first) from a
  day (today), or a candidate (`employment` left out). **Employ…** opens a period at a company;
  one employed now by that company is refused (`ErrEmployed`), one employed by another keeps
  that period open. **Move to Another Company…** (`end_current`) ends the open period
  `from_employment_id` on the new one's first day, which must not be before that period's start,
  and opens the next, in one transaction; `from_employment_id` may be left out while only one
  period is open, else it is refused (400); an ended one is `ErrEnded`. **End Employment…** ends
  one open period; the person stays an employee while another is open. **Edit** corrects a
  period's company and days (opening it again while another at its company is open is
  `ErrEmployed`); **Remove** is for one entered by mistake (a soft delete), and removing the only
  one makes a candidate again.
- **The list's `?company=`** matches anyone employed now by that company, whichever of their
  companies it is.
- **A document's employment** (the Document Vault's templates, `employment.*` and `company.*`):
  the one chosen, else the open one started last, else the latest started.
- Everyone who sees employees sees their employment; changing it takes **Manage employee
  profiles** (`employee.profile.write`, asked of the Authorizer). No permission of its own.
- **Candidates may receive orders and company assets** like employees; the pickers say Candidate.
- **A person Personnel files adds** (Import Documents, Scan Documents' Add New:
  `document/postgres.go`) is employed by the default company from a day not recorded, in the
  document's transaction and without an `employee.employed` event, as before companies everyone
  was an employee; with no company yet they are a candidate.
- **From before companies** (migration 0058): every live employee got one open period at the
  default company with `started_on` not recorded; where Personnel's Mark Employment Ended had a
  day (`personnel.subjects.employment_ended_on`, now `vault.people`'s) it closed the period. Mark Employment Ended
  itself still keeps its own day for retention (ADR 0007); reading it from the employment is a
  later change.

Events, on the employee (each names the period, `employment_id`, and its company then):

| Event | Payload |
| --- | --- |
| `employee.employed` | after: `company`, `company_id`, `started_on` |
| `employee.employment_changed` | the changed `company`/`company_id`, `started_on`, `ended_on`, before and after |
| `employee.employment_ended` | after: the period with its `ended_on` |
| `employee.employment_removed` | before: the period |

On screen: the People list's tabs **All** (everyone, where the list opens; WARE-72, People until WARE-83),
**Employed** (Employees until WARE-85), **Candidates**, **Former** and **Migris** (Migris, above; after Former
since WARE-85) (with counts, each status's badge on a row
where statuses mix;
**Missing a size** counts anyone not a former employee), a **Company** column and filter when
there is more than one company (not on Candidates and Former), and Status and Company in Export
(`web/apps/workwear/src/routes/employees.tsx`, `lib/employee-export.ts`). The list, the employee's
header, the Overview's Employment card and the Employment section name the company by its internal code, its
name on pointing at it and after it for a screen reader, and by its name when it has none (WARE-87,
`components/company-short.tsx`); the Company sort follows what is shown, while the filter, Export, the
Employment sheets and their confirmations keep the name. Where several companies employ the
person now (WARE-88), each is shown: the list's Company column, the line under the name, the stacked
row and the header join them with commas (`CompaniesShort`), Export joins their names, and the
Overview's card has a line each. The employee's page has
the **Employment** section (`components/employment-section.tsx`, rules `lib/employment.ts`) and a
Candidate or Former employee badge under the name: **Employed by** lists every open employment;
**Employ…** is offered to an employee too, with the companies not employing them now; **Move to
Another Company…** (with **From company** while several are open, sent as `from_employment_id`) and
**End Employment…** (asking which company while several are open) act on one of them. Merge's
refusal names the company both records are employed by.

## Migris

Migris is Lithuania's migration information system, where a foreign person's documents are
submitted, for a temporary residence permit say. The staff record when they submitted a
person's documents and Migris's answer (WARE-70, migration 0089: the `employees.migris_*`
columns, part of the profile). Anyone may be submitted: a candidate, an employee (again, when their
permit nears its end, for an extension) or a former employee (WARE-72, 14 Dec 2026, which undid
WARE-71's candidates only of the day before).

| Column | Notes |
| --- | --- |
| `migris_submitted_on` | The day the documents were submitted; `NULL` before Submit for Migris |
| `migris_status` | `waiting` (on submitting), `approved` or `rejected`; set exactly when the day is (a CHECK) |
| `migris_responded_on` | The day Migris answered, optional; never before the submission (a CHECK) |
| `migris_notes` | Up to 2,000 characters; `''` before a submission (a CHECK) |
| `migris_valid_until` | The permit's last day (WARE-73, migration 0090), typed with an Approved answer; only with a submission (a CHECK). It belongs to the permit, not the submission: a new submission keeps it, and only a new Approved answer replaces it (with none, clears it) |

- **Submit for Migris…** takes the day (required, today by default) and records
  `employee.migris_submitted` (after the day and `waiting`; before the submission it replaced, if
  any). Submitting again starts over: the status is `waiting` again and the answer, its day and the
  notes are cleared; the permit's valid until day stays.
- **Update Migris…** takes the status, the answer's day, notes and, with **Approved** only, the
  permit's **Valid until** day (400 with another status; not before the submission, nor before the
  answer's day); Waiting and Rejected keep the stored one. Refused before a submission.
  `employee.migris_updated` records the status, day and valid until that changed and
  `notes_changed: true`, never the notes' text; nothing changed records nothing. Choosing an answer
  in the app fills the answer's day with today when it is empty.
- A candidate who is employed keeps their submission, which may still be answered.
- Both take `employee.profile.write`, under the employee's row lock; the employee's other writes
  (Edit, sizes, Delete) keep Migris as it is. A merge keeps the record kept's submission; when only
  the removed record has one it moves with it (`migris_submitted_on` in `employee.merged`).
- The staff app's record header shows the **Migris** tag to a reader of the profile, as `lib/migris.ts`'
  `migrisView` says, "today" being the organisation's day (its time zone), so the weeks change at its
  midnight:
  - a candidate not submitted: grey **Migris** (anyone else not submitted: no tag);
  - **waiting** (the answer not in): **Migris 2.5 wk**, the weeks since the submission in 0.5 steps,
    rounded down, with no upper limit (Dormantas, WARE-73); green under 4 weeks shown, yellow at 4 and
    4.5, red from 5 (tokens `success`, `warning` and `destructive`: the warning token is the app's
    amber, orange in the light theme). Its details give the **Indicative decision** day, the
    submission + 28 calendar days, and once that has passed how **Late** it is, in weeks with the
    same 0.5 steps ("under 0.5 wk" in the first days), rather than a forecast moved on;
  - **answered**: no tag, unless the permit's valid until day is within 60 days or past, and the
    person is not a former employee: **Migris: ends 2027-02-12** (yellow) or **Migris: ended …**
    (red), until they are submitted again (then waiting) or a later valid until is recorded.
  Pointing at it, a tap, a click or Enter shows the submission day, the waiting time and the decision
  day or lateness, the status, the answer's day, the valid until day and the notes
  (`components/migris.tsx`). A permit ending also puts a row in the employee's **Needs attention**
  (warning, danger once ended; Person), with **Submit for Migris…** for whoever manages profiles. Actions ▾ has Submit for Migris… under Person, and
  Update Migris… once submitted. The Employees list shows the same tag after each name, by the same rules; there
  the row opens the record on a click, so the tag tells the rest on pointing or keyboard focus
  only (a tooltip, as a row's status badges do), and a tap opens the record.
- The People list's **Migris** tab (WARE-72), after **Former** (WARE-85), to a reader of the profile, lists
  everyone waiting, whose answer is not in (until Update Migris… records **Approved** or
  **Rejected** *and* the day Migris answered; approved without a day stays), and, since WARE-73,
  everyone whose permit is ending or has ended (`onMigrisList`). It opens with the most urgent first
  (Sort ▾'s first choice says **Most urgent first**): permits ending, the soonest end first, then those
  waiting, the oldest submission first. The company filter applies.
- Not built: taking the valid until day from a scanned residence permit (WARE-74, after this is
  stable on production), and keeping the notes of an earlier answer when the person is submitted again.
- Not built: an undo for a submission entered by mistake (submit again with the right day), other
  colours for an approved or rejected answer, and the temporary residence permit (LLG), a document
  of the person's to be added later.

## Duplicates and merging

One person entered twice (production, 2026-11: "Abhijith Palanil Sajeevan" and "PALANJIL
SAJEEVAN ABHIJITH") is caught when adding, found among the employees already there, and made
one record by Merge Employees (migration 0052).

**Alike names** (`employee.CompareNames`, `similar.go`). Each name's words are folded as an
identity document's MRZ holds them (`mrz.Fold`: no accents, Cyrillic transliterated, upper
case), first and last name together. **Same name** (`same_name`): the same words in any order.
**Similar name** (`similar_name`): at least two words match and they are at least two thirds of
the longer name's words (two common words, as "Mohammad" and "Islam" in two four-word names, are not enough); a word of 4 letters or more may differ from its match by one letter
(added, left out, changed, or two swapped), of 7 or more by two, and shorter words must be
equal. "Jonas Jonaitis" and "Jonas Jonaitienė" are two people; a married surname is not a slip.
Names are compared in Go over the live employees: no index serves them.

**Add New Employee** (`employee-form.tsx`) asks `similar` once both names are typed (400 ms
after the last key) and shows **This person may already be an employee** with each match, its
kind and facts, and **Use This Employee**: the Employees screen opens them, Create Order selects
them for the order. Save then reads **Add as New Employee**: a warning only, never a refusal. A
code already in use answers 409 with the employee, shown the same way.

**Possible duplicates.** Whoever holds `employee.employee.merge` sees, above the Employees list, the
first pair that may be one person, how many more, **Review** (Merge Employees on the pair) and
**Not the Same Person** (`employee_distinct_pairs`, the pair stored smaller id first, an
`employee.marked_distinct` event on each; it is never offered again).

**Merge Employees** (`employee.employee.merge`, Administrator and Manager; it needs
`employee.profile.write` and `employee.size.write`), from Review or an employee's ⋯
**Merge with…** (the second record picked, names like this one's offered first). The review
(`merge-employees-sheet.tsx`, rules in `lib/merge-employees.ts`) chooses the record kept (the
older by default) and, row by row, whose name, code, height, clothing and shoe size and language
it takes (the kept one's unless it has none); notes are both kept, one after the other. It says
what moves: orders, company assets (held now or returned), photos and Changes. Merge asks first.
In one transaction, both rows locked `FOR UPDATE` in id order (giving an asset and Mark as
Ordered share-lock the employee, so neither passes a merge):

- the record removed is soft-deleted with `merged_into_id` = the one kept (and records merged
  into it before now point at the one kept); it goes first, so the one kept may take its code;
- its orders, deleted ones included, move (`orders.employee_id`); their snapshots, receipts and
  hashes keep the name they were made with (`employee_id` is in no hash), and each gets
  `order.employee_merged` (before/after `employee_id`);
- its company assets' assignments, open and returned, move: `asset_assignments_guard` allows a
  change of `employee_id` only under `SET LOCAL ppe.employee_merge = on`, set for that one
  statement; the signed form keeps its name and hash, and the asset now names the one kept;
- its photos move, no longer the default when the one kept has one;
- its qualifications (ADR 0011) move when the record kept holds none (`contents.qualifications`,
  `moveQualifications`, [qualification-service.md](qualification-service.md)); else they stay with it;
- its employments move, removed ones too; when both records are employed now by the same
  company the merge is refused (409, `employee.ErrBothEmployed`: end one of those employments
  first), which the review says (`contents.both_employed`); open periods at different companies
  move and stay open (WARE-88). Ended periods at the same company that overlap are not checked;
  Edit corrects them;
- its Not the Same Person marks go; `ai_usage` and the audit trail stay as they are (append-only);
- the one kept is written with the chosen values; `employee.merged` on it (the fields changed,
  as `employee.updated` and `employee.sizes_changed` record them, the record merged in, and the
  ids of what moved) and `employee.merged_away` on the one removed (`merged_into_id`).

A record with identity documents (a person in the vault, `vault.people`; `personnel.subjects` before A16-3) cannot be the one removed: its data key
is sealed to its id (ADR 0007), so it is kept (the review chooses it and says why), and when both
have documents the merge is refused (409, `employee.ErrMergePersonnel`). The kept employee's
Changes include the removed record's (`audit.Query.MergedIDs`); `employee.merged` shows only the
fields the reader may see (`employee.Changes` with their mask). A merge is not undone in the app.

## Photos

An employee has any number of photos (`internal/domain/employeephoto`, migration 0037,
`employee_photos`): a JPEG or PNG of at most 10 MB, its metadata removed but for orientation,
kept in the files store (`API_FILES_TARGET`) under `employee-photos/<employee>/<photo>.jpg` (or
`.png`, by what the file is). Its name is the device's, without folders or odd characters, at most
150 characters, with the real type's extension.

- **Default.** At most one photo per employee is the default (a partial unique index). The
  first photo added becomes it; Make Default moves it; removing the default makes the oldest
  remaining photo the default. `Employee.default_photo_id` carries it to the lists' avatars.
- **Uses.** Each photo has none, one or several uses from a fixed list: `profile`, `id_badge`,
  `sizing`, `receipt` (`PHOTO_USES` in `@ppe/api-client`). They are optional and replaced as a set.
- **Removal** is a soft delete; the file stays in the store.
- **AI-coloured** (ADR 0007, PR-6, PR-7; migration 0051): Import Documents' Make Colour Photo (AI)
  saves its photo with `ai_generated` and the person's consent, `verbal` or `written`; the API
  keeps it as `consent` `{by, recorded_by_user_id, at}` (the uploader, the upload's time). Consent
  is required for such a photo and refused for any other; it may never serve as `id_badge`, on
  upload or later (400; also the table's CHECKs). The apps label it AI-coloured.
- **Access.** The employee's profile: seen (the list and the picture) with
  `employee.profile.read`; added, their uses, the default and removal with
  `employee.profile.write`. Import Documents adds a document's portrait as a photo, so adding
  one also takes `personnel.document.write` (ADR 0007; `router.restrictedAny`).
- **Routes**, under `/api/v1/employee-photos/{employee id}` (under `/employees/{id}/…` they would
  clash with `/employees/by-name/{q}`): `GET` lists (default first); `POST` multipart `file`,
  any number of `uses` and, for an AI-coloured photo, `ai_generated=true` and `consent`;
  `GET …/{photo}` the picture (`private, max-age=3600`, `nosniff`); `PUT …/{photo}`
  `{"uses": [...]}`; `PUT …/{photo}/default`; `DELETE …/{photo}`; `POST …/{photo}/edits` multipart
  `file`, an edited picture of the photo (Edit Photo, below; `employee.profile.write` only). 404 for a
  deleted employee or a photo not theirs, 413 too large, 415 not JPEG/PNG (by its bytes), 503 no storage.
- **Edit Photo** (WARE-67; migration 0088, `edited_from`):
  - The picture is edited in the browser, nothing sent until Save: a quarter turn, then Straighten
    (up to 15° either way, enlarged so no corner is empty), then its tone (Auto-fix's levels, measured once on
    the photo; Brightness and Contrast, -50 to 50), then the crop (free, square, or 3:4 for an ID badge). The
    order and arithmetic are `ww/lib/photo-edit.ts`.
  - It is kept at most 2048 pixels on its longer side, in the original's type.
  - Saving keeps it as a new photo, `edited_from` the original, checked as an upload is. In one transaction,
    the edit takes over the original's uses and default, and an AI-coloured original's label and consent.
    The original stays, shown as **Original**, until someone removes it. Its name is the original's with
    " edited" ("jonas edited.jpg").
  - Opened from each photo's Edit Photo, from the photo at the top of the employee (for whoever manages
    profiles), and from one picture dropped or chosen. A new picture's sheet offers **Save** (edited) and
    **Save as it is**; several pictures are saved as they are.
- **Audit** (on the employee): `employee.photo_added` and `photo_removed` (the file's name, type,
  size, SHA-256 and uses; an AI-coloured one's `ai_generated` and consent), `photo_uses_changed`
  (before and after), `photo_default_changed` (also when the first photo, a removed default's
  successor or the edit of the default becomes the default), `photo_edited` (the edit's facts, as
  `photo_added` has them, and `edited_from`).
- **Adding by drag and drop** (web, `lib/photo-drop.ts`): JPEG or PNG files dropped on an
  employee's row in the Employees list, anywhere on the open employee, or on the Photos section
  are added as that employee's photos (several at once, one after another; a file that is not a
  photo refuses the whole drop before anything is sent). Add Photo also takes several files. One
  picture, dropped or chosen, opens Edit Photo first (WARE-67).
- The web shows photos in an employee's Photos section and the default as the avatar in the
  Employees list; the pictures are fetched in the session cookie's sign-in and shown from object URLs, so
  the production CSP allows `img-src blob:`.
