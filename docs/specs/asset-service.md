# Asset service (Company Assets)

**Status: the API is built (slice 2 of [ADR 0004](../architecture/adr/0004-company-assets.md)):
migration `0029_company_assets`, `internal/domain/asset`, every route below. The SIM card register (slice 3) and the asset page with Give SIM,
Return, Mark as Not Returned and Prepare Blocking Email (slice 4) are on
screen, and so are Given SIM on the employee page, card numbers in ⌘K Search and the
dashboards' Company Assets card (slice 6), Equipment & Furniture (slice 7) and Upload Signed
Form (slice 5: migration `0030_asset_signed_copies`, `internal/files`; kept in the Document Vault since its phase 5,
migration `0065_vault_signed_copies`); see below.** The product contract is the assets
brief, `../PPE-documents/GAVORT_SIM_ir_inventoriaus_apskaitos_uzduotis.pdf` (v1.0,
2026-10-08); § numbers below point to it. Terms are in
[ubiquitous-language.md §12](../ubiquitous-language.md#12-company-assets). The screens are
in the [Company Assets UX review](../ux/company-assets-ux-review.md).

Where the brief leaves a rule open, this spec does not invent one: the rule is listed under
[Open decisions](#open-decisions) with the default the build will use until it is decided,
and the code keeps that default in one place.

Package `internal/domain/asset` (the flat layout of today's domains; it moves with the
others if ADR 0001 is accepted), routes in `cmd/api/asset-routes.go`.

## Rules the service enforces (§2)

1. One asset is one physical item. A SIM card's SIM No. and Phone No. are separate fields.
2. Connection status, location and holder are separate facts. No action changes one of them
   as a side effect of another: Change Status never moves an asset, and giving or returning
   never changes the status.
3. An asset has at most one open assignment. A partial unique index enforces it, so two
   users giving the same card at once cannot both succeed.
4. Nothing returns an asset except Register Return: not an employee leaving, not Mark as Not
   Returned, not Blocked.
5. Each action is one request in one transaction, writing the asset or assignment and its
   audit events together. A failure leaves nothing behind (§7).
6. Location, office stock, With Employees and Days Held are derived from assignments and are
   never stored, so they cannot disagree.

## Entities

### Asset — table `assets`

| Field | Notes |
| --- | --- |
| `id` | UUID |
| `kind` | `SIM` or `EQUIPMENT` |
| `category` | EQUIPMENT only: `COMPUTER`, `PHONE`, `EXTERNAL_DRIVE`, `FURNITURE`, `OTHER` (§15); null for SIM |
| `inventory_no` | Required. Unique over every asset ever created; see [Numbers](#numbers) |
| `name` | EQUIPMENT: required. SIM: null (a card is named by its numbers) |
| `serial_no` | EQUIPMENT, optional. Not unique (§15 does not ask for it) |
| `sim_no` | SIM: required, text, stored as typed after trimming outer spaces, so leading zeros stay (§4); Scan SIMs stores it without spaces, in capitals. Unique among assets not soft-deleted, compared with spaces removed, letters in either case and without a 20-character ICCID's filler F (`simKey`, migration 0041) |
| `phone_no` | SIM, optional at registration (§4) and to give: a card may be given before the provider assigns its number, the form's number blank |
| `provider` | SIM: required |
| `plan` | SIM, optional; a card without one is given with the form's plan left blank |
| `non_return_value_cents`, `currency` | Optional at registration; needed to give when the asset needs a form. Currency is the organisation's (`EUR`, as for the catalogue) |
| `connection_status` | SIM only: `NOT_ACTIVATED` (default), `ACTIVE`, `BLOCKED`. Null for EQUIPMENT (§17) |
| `received_date` | SIM: the date it arrived from the provider, default today in the organisation timezone |
| `comment` | Optional free text, up to 2000. Also where another location is noted (§3) |
| `written_off_at`, `written_off_by_user_id` | Reserved for write-off, not used until it is decided |
| `created_*`, `updated_*`, `deleted_*` | As every table; reads leave out deleted assets. Deleting an asset (for one registered by mistake, refused while it has any assignment) is not built: no route or service method sets `deleted_*` |

### Assignment — table `asset_assignments`

| Field | Notes |
| --- | --- |
| `id`, `asset_id`, `employee_id` | `employee_id` references `employees` (the shared kernel) |
| `given_date` | The actual date, a calendar day; not in the future in the organisation timezone; earlier is allowed (§10) |
| `given_by_user_id`, `created_at` | Who registered it and when it was typed in, kept apart from `given_date` (§10) |
| `comment` | Optional |
| `form` | JSONB snapshot of the assignment form's data, null when the asset's category needs no form; never changes |
| `form_template_version`, `document_hash` | As the order record's `receipt_text_version` and hash: SHA-256 of the form's canonical JSON |
| `paper_form_signed` | True when given with a form (giving requires it) |
| `not_returned_at`, `not_returned_by_user_id`, `not_returned_comment`, `whereabouts` | The Not Returned mark; `whereabouts` is `WITH_EMPLOYEE` or `UNKNOWN` |
| `returned_date`, `returned_by_user_id`, `returned_at`, `return_comment` | Null while open. `returned_date` is not before `given_date` and not in the future |

Partial unique index: `(asset_id) WHERE returned_date IS NULL`. CHECKs keep the form's
three columns, the Not Returned fields and the return fields each all set or all null, a
form only with `paper_form_signed`, and `returned_date >= given_date`. Assignments are
never deleted or overwritten: the trigger `asset_assignments_guard` refuses a DELETE, a
change to the giving's columns (except whose it is, which only Merge Employees changes, under
`SET LOCAL ppe.employee_merge = on`, migration 0052), a second Not Returned mark and any
change to a returned assignment, and `ppe_app` has no DELETE on the table. Only the return and Not Returned
columns are set later, each once. The Not Returned and return comments may be empty.

An assignment read carries `employee_name`, the employee's name now, read from
`employees` (the shared kernel) as orders read it; the form keeps the name as it was.

### Derived values

| Value | Rule |
| --- | --- |
| Location | No open assignment: `OFFICE`. Open: `WITH_EMPLOYEE`, or `UNKNOWN` when marked Not Returned with whereabouts `UNKNOWN` |
| Holder | The open assignment's employee, also when Unknown (the last holder, §13) |
| Days Held | Whole calendar days in the organisation timezone from `given_date` to `returned_date`, or to today while open. Given today is 0. Responses carry it as `days_held` on every assignment |
| Summary (§3) | **Total** = live assets of the kind, not written off; **In Office** = no open assignment; **With Employees** = open assignments; **Not Returned** = open and marked. They overlap and are never summed |

## Numbers (§16)

Counters per prefix in `asset_number_counters`: `SIM` for SIM cards, then by category `PC`
(Computer), `PH` (Phone), `DRV` (External Drive), `FUR` (Furniture), `AST` (Other). No
foreign key reaches the table, so test and e2e setup empty it by name beside `TRUNCATE
users CASCADE`. The form suggests the next `PREFIX-000001`. Staff may type the company's
own number instead. Every number used is recorded in `asset_numbers` (unique,
case-insensitive; `ppe_app` may not UPDATE or DELETE it), so a number is never given to a
second asset, even after a correction or a soft delete. Taking a number `PREFIX-NNNNNN` of
the asset's own prefix raises its counter to it; the suggestion skips any number already
used. The system never changes a number by itself.

A duplicate answers 409 with the existing asset's id (`{"error", "code", "existing_id"}`, from
`asset.DuplicateError`), and the form shows *This SIM number is
already registered. Open the existing SIM card.* (§4) with a link. The same goes for an
inventory number.

## Actions

Each kind has its own permissions (migration 0049 split SIM cards' off): **SIM cards** are
seen with `asset.sim.read` (**See SIM Cards**) and changed with `asset.sim.write` (**Manage
SIMs**, which needs it); **Equipment & Furniture** is seen with `asset.equipment.read` and changed
with `asset.equipment.write` (**Manage Equipment & Furniture**; the key is older than the split).
The asset service asks the Authorizer (A11-2, `internal/domain/asset/access.go`) what the user
sees (`asset.<kind>.read`) and changes (`asset.<kind>.write`), from the token's permissions. There
is no "write implies read": a change checks read first (`Changeable`: 404, then 403), so holding
`asset.equipment.write` alone, as Administrator and Manager do, changes no item. A route that serves both kinds is open to any signed-in user to read, or to
either manage permission to write (`router.restrictedAny`), and checks the asset's kind:
a write on one asset the user sees but may not change is 403 (`asset.ErrMayNotChange`,
`Service.Changeable`, checked first), as Add SIM, Add Asset and Next number are for a kind
they may not add. Migration 0049 kept every role's access: `asset.sim.read` for every role
but the add-on roles Equipment Assignments, Testers and Personnel Documents (every signed-in
user saw SIMs), and `asset.sim.write` for every role with `asset.equipment.write`.

**SIM cards need `asset.sim.read`**, which Administrator, Manager and Employee hold. Without
it, as without `asset.equipment.read` for equipment below: the SIM register, its tiles and Add SIM
are 403 (`asset.ErrSIMsNotPermitted`; the register's PDF is refused by its route's permission), every route on one SIM card is 404, search and
the employee's assets leave SIMs out, and the apps show no SIM Cards screen (its address
shows Equipment, or the start screen), no Given SIM section, no SIM figures and no SIM Cards
tile in App Launcher. Scan SIMs' Scan needs `asset.sim.write`.

**Equipment & Furniture needs `asset.equipment.read`** (migration 0032), which only the built-in
role **Equipment Assignments** grants: not Administrator or Manager. Who holds which
computer or phone is for the people given that role. Without it (the Authorizer, from the
token's permissions):

- the register and its tiles for `EQUIPMENT` (`?kind=EQUIPMENT`, `summary/EQUIPMENT`) and
  Add Asset are 403 (`asset.ErrNotPermitted`);
- every route on one equipment item, reads and writes, its form, PDF, signed copies and
  Changes, is 404, as for an asset that does not exist (`Service.Seen`, checked first);
- ⌘K Search (`by-number`) and the employee's assets (`by-employee`) leave equipment out;
- the apps show no Equipment screen under Company Assets, no Equipment section on the
  employee page and no equipment figures on the dashboards' Company Assets card;
  `/assets/equipment` shows the SIM cards.

Giving, returning and editing equipment needs both `asset.equipment.write` and `asset.equipment.read`.
Giving, returning and editing SIMs needs `asset.sim.write` (with `asset.sim.read`). Delete employee still refuses an employee who holds any asset, and
names it. The Audit log (`audit.event.read`) keeps every event, equipment's included: it is the
complete record, and its export must match the seals.

### Add SIM, Add Asset (§4, §15)

One form, one asset at a time; no bulk entry. SIM defaults: Office, Not Activated, Received
Date today, the next SIM number; **Active** may be chosen when the card is already active.
SIM requires SIM No., Provider, Received Date and Inventory No.; Phone No., Plan and value may
be unknown yet. EQUIPMENT requires Name, Category and Inventory No. Event `asset.registered`.

Registering an asset an employee already holds goes through Register Existing Assignment
(open decision 9), never by adding it to the Office; for SIM cards that is the import below.

### Import SIM cards (go-live, open decision 9)

The SIM cards the company had before the app come from its SIM card list, a CSV file, by the
command `api -import-sims <file>` (`-` reads standard input), run as the `API_SEED_USER_EMAIL`
user (`make import-sims`, `make prod-import-sims FILE=… COMMIT=yes`; `cmd/api/import-sims.go`,
`asset.Service.ImportSIMs`). Without `-commit` it checks everything, the database's own checks
included, prints each card's number, status and holder, and writes nothing.

- Columns `sim_no, phone_no, provider, employee_name, connection_status`, in any order, no
  others; commas or semicolons; UTF-8, an Excel byte order mark ignored; blank lines skipped.
- Status: Active and Available are **Active**, Blocked **Blocked**, Not Activated **Not
  Activated**; Available means nobody holds it, so Available with a name is refused.
- A Lithuanian phone number is written as the app writes it (`37060327629` → `+370 603 27629`);
  the SIM number is kept as written; a provider not among Settings' SIM providers is noted.
- The holder is the one live employee whose name is the same name as Duplicates finds it
  (`employee.NameKey`, [employee-service.md](employee-service.md) "Duplicates and merging"):
  the same words in either order, case and accents aside, Cyrillic transliterated, hyphens
  as spaces. None, or more than one, is refused with the line.
- Every problem in the file is listed before anything is written; then the cards are written
  in one transaction, all or none, so a SIM number already registered refuses the whole file
  and running it twice imports nothing the second time.
- Each card is numbered on from the SIM counter, received today, in the Office or, held, given
  to its employee today with **no form** (the comment says it was held before the app), Blocked
  ones too; it records `asset.registered` and, held, `asset.given` with no document hash.
  A form for such a card is printed by Return and Give SIM. While it is still held, ⋯ →
  **Print Form** prints one built from the card and the holder as they are then, dated
  2026-08-03 (`asset.ImportedFormDate`; the assignment keeps the import's date) and never
  stored: printing is not giving, so the giving stays as imported, with no Upload Signed
  Form. It needs the Non-return Value, which the import leaves empty: until it is filled in
  with Edit, Print Form says so. Each print is recorded as `asset.form_printed`.

### Scan SIM cards (a trial, ADR 0005)

Newly received SIM cards are added in a batch from their carriers, so no SIM No. is typed:
**Scan SIMs**, the trial app at `/apps/sim-scan/` (`web/apps/sim-scan`, a published app, ADR 0006; on the package
`@ppe/sim-scan`). If the trial passes, its screens move into the staff app beside SIM Cards
(Scan SIMs beside Add SIM, Show PIN and PUK on a SIM's page); the API stays as it is.

- **Reading.** A carrier's front has the SIM No. as a Code 128 barcode, beside a product code
  (EAN-13, the same on every card, never taken). Its back has the PIN, the PUK and the
  provider's customer service number, and no SIM No. Both are read in the browser, three ways:
  - **A card at a time** (at the top, from 768px; a phone has the camera, below): a photo of each side, **Photo of the SIM
    No.** and **Photo of the PIN and PUK** (the phone's camera, `capture`, or a file), each read
    as it is taken. A photo fills the side read on it, whichever slot took it; a field still
    empty shows no error. Only once both photos are in and the SIM No., PIN and PUK are all
    right (`cardComplete`) does the card go to the list and the next start: at once when the
    photos filled them, else with **Next SIM** once the user has typed what was not read (the
    card's fields open by themselves once both photos are in and something is still missing).
  - **Camera**, live: front, then back, card after card; a reading is taken once it is the
    same twice in a row, or at once after **Read Now** (a photo is read once too, and the list
    checks it: a SIM No. must pass its check digit). A front already in the list is not taken
    again ("Already in the list as SIM N: not taken again."). Each reading beeps, buzzes where the
    phone can, and turns the guide green for a moment.
  - **On a phone** (below 768px) the camera is the way to scan: **Scan with the Camera** opens it
    full screen, as a camera app (`phone-camera.tsx`, a modal `<dialog>`: Escape and **Close the
    camera** end it). The newest SIMs are above the viewfinder as they are read, each a tap away
    from a sheet with its pictures and values, read only until its pencil (**Edit SIM No., PIN and
    PUK**) turns them into fields (no keyboard before), to correct a value read wrong, or remove it (a bin, **Remove SIM N**; `card-sheet.tsx`); under it **Front** / **Back** says which side is
    awaited, and the controls are the last card's picture with the count (**Review N SIMs**, back
    to the list), **Read Now** and **No Back**, with the **Torch** on the picture where the camera
    offers one (Chrome on Android). Before the first card it shows what every SIM gets (the
    provider and plan, then the value and the received date) with a pencil, **Edit For every
    SIM** (the batch's form in a sheet). **Choose Photos** is not on a phone while the camera
    can be used; where it cannot start, the camera offers it instead, and where it was not allowed it
    says how to allow it (iPhone, Android) with **Try Again**.
  - **Review on a phone** (`phone-review.tsx`): For every SIM is one line opening its sheet
    (`phone-batch-sheet.tsx`, also the camera's pencil: the provider as a row of choices, its plan
    filled in with it, always open to change; then the plan, value, received date and comment as
    label and value rows, read only until the pencil at the title's end (**Edit plan, value, date
    and comment**) turns them into fields; and Save; no ×, and closing it keeps the batch as it was); the list's state under its count ("All ready to add", or how many to fix); filters for
    what is there (**All**, **To fix**, **No back**, with counts, `Segmented`); the SIMs to fix first,
    then the rest newest first, each row opening the same sheet as on the camera; **Scan More** and
    **Add N SIMs** in a bar pinned to the screen's bottom, the list dimmed while adding.
- **Ask first.** **Clear List** asks before dropping the list and its photos, and leaving with SIMs
  not added asks too: a link out of the app (SIM Cards, Apps, a card's Open) with the app's own
  question ("2 SIMs are not added yet. Leave and drop them?"), anything else (closing the tab) with
  the browser's. Moving between the app's own tabs does not ask.
- **Added** lists each SIM added, its inventory number and SIM No., each a link to its page, with
  where it is and that its PIN and PUK are sealed; a refused batch says nothing was added and names
  the SIM ("Nothing was added: SIM 3 was refused."), above the list on a phone.
  - **Choose Photos**, taken earlier: front and back, in the order taken; a photo's side is
    what is read on it, a back pairing with the front before it, or after it when the first
    photo is a back.
- **Layout.** A card reads as photographed, in the card being scanned and in the list alike
  (`CardFields`): the front's picture and **SIM No.** on one line; the back's picture, **PIN**
  and **PUK** on the next, each line's problems under it. The values are plain text, a dash
  for none, to take little room. Only the card being scanned is edited (**Edit** turns its
  values into fields); a card in the list is not, except in a phone's card sheet (from the camera
  or the review): elsewhere a wrong one is removed and scanned again. zxing-wasm reads the barcode and tesseract.js the PIN and PUK, each in a worker of its own (`@ppe/scan-kit`'s `barcode.worker.ts` and Tesseract's; the screen and the camera's picture never wait on them; a live frame's barcode is read at 1280 px), the PIN and PUK each the number on its
  label's line, after it (`codesFromWords`); a carrier that prints a code under its label instead
  reads nothing on its back, and its PIN and PUK are typed (a known limit while there is one
  carrier layout; another provider's layout would be a hint per provider). Their files are the app's own
  (`readers/` beside the build, under `/apps/files/device/sim-scan/<version>/`), and nothing read leaves the browser but the batch itself.
- **The batch** shares what Add SIM asks per card, chosen once and filled in from Settings
  (the default provider, its plan, the default Non-return Value, today): provider (required),
  plan, Non-return Value, Received Date (not later than today) and comment. Each card is its
  SIM No. and its PIN and PUK, both or neither. **For every SIM** shows them read only, a label
  and its value a line (those set only), with an edit icon at its top right; it flips over (turning about its top
  edge; no motion where the device asks for less) to the form, and **Save** or **Cancel**
  (Escape) flips it back. With no provider to fill in, it opens on the form, without Cancel.
  Saving changes this batch only, never Settings.
- **The review list** shows each card with its pictures, and marks it as
  `POST …/sim-cards/batch/check` does: a SIM No. that is not an ICCID (`89` and 17 more digits,
  the filler `F` allowed) or whose 19th digit does not check (Luhn), the same card twice in the
  batch, a card already in the register (with a link to it), a PIN not 4 to 8 digits, a PUK not
  8, only one of them. A card without its back (added without codes) or without its front is a
  note, not a problem. **Add N SIMs** waits until no card has a problem. Add and Edit SIM keep
  their own rules: only a scanned card must be an ICCID.
- **Add** (`asset.Service.AddSIMs`, the import's core): all or none, in one transaction, at most
  100 cards; each numbered on from the SIM counter (read before the write: a batch whose numbers
  another batch took at the same moment has written nothing and is numbered again, up to 3 more
  times, as the go-live import is), Not Activated, in the Office, recording
  `asset.registered` (with `"sim_codes": "set"` when it has codes, never the codes) and its
  sealed PIN and PUK. A card refused there is a 400 or 409 with its `index`; one already in the
  register names it (`existing_id`).
- **One card, one SIM No.** A 20-character ICCID ends in the filler `F`, which a barcode or a
  typed number may leave out, so `…5135` and `…5135F` are the same card everywhere: the unique
  index (migration 0041) and `simKey` compare without it. Add SIM refuses the other form too.
- **The trial reports as itself** (`X-PPE-App: sim-scan`, its App Launcher slug), so the Audit
  log's sources, the error list and Usage name it Scan SIMs. Its batch settings are its own small logic,
  not the staff app's helpers (a recorded deviation from "shared code is in packages" for the
  trial; the merge uses the staff app's).
- **In the browser** pictures and codes live in the screen's memory only (never localStorage,
  sessionStorage or IndexedDB), go when the screen is left or the batch is added, and leaving
  with cards not yet added asks first. Opening the app's PIN and PUK tab is not leaving: Scan
  stays mounted, hidden, so its list, pictures and For every SIM are there on coming back; its
  camera stops while hidden. PIN and PUK itself is mounted only while open. Nothing read is ever put in an error, since browser
  errors reach System's error list.
- **At most 100 cards** a batch (`MAX_CARDS`, `asset.MaxScannedSIMs`): Choose Photos reads only the
  photos the list still has room for, the camera takes no card once it is full, and the screen says
  so ("At most 100 SIMs can be added at once").
- **The API's check** answers by index, but the list may change before it arrives: the screen keeps
  the cards found in the register by SIM No. (`registeredOf`, `registeredMarks`), and drops an
  answer to a list that has changed since.

### PIN and PUK

A SIM card's PIN and PUK, as printed on its carrier, are kept **sealed** (ADR 0005): AES-256-GCM
under `API_SIM_CODES_KEY` (`internal/sealbox`), which the database and its backups never
hold, together in one value bound to the card's id, in `asset_sim_codes` (one row per card that
has them). They are never in an asset's JSON, an event, an error or a log line.

- **Show PIN and PUK** needs `asset.sim.read`, as seeing the card does, and no recent sign-in
  (WARE-37, ADR 0005 amendment; `sim_codes.read` was retired in migration 0055). An asset's
  `has_sim_codes` says whether it has codes, so the staff app greys out its key (Show PIN and
  PUK, among the SIM card's actions in the pane and on its page) for one without. Each Show
  records `asset.sim_codes_shown` (the SIM No., never the codes) before it answers, and the
  answer is `Cache-Control: no-store`. A card without codes is 404, recorded nothing. Shown codes
  hide again after a minute, or as soon as the tab goes to the background; in the staff app they
  show in a window (a bottom sheet on a phone) with a copy button for each, closed by Done.
- **Set** (`PUT …/sim-codes`, `{pin, puk}`) keeps them in place of any, and **clear**
  (`DELETE`) forgets them, each recording `asset.sim_codes_changed` with `{"sim_codes":
  "set"|"cleared"}`; both need `asset.sim.write`, on SIM cards only. In the trial, Show PIN and
  PUK finds a SIM by part of its number and offers **Add PIN and PUK** to one without them.
- Without the key the API does not start; losing it loses the codes (`docs/backups.md`), which
  are still on the cards' carriers.
- **The key can be changed.** Each row names the key it was sealed under (`key_id`): the API
  seals under `API_SIM_CODES_KEY` as `API_SIM_CODES_KEY_ID` (1 unless changed) and opens under
  it and `API_SIM_CODES_PREVIOUS_KEYS` (`sealbox.Keyring`). `api -rewrap sim_codes` (`make
  prod-rewrap PURPOSE=sim_codes`; `-reseal-sim-codes` and `make prod-reseal-sim-codes` are the
  same) seals every card's codes kept under another key again under the current one
  (`asset.Service.ResealSIMCodes`, on `sealbox.Rewrap`): the same codes, so nothing recorded and
  who set them kept; a card whose codes someone sets meanwhile keeps theirs; codes that do not
  open are counted by key and left, and the command fails naming those keys. It prints its counts
  as JSON by table, `{"asset_sim_codes": {...}}`. Steps in `docs/backups.md` "Changing a sealing
  key".

### Edit

Details only: numbers, provider, plan, value, name, serial, comment. Never status, location or
holder. Event `asset.updated` with the changed fields. A plan or value change never touches
an existing assignment's form (§8, §19).

### Change Status (§5)

SIM only. Any of the three statuses to any other, saved at once with no confirmation step.
Event `asset.status_changed` with the old and new status. Changing to the same status is a
no-op that writes nothing. The holder and location stay as they are.

### Give SIM, Give Asset (§6, §7, §17)

Request: employee, given date, comment, the missing plan or value if the asset lacks them,
`paper_form_signed`, and `form_hash`, the document hash of the form preview that was printed.
A plan or value the asset already has is changed with Edit, never here (400).

In one transaction the repository locks the asset `FOR UPDATE` and the employee `FOR
SHARE`, and the service checks, in this order, answering the first that fails:

| Check | Answer |
| --- | --- |
| Asset live and not written off (the route, before anything else) | 404 |
| The request's own fields, before anything is locked: `employee_id` given, the given date not in the future, the plan's length and the value's range | 400 |
| Employee live (read with the lock) | 404 `ErrEmployeeNotFound` |
| No open assignment | 409 `ErrAlreadyGiven`: *This SIM card has already been given to another employee. Select another SIM card.* (§7) |
| SIM: not Blocked | 409 `ErrBlocked`; a returned blocked card must be unblocked with the provider and set Active first (§12). A Not Activated card may be given (decided 2026-11-13): a new card can go to its holder before the provider activates it, and stays Not Activated until Change Status |
| Form data complete (a value, for a SIM and for EQUIPMENT needing a form; a SIM's phone number and plan are optional) | 400, naming the field |
| Form needed: `paper_form_signed` true | 400 |
| Form needed: `form_hash` equals the hash of the form built now | 409 `ErrFormChanged`: print the updated form |
| No form needed (furniture, other): `paper_form_signed` false and no `form_hash` | 400 |

Then it saves any plan or value filled in on the asset, inserts the assignment with the
form snapshot and hash, and records `asset.given` (and `asset.updated` when the asset changed).
The answer carries the employee's name for *SIM card given to [Employee Name].* A second
click or a second user meets the unique index or the lock and gets the 409; nothing partial
remains (§7).

`POST /api/v1/assets/{id}/assignments/preview` builds the form and its hash from the
employee, date, plan and value without writing, for Print Form (fetched ahead) and the asset's form page; an asset
that needs no form is 404 `ErrNoForm`. Printing is not giving (§8).

The form is stored as JSONB, which reorders keys. Reading it back decodes it into the
form's struct and encodes it again, which gives the hashed bytes, and checks them against
`document_hash`.

### Return (§11)

Request: return date (default today, not before the given date, not in the future) and an
optional comment. Sets the return fields on the open assignment; the asset is in the Office
again. The status does not change. The Not Returned mark, the form and the signed copy stay
on the assignment. Event `asset.returned`. Returning an asset with no open assignment is
409.

### Mark as Not Returned (§13)

Request: whereabouts (`WITH_EMPLOYEE` or `UNKNOWN`) and a comment. Sets the mark on the open
assignment once. The asset stays with its holder and out of office stock. Event
`asset.marked_not_returned`.

### Prepare Activation Email and Prepare Blocking Email (§14)

The emails asking a SIM card's provider to activate the card or to block it. Each is built
by the API from its mail template, `sim.activation` or `sim.blocking`
([mail-template-service.md](mail-template-service.md)), which administrators edit on Mail
Templates.

- `GET /api/v1/assets/{id}/emails/{activation|blocking}` (`asset.sim.write`) returns
  `{to, cc, subject, body, missing}`. `asset.Service.PrepareEmail` gives the `asset.Mailer` the
  card's numbers, plan and provider, its holder, the user and today.
- The composition root adds the provider's e-mail, the provider's default plan for a card
  without a plan of its own (the plan Give SIM fills in), and the company's name from Settings,
  and the user's e-mail for a Cc to themself.
- A field without a value shows in brackets, such as `[Provider E-mail]`, and is listed in
  `missing`.
- Nothing is sent, changed or recorded. Only SIM cards have these emails; another kind is
  400.

The first copy or **Send Email** of each opening records `asset.activation_email_prepared` or
`asset.blocking_email_prepared` (`POST /api/v1/assets/{id}/emails/{kind}/copied`,
`asset.sim.write`, 204). The event holds the SIM and phone numbers, the provider and, when the
card is held, the assignment and its holder.

The default blocking subject is `SIM blocking request - {{sim.phone_number}}`, and its body
is the one §14 gives. Before mail templates, the web app built the blocking text itself, and
the route `POST /api/v1/assets/{id}/blocking-email` recorded the copy.

### Upload Signed Form (§9, slice 5)

A scan or photo of the signed form for one assignment, any time after giving, also after the
return. Only an assignment with a form takes one (furniture's is 404 `ErrNoForm`). The copy
stays with its assignment when the asset later goes to someone else.

- **What is accepted** (open decision 2): PDF, JPEG or PNG, read from the file's first bytes,
  never its name or the browser's type; at most 10 MB (413); anything else 415. A photo's
  EXIF, XMP, IPTC and comments are removed (`files.Clean`), keeping only its orientation, so
  it still shows the right way up; a PNG loses its text and EXIF chunks. A PDF is kept as sent.
- **Uploading again** adds a copy: the newest is the one shown, the earlier ones stay, listed
  under the assignment. Nothing is replaced or deleted.
- **Where it is kept**: the Document Vault (ADR 0008 decision 10; `vault-service.md`, "Signed
  copies"), through the `SignedForms` port (`signed_copy.go`: `Add`, `Of`, `Open`, `Holding`),
  adapted in `cmd/api/wire_vault.go`. An assignment's copies are one document of type
  `asset.signed_form`, each copy a version (and its file) with the copy's id, linked to the asset
  and the employee. The file goes into `internal/files`' `Store` behind `API_FILES_TARGET` (in
  production a private Spaces bucket of its own with versioning on, `docs/backups.md`,
  "Uploaded files"; in development the folder `.files`), first, under
  `vault/<document>/<copy>.<ext>`, then the vault's rows, the job reading its text and this
  event in one transaction, so a row never names a missing file. Without a store, uploads are
  503 `ErrNoStorage`. The service keeps its own checks (the type, the size, an assignment with a
  form) before it calls `Add`.
- **Before the vault** (migrations 0030 to 0064) each copy was a row of `asset_signed_copies`
  under `signed-copies/<assignment>/<copy>.<ext>`. Migration 0065 moved every row into the
  vault with the same id, object key, name, type, size, SHA-256, time and uploader (no object
  moved); the table is frozen (`ppe_app` may only read it) and is dropped a release later.
  `api -vault-backfill` checks the move and the files, and with `-commit` moves a copy the
  previous release wrote during the deploy.
- **Reading** a copy streams it through the API as an attachment
  (`Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Cache-Control:
  private, no-store`), with the type checked on upload: never shown inside the page, so the
  CSP is unchanged. Anyone who may see the asset (its kind's read permission) may read it,
  as they read the form.
- **Assignments** say `signed_copy_uploaded` (from `SignedForms.Holding`, the assignments
  with a document); the asset's page also lists `signed_copies` (`SignedForms.Of`), newest
  first, with the uploader's name. The register's Documents column and the employee
  page show **Signed Copy Uploaded** or **Signed Copy Missing** for a holding on a form, and
  the register filters by `signed_copy=missing`.
- Event `asset.signed_copy_uploaded`, naming the assignment, the file's name, type, size and
  SHA-256, on the asset; the vault records no event of its own for it.

## Routes

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/assets` | authenticated | paged search, query parameters (see below) |
| `GET /api/v1/assets/sim-cards.pdf` | `asset.sim.read` | Preview PDF on SIM Cards (shown in the app, then printed, downloaded or opened in a tab): every SIM card the register's filters match (`q`, `location`, `held`, `provider`, `status`, `not_returned`, `signed_copy`), in its `sort` and `dir`, never paged (more than 5000 is 400: narrow them), drawn by `internal/registerpdf` on A4 landscape in 7 pt; each page's header names the list, the print date and time in the organisation timezone, the filters and the sort; in the reader's own language (their account's `users.language`: English, Lithuanian or Russian; a `lang` parameter is refused); records nothing; an attachment `sim-cards-<YYYY-MM-DD-HHMM>.pdf` |
| `GET /api/v1/assets/summary/{kind}` | authenticated | the four tile counts, and `providers`: the kind's providers in use, for the filter |
| `GET /api/v1/assets/by-number/{q}` | authenticated | **filter** for ⌘K Search: SIM No., Phone No. or Inventory No. containing `q`, spaces ignored, max 20; no match is `200 []` |
| `GET /api/v1/assets/by-employee/{id}` | authenticated | **filter**: the employee's assignments with their assets, open first; none is `200 []` |
| `GET /api/v1/assets/next-number/{prefix}` | `asset.sim.write` or `asset.equipment.write`, the prefix's kind's | `{"inventory_no": "SIM-000002"}` |
| `GET /api/v1/assets/{id}` | authenticated | the asset with `location`, `open_assignment`, `needs_form` and every assignment, newest first; 404 |
| `POST /api/v1/assets` | `asset.sim.write` or `asset.equipment.write`, the body's kind's | Add SIM, Add Asset (201) |
| `POST /api/v1/assets/sim-cards/batch/check` | `asset.sim.write` | Scan SIMs' check: `{provider, plan?, non_return_value_cents?, received_date?, comment, cards: [{sim_no, pin, puk}]}`; `200 {problems: [{index, field, code, existing_id?, other?}]}`, every problem of every card, `[]` for none (codes `not_sim_no`, `check_digit`, `duplicate`, `registered`, `codes_incomplete`, `pin`, `puk`); a problem with what the cards share is a 400; writes nothing |
| `POST /api/v1/assets/sim-cards/batch` | `asset.sim.write` | Scan SIMs' Add, the same body: `201 {sims: [{id, inventory_no, sim_no}]}`, all or none; a refused card is a 400 or 409 with its `index` |
| `POST /api/v1/assets/{id}/sim-codes/show` | `asset.sim.read` | Show PIN and PUK: `{pin, puk}`, `no-store`, records `asset.sim_codes_shown`; 404 without codes |
| `PUT /api/v1/assets/{id}/sim-codes` | `asset.sim.write` | keeps `{pin, puk}` (204), records `asset.sim_codes_changed` |
| `DELETE /api/v1/assets/{id}/sim-codes` | `asset.sim.write` | forgets them (204); 404 without codes |
| `PUT /api/v1/assets/{id}` | the kind's manage permission | Edit, full replace of the details |
| `PUT /api/v1/assets/{id}/status` | the kind's manage permission | Change Status, `{"connection_status"}` |
| `POST /api/v1/assets/{id}/assignments/preview` | the kind's manage permission | the form and its hash, no write |
| `POST /api/v1/assets/{id}/assignments` | the kind's manage permission | Give (201) |
| `POST /api/v1/assets/{id}/return` | the kind's manage permission | Register Return, on the open assignment |
| `POST /api/v1/assets/{id}/not-returned` | the kind's manage permission | Mark as Not Returned, on the open assignment |
| `GET /api/v1/assets/{id}/assignments/{assignmentID}/form` | authenticated | the stored form and hash, for reprinting; for a SIM card still held since the import, which stored none, a form built now (`asset.ImportedFormDate`), never stored; 404 when the asset needed none |
| `POST /api/v1/assets/{id}/form-printed` | the kind's manage permission | records `asset.form_printed` for the form Give would store (Preview's body, checked as Preview checks it); 204, writes nothing else |
| `POST /api/v1/assets/{id}/assignments/{assignmentID}/form-printed` | authenticated | records `asset.form_printed` for an assignment's stored form, printed again; 204 |
| `GET /api/v1/assets/{id}/assignments/preview.pdf` | the kind's manage permission | Download PDF on Give: the form Give would store as a PDF, from `?employee=&date=&plan=&value=` (cents), checked as Preview checks it; records `asset.form_printed` (format pdf) first; an attachment `assignment-form-<number>-<date>.pdf` |
| `GET /api/v1/assets/{id}/assignments/{assignmentID}/form.pdf` | authenticated | Download PDF on an assignment: its stored form; recorded the same way |
| `GET /api/v1/assets/{id}/emails/{kind}` | `asset.sim.write` | Prepare Activation Email (`activation`) or Prepare Blocking Email (`blocking`): the email from its mail template, `{to, cc, subject, body, missing}`; SIM cards only, records nothing |
| `POST /api/v1/assets/{id}/emails/{kind}/copied` | `asset.sim.write` | records `asset.activation_email_prepared` or `asset.blocking_email_prepared` (the email copied); 204, SIM cards only |
| `POST /api/v1/assets/{id}/assignments/{assignmentID}/signed-copies` | the kind's manage permission | Upload Signed Form: `multipart/form-data`, the file in `file` (201); 413, 415, 404 without a form, 503 without storage |
| `GET /api/v1/assets/{id}/assignments/{assignmentID}/signed-copies/{copyID}` | authenticated | the copy as an attachment; 404 |
| `GET /api/v1/audit-events/assets/{id}` | authenticated | the asset's Changes, as for the other records |

Every route on `{id}`, and `kind` on the list, tiles and Add, also needs the kind's read
permission, `asset.sim.read` or `asset.equipment.read` (404 on one asset, 403 by kind); "the kind's
manage permission" is `asset.sim.write` for a SIM card and `asset.equipment.write` for an equipment
item (403 for the other kind's; see Actions).

The return and the mark act on the asset's only open assignment, so they are the asset's
routes (the contract's aggregate rule). `GET /api/v1/assets/{id}` carries the assignments
because `GET /assets/{id}/assignments` would clash with `GET /assets/by-number/{q}` in
ServeMux.

`GET /api/v1/assets` takes query parameters, the
[contract's exception](../domain-service-contract.md) for paged search lists, beside `GET
/api/v1/orders`: `kind` (required), `q` (SIM No., Phone No. or Inventory No. with spaces
ignored, or the name, serial number or holder's name), `location`, `held=true` (someone holds
it, whereabouts known or not: the With Employees tile), `employee_id`, `provider`,
`status`, `category` (equipment), `not_returned=true`, `sort` (`inventory`, the default, `name`, `phone`, `status`, `holder`,
`given`, `added`; `phone` is the phone number with spaces ignored, a card without one last either way, then the SIM No.;
`added` is when each was added, the screens' Newest first; ties by Inventory No. in the same direction), `dir`,
`signed_copy=missing` (held on a form with no signed copy yet), `page`, `page_size` (default
50, at most 100, `page` at most 1,000,000). An unknown or
repeated parameter is 400, and no match is an empty page: `{assets, page, page_size,
total}`.

## Audit

Entity type `asset`, entity id the asset's, so an asset's Changes show its whole story:
`asset.registered`, `asset.updated`, `asset.status_changed`, `asset.given`, `asset.returned`,
`asset.marked_not_returned`, `asset.signed_copy_uploaded`, and three that change nothing but are
the user's activity: `asset.form_printed` (employee, given date and document hash; on a
reprint also the assignment), `asset.activation_email_prepared` and
`asset.blocking_email_prepared`; and, for PIN and PUK,
`asset.sim_codes_changed` (`{"sim_codes": "set"|"cleared"}`) and `asset.sim_codes_shown`
(the SIM No.), never the codes. Assignment
events name the assignment and employee ids, the employee's name and the dates. They are in
`audit.Events()`, `AUDIT_EVENTS` and the Audit log's area **Company Assets** (`assets`),
with their words in `@ppe/audit`; the Audit log names an asset by its inventory number.
Giving that fills a missing plan or value records `asset.updated` before `asset.given`.

## The assignment form (§8)

A form kind per asset kind or category (SIM, computer equipment). Each has versioned
templates, like the record's wording versions, so a template can be added or reworded
without changing the process. The SIM form carries the employee's details (the company's once
a template supplies them, open decision 3; the plain layout has none), SIM No., Phone No., Inventory No., provider, plan, non-return value and
currency, the given date and signature lines. The stored form is built only from the
snapshot. Until the company supplies the templates, a plain layout with these fields is used
and marked as such.

The web form clears Paper Form Signed and asks for a reprint when the employee, asset, date or
form data change after Print Form. The server's `form_hash` check makes the same rule hold
for any client.

**Archived in the Document Vault** (ADR 0008 decision 10, phase 6; `vault-service.md`,
"Archiving"). Give tells the `asset.Archiver` port (`archive.go`) after its commit when the
assignment stored a form; it queues the form's archiving as a PDF and never fails Give. The
vault reads it through `StoredForm` (the assignment and its asset as they are, written off or
deleted too, and the stored form encoded again with its hash) and the upkeep's sweep through
`FormsSince`. A SIM card held since the import stored no form and is not archived.

## The SIM card register (slice 3)

The staff app's Company Assets, after Employees in the sidebar and rail and under More on a
phone (G then A), opens its first screen, **SIM Cards** (`/assets/sim-cards`,
`routes/assets.tsx`, rules in `lib/assets.ts`). With **Equipment** it is listed under
Company Assets in the sidebar and in a phone's More panel; on the rail, which has no room
for them, the screen switches between the two itself:

- **Tabs** (group "Status"), in place of tiles (§3's figures): All, Not Activated and
  Active, below the search and always in sight, a phone included. Blocked cards have no tab
  (they are under All, with their Blocked badge), and there are no place or Not Returned tabs: the Location filter (Office, With Employee, Unknown) holds the
  place, and a tab keeps it; Not Returned cards are not filtered here (their rows show the
  Not Returned badge). One tab is chosen at a time, keeping the location, search, provider
  and documents (`chooseTab`). Each shows how many SIMs choosing it would list
  (`tabCountQuery`: one list request, one row, for All and each of the two statuses). Each has a tooltip on hover or keyboard focus
  (`HelpTooltip`, also its description for screen readers): a status's meaning and what to
  do about it, and All's what it counts. One row everywhere, a phone and beside an open
  card included, each as wide as its words; from a tablet they lead the filters' row
  (tabs, search, Location, Provider, Documents), one line where it fits (about 1,230px of
  list, so a wide screen with no card open) and wrapping where it does not. A dashboard's figure link
  (`?show=…`) opens the screen on its tab; In Office and With Employees, which have none
  here, on Location's Office and With Employee, with All; Not Returned on the whole
  register (`registerTile`). The dashboards' Company Assets card keeps the overlap as its description.
- **Filters**: the search (numbers with spaces ignored, or a holder's name), the location
  (any, Office, with an employee, Unknown), the provider and the documents, on one line
  under the tabs, the choices shadcn's Select (Equipment has the category in place of the
  provider). On a phone all but the search fold under Filters, whose count leaves out the tabs. The location keeps the
  status, so Office with Blocked is the blocked cards in the office (§3).
- **Rows**: first the phone number (or that there is none yet) with the SIM No. under it,
  the link to the card's page (no copy button: the card copies them); then Employee, who
  holds it or where it is in one column: the holder's name (linked to the employee's page),
  Office, or Unknown (the last holder is on the card's page), with Not Returned; no Location
  column (the Inventory No. is on the card's page too); provider and plan; status; given date and Days Held; Paper form signed; comment (from `2xl` only: the headers
  wrap and the comment waits so that the columns fit beside the rail or sidebar; it is on
  the card's page). Sorted on the server, 50 a page, by phone number (`phone`: spaces
  ignored, a card without one last, then the SIM No.), Inventory No., status, employee or given
  date; it opens Newest first (`added`, descending; WARE-55), which a third click on a sorted
  column, or Newest first in a phone's Sort by, returns to. On a phone a row is the phone number (the SIM No. until there is
  one) and the status, then the SIM No., provider and where the card is.
- **Change Status** is the row's everyday action for `asset.sim.write` on a Blocked card in the
  Office: a menu of the three statuses with the brief's note. Elsewhere it is under ⋯, with the
  activation text on a Not Activated card. The choice is saved at once and announced. Edit is under ⋯.
- **Add SIM** (and Edit) is one sheet: SIM No., provider (chosen from those an
  administrator lists on Settings, the default one chosen; typed when none are listed;
  [settings-service.md](settings-service.md)) and inventory number (the next one
  suggested) and the received date (today) are required; the phone number, plan and value
  can wait (Add SIM fills in Settings' default Non-return Value and the chosen provider's default plan); a new card is Not Activated or Active. A number in use shows *This
  SIM number is already registered.* with **Open the existing SIM card**, which finds it in
  the register; a taken inventory number offers another.
- A row opens the card as Orders opens an order, at `/assets/sim-cards/<id>` (`?show=` kept
  when the register was opened on a tile); its number is the link. From `lg` the card sits
  beside the register, which keeps only Numbers, Employee and Status (stacked
  under 30rem), marks the open row, and J / K open the next or previous card on the page,
  Escape closes it; below `lg` the card replaces the register, with Back to SIM Cards. The
  card beside the register is the asset page's own detail (`components/asset-detail.tsx`),
  with the same actions; a change in either loads the other again. The asset page
  (`/assets/<id>`) stays for the employee page and ⌘K. With no card open
  a row also offers on a wide screen the one action its state calls for (Give SIM in the Office unless Blocked,
  Return while held, else Change Status) and ⋯ with the statuses, Edit, Print Form (while
  held on a signed form, or since the import), Mark as Not Returned, Prepare Activation Email (unless Active) and Prepare Blocking Email (unless Blocked). On a phone a row is two lines and carries no
  buttons.
- A Not Activated card's Change Status offers Prepare Activation Email beside its note.

## The asset page and its actions (slice 4)

`routes/asset.tsx`, the sheets in `components/asset-sheets.tsx`, the rules in
`lib/assets.ts` (`primaryAction`, `giveBlock`, `formKey`, `providerPlan`):

- **The page**: first the phone number over the SIM No., both large and unlabelled (each
  named by a tooltip on hover and to a screen reader; the first of them the heading), with
  one copy button for both, which copies `SIM: <SIM No.> | Phone: <Phone No.>`
  (`simCopyText`; the phone part left out until known); the Inventory No. below them in
  regular size; the action (Give SIM, or Return, one word whose help tooltip says what it does) and More stay in the top right
  corner, beside the phone number, which moves under them where both do not fit; three blocks, Connection (status, Change
  Status), Where (Office, With an employee or Unknown, with Not Returned) and Held by (the
  holder, linked, since when and Days Held); the activation text on a Not Activated card;
  the details; **Assignments**, newest first, each with its dates, comments, Not Returned
  mark and **Print form again** (closed at first, then as the user left them on this
  device, the heading counting them, its explanation a tooltip; an action from a sheet,
  such as Give or Register Return, opens them without changing what is remembered); and
  **Changes**.
- **Give SIM** is three numbered steps, the current one outlined and later ones greyed with
  only their title until reached: **Who and when** (the card when chosen here, the employee,
  the given date, the plan and value the card lacks, a comment), **Print the form and have it
  signed**, and **Hand over the SIM**. A step done shows a tick; Who and when folds to one line
  with **Change** once the form is printed (never while typing). The footer always says what
  is left beside the button ("Print the form, then have it signed.", "Ready: give the SIM.").
  Give Asset is the same; an item needing no form has two steps. The checkbox reads "The
  employee has signed the printed form" (Paper Form Signed in records); Print Form becomes
  Print again once printed. The fields: the employee (search), the given date (today, not later),
  the plan (optional, starting as the card's provider's default plan on Settings) and value only when the card lacks
  them, a comment. **Print Form** prints the form the API
  builds from the page itself, with no tab of its own
  (`components/print-in-place.tsx`): the form is drawn into a container only print shows,
  `index.css` hides the page and the sheet while it prints, and the browser's print dialog
  opens over the sheet. **Download PDF** saves the same form as a PDF the API draws
  (`internal/formpdf`, with pdf-mini and the Go fonts for Lithuanian and Cyrillic), to print
  from a PDF viewer or keep. Each is recorded as `asset.form_printed` (`format` print or pdf):
  Print Form records just before the dialog opens; the PDF route records before it answers.
  The sheet fetches the form a moment after its data is complete, so Print Form needs no
  request at the click. A printed form is also kept on the device per user
  (`workwear.printedForms.v1.<user>`, one per card, for a day; Give, a refused changed form and
  Sign out drop it): a page reloaded after printing, and Give opened again on that card,
  brings back the details and the printed mark. The reminder to sign comes before **Paper Form Signed**, which is enabled only
  once printed and cleared when the employee, date, plan or value change after printing.
  The button shows the first reason it cannot be used yet; a refusal from the API (given
  meanwhile, form changed) keeps what was entered.
- **The printed form** is English / Russian, like the Items Given Record: a plain layout of
  the form's data and signature lines, with no wording of terms, until the company's
  template is added (open decision 11). An assignment's **Print form again** prints its
  stored form in place and **Download PDF** saves it, each recorded. While the asset is held
  on a signed form, ⋯ → **Print Form** (on the card and its register row) prints the holder's
  form the same way, with Assignments left closed; any number of times, each recorded. A SIM
  card held since the import has it too (Import SIM cards). The page
  `/assets/<id>/assignments/<assignmentId>/form` (and `/assets/<id>/form?…` for a new one),
  which printed in a tab of its own before, still answers old links; nothing opens it now.
- **Return**: the return date (today, not before the given date, not later)
  and a comment; **Register Return to Office**.
- **Mark as Not Returned**: where it is (still with the employee, or unknown) and a
  comment; then **Prepare Blocking Email** opens at once unless the card is already Blocked.
- **Prepare Activation Email** and **Prepare Blocking Email** (`ProviderEmailSheet`): To,
  Cc (when there is one), Subject and Message from the mail template, each with Copy, and
  **Send Email**, a `mailto:` link (`mailtoHref`) that opens the user's mail app with them
  all filled in.
  - A note says what is missing: the provider's e-mail or the company's name, set once on
    Settings, or any other `[ … ]` to fill in before sending.
  - Nothing is sent and nothing changes.

## The employee page, ⌘K and the dashboards (slice 6)

- **Given SIM** on an employee's page (`components/given-sim.tsx`, from
  `GET /api/v1/assets/by-employee/{id}`): the cards they hold, then those held before, each
  linking to the card, with its dates, Days Held, Not Returned and Paper form signed.
- **Give SIM** there starts with the employee chosen; the sheet lists the cards in the
  Office (search by number), each with its status; a Blocked one is shown but
  cannot be chosen (§6). One without a phone number yet can be chosen, marked so; its form
  leaves the number blank. Changing the card after Print Form clears
  Paper Form Signed, as any other change does.
- **Delete employee** refused while they hold a card (open decision 1) says so in the user's
  language and names the cards.
- **⌘K Search** looks a search with three digits or more, or `SIM-…`, up among the cards'
  numbers (`GET /api/v1/assets/by-number/{q}`): its own group, **SIM cards**, after the
  orders; a result opens the card's page.
- **The Dashboard and the Manager Dashboard** have a Company Assets card
  (`components/assets-card.tsx`): the four figures, each opening the register on its tile
  (`/assets/sim-cards?show=in-office|with-employees|not-returned`). The register is under More on a
  phone, so this is the way there from Home.

## Equipment & Furniture (slice 7)

The same engine, screens and rules, with what differs by kind:

- **Register**: Company Assets' second screen, **Equipment** (`/assets/equipment`), which
  has the same row of tabs with counts and tooltips, without the statuses: All, In Office,
  With Employees, Not Returned (`assetTabs`, group "Location and return"; All is counted,
  With Employees is All less In Office), the category kept; search by inventory or serial number, name or
  holder; filters by category and location; columns Item / Category and Serial No. instead
  of the numbers, provider and status. A row's action is Give Asset in the Office and
  Return while held: there is no connection status (§17).
- **Add Asset** (`components/equipment-form.tsx`): Name, Category, Inventory No. (the
  category's next number suggested: PC, PH, DRV, FUR, AST), Serial No., Non-return Value,
  Comment. It starts in the Office.
- **Give Asset**: a computer, phone or external drive is given against its printed
  Equipment Assignment Form, as a SIM card; furniture and other items without a form, so
  the sheet says so and has no Print Form or Paper Form Signed (open decision 6). Which is
  which is the API's `needs_form`, so the screens never repeat the rule.
- **The asset page** has no Connection block and shows the category and serial number; Mark
  as Not Returned offers no blocking email.
- **A row** opens its item as SIM Cards opens a card, at `/assets/equipment/<id>`: beside the
  register from `lg`, which keeps Inventory No., Item and Held By and its tabs two to a row,
  with J / K and Escape; in place of it below.
- **The employee page** has **Equipment** beside Given SIM, with Give Asset; the item picker
  lists the items in the Office.
- **The dashboards' card** shows both registers' figures.

## Open decisions

| # | Question | Brief | Default until decided |
| --- | --- | --- | --- |
| 1 | Employees have no "no longer working" state; the brief assumes one. Add it? May an employee holding assets be deleted? | §2, §13 | No new state; Delete employee is refused (409 `employee.ErrHoldsAssets`) while they hold an open assignment, naming the assets. It checks under the employee's row lock, which Give share-locks |
| 2 | Where signed copies are stored and backed up, and their size and type limits. The brief says "existing rules", but none exist | §9 | **Decided** (2026-10-09): a private Spaces bucket of their own with versioning; PDF, JPEG or PNG up to 10 MB, photo metadata removed; uploading again keeps the earlier copies |
| 3 | Company name and details for forms and the blocking email | §8, §14 | **Name decided** (2026-10-28): Settings' Company name (`settings.setting.write`), which mail templates write; other details for forms still open |
| 4 | Providers' contacts and plans | §5, §14, §20 | **Decided** (2026-10-28): each SIM provider on Settings has an e-mail (where its activation and blocking emails go) and a default plan (which Add SIM and Give SIM fill in); a card's provider and plan stay free text |
| 5 | Which built-in roles get `asset.equipment.write`; whether Change Status needs its own permission | §18 | Administrator and Manager; one permission |
| 6 | Which equipment categories need a form; whether furniture does | §17 | Computer, Phone, External Drive need one; Furniture and Other do not |
| 7 | Correcting a wrong Not Returned mark, status or whereabouts | none | Status: Change Status again. The Not Returned mark cannot be removed; Register Return ends it |
| 8 | Write-off and loss | §18, §20 | Not built; `written_off_*` reserved |
| 9 | Register Existing Assignment for assets already held at go-live, with an unknown date and no form | §20 | **Decided for SIM cards** (2026-10-19): the import (Import SIM cards); the given date is the import's day, as the list has none, and there is no form. Equipment still open |
| 10 | Office stock reconciliation | §20 | Not built |
| 11 | Exact form templates | §8, §17 | The plain layout above |
