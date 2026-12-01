# Order service: Mark as Ordered

The Order aggregate: `internal/domain/order` (orders, snapshot lines, confirmations),
routes in `cmd/api/order-routes.go`, tables from migrations `0006_orders` and
`0007_order_confirmations` (`0009` in-person confirmation, `0013` wording versions,
`0015_order_soft_delete` for Delete, `0021` purchase price, `0027` a link's first opening).
Who may delete is `order.order.delete` (migration `0022`). Manual §1, §3.1, algorithm B and algorithm E. Resolution
(algorithm A) is described in [item-set-service.md](item-set-service.md).
The tables and their constraints are drawn in
[order-er-diagram.md](../architecture/order-er-diagram.md), the statuses and the confirmation
link's lifecycle in [order-state-machine.md](../architecture/order-state-machine.md) (both also `.html`).

## Statuses

Only `ORDERED` and `GIVEN` are ever stored. An unsubmitted order is client working state;
there is no draft row. The only transition is ORDERED → GIVEN through a confirmation
(Slice 6). Orders and lines are never updated otherwise; `order_lines` rejects
UPDATE/DELETE with a trigger. The exceptions, beyond the manual, are Delete below and
Merge Employees (migration `0052`, [employee-service.md](employee-service.md) "Duplicates and
merging"), which moves the removed record's orders, deleted ones too, to the record kept by
changing `employee_id` alone: the snapshot names and code stay as ordered. Each moved order
records `order.employee_merged` (before/after `employee_id`, written by the employee domain).

## Delete — `DELETE /api/v1/orders/{id}` (`order.order.delete`)

For clearing demo and test orders. It needs `order.order.delete`, which of the built-in roles
only Manager holds: Administrator and Employee get 403. Either status can be deleted. It is a soft delete: in
one transaction the live order is locked (404 if missing or already deleted),
`deleted_at` / `deleted_by_user_id` and `updated_*` are set, the order's unused electronic
links are revoked, and `order.deleted` is recorded with the record number, employee,
status, line count and total as its `before`. Nothing else changes: the row, its snapshot
lines, its confirmation evidence and its audit events stay, and record numbers are never
reused. Every read filters `deleted_at IS NULL`: Get, History, the record, the dashboards
and Replacements due; a link to a deleted order, even one already used, reads as expired
(410). 204 on success.

## Mark as Ordered — `POST /api/v1/orders` (any authenticated)

Body: `{employee_id, lines: [{catalogue_item_id, quantity, size}]}` — nothing else is
accepted (a client-sent price is a 400). In one SQL transaction the repository:

1. share-locks the live employee (404 if missing or deleted),
2. reads the preparer's name (401 if the actor is not a user),
3. share-locks the requested catalogue items,
4. takes `nextval('order_record_seq')`,
5. calls the service's build closure, which requires each item to be live and active
   (`ErrItemUnavailable`, 409), to have an accounting price and service period (`ErrPriceMissing`,
   409, naming the item), and each size to fit the item's size group (400): a CLOTHING
   line takes an EU code `"44"`–`"66"` (even) and no longer a letter, which lines ordered
   before migration 0012 keep and History and receipts still show,
6. inserts the order, its lines and an `order.ordered` audit event.

Any failure rolls everything back (a record number may be skipped). The response (201) is
the stored order with derived `record_number` (`WE-000123`) and `total_cents`.

Snapshotted on the order: employee first/last name and code, preparer name. On each line:
item name, details, size group, size, quantity, purchase price, accounting price, currency,
service period. History and receipts use only these values. The order shows and totals the
accounting price (`accounting_price_cents`); the purchase price (`purchase_price_cents`) is
null when the item had none, which never blocks an order, and on lines written before
migration `0021`. No screen shows it on an order yet.

`GET /api/v1/orders/{id}` returns a stored order with its lines. An ORDERED order also has
`link`, the confirmation link it waits on: the latest electronic one neither replaced nor
used, expired or not, as `created_at`, `expires_at` and `opened_at` (its first opening, or
null); no such link leaves it out. The order pane shows it as a fact ("Made … · opened …",
"not opened yet", or when it stopped working), and Create confirmation link asks first while
there is one, as a new link stops it working. The list (`GET /api/v1/orders`) has no `link`.

## Copy for WhatsApp (algorithm E)

Formatted client-side (`web/apps/workwear/src/lib/whatsapp.ts`): Copy for WhatsApp from the
working order in Create Order's review (the only place it is offered for an order), Share
via WhatsApp from a GIVEN order's locked receipt on its record page (`/orders/<id>/record`;
not in the order pane). Record number when stored, employee (and code), each line's
item, details, size when applicable and quantity. No prices, and since 2026-10-02 no
preparer or date. Copying or opening
WhatsApp changes no status and never claims delivery.

## History — `GET /api/v1/orders`

Any authenticated user. Reads stored orders and snapshot lines only, never live catalogue
or employee data. Newest activity first, where activity is `coalesce(given_at,
ordered_at)`.

Query parameters (an exception to the path-segment rule; see the domain contract), all
optional; anything else, or one given twice, is a 400 (as every list), naming it:

| Parameter | Meaning |
| --- | --- |
| `employee_id` | One employee's orders |
| `catalogue_item_id` | Orders with a line for that catalogue item (the item page) |
| `record` | The one order with that record number, as typed: `WE-000004`, `we4`, `WE 4` or `4` (the web app's ⌘K palette). Anything else is 400 |
| `status` | `ORDERED` or `GIVEN`; omitted = all statuses |
| `from`, `to` | `YYYY-MM-DD`, inclusive, matched against the activity time as a calendar day in the organisation timezone (`API_ORG_TIMEZONE`, default `Europe/Vilnius`); timestamps stay UTC |
| `sort` | `date` (default), `record`, `employee`, `status`, `usage` or `total`; sorts the whole history before paging. `usage` ascending is most recently given first, and ORDERED orders (no usage time) come last in both directions |
| `dir` | `asc` or `desc`; omitted = `desc` for `date`, `asc` otherwise. Ties fall back to newest activity |
| `page`, `page_size` | 1-based page, size 1–100 (default 20) |

Response: `{orders, page, page_size, total}`. Each order carries its lines, `record_number`,
`total_cents` and `usage_months` — algorithm D, only for GIVEN orders: days since
`given_at` / 30.44, rounded to one decimal.

`GET /api/v1/settings` returns `{timezone, currency, supplier_chat}`, so clients display dates in
the zone the filters use; `supplier_chat` is in the [settings service](settings-service.md).

## Employee Confirmation and the Items Given Record (algorithm C, manual §3.6, §8)

### Staff routes (any authenticated)

| Route | |
| --- | --- |
| `POST /api/v1/orders/{id}/confirmation-link` | Open Employee Confirmation. ORDERED only (409 otherwise). Returns `{url, expires_at}` once; `url` is `API_PUBLIC_BASE_URL/confirm/<token>`. Earlier unused links for the order are revoked. TTL `API_CONFIRM_TTL` (default 7 days). |
| `POST /api/v1/orders/{id}/confirm-paper` | Record a signed paper Items Given Record: GIVEN with method `PAPER`, the actor as giver. Idempotent. |
| `POST /api/v1/orders/{id}/confirm-in-person` `{confirmed: true}` | Hand-over mode: the employee read the record and ticked the confirmation text on the signed-in staff member's device. `confirmed` must be true (400). GIVEN with method `IN_PERSON`, the actor as giver, open links revoked, evidence (employee name, document hash) as for the other methods. Idempotent. An addition to the manual, which defines only electronic and paper confirmation (migration `0009`). |
| `GET /api/v1/orders/{id}/record` | View Record / Print Record. |
| `GET /api/v1/orders/{id}/record.pdf` | Download PDF on the record page: the record drawn by `internal/recordpdf` (A4, English / Russian, its dates in the organisation's zone), an attachment `items-given-record-<number>.pdf`. The same PDF the Document Vault keeps once the order is GIVEN. |

### Public routes (token only, rate-limited 20/min per IP)

The token travels in the JSON body, never in an API path, so the request logger cannot
record it. The web page URL carries it; the app sets `Referrer-Policy: no-referrer`.

| Route | |
| --- | --- |
| `POST /api/v1/confirmations/view` `{token}` | The locked receipt. Unknown, expired or revoked link on an ORDERED order → 410 "request a new link". Once the order is GIVEN, its links show the final record. |
| `POST /api/v1/confirmations/confirm` `{token, confirmed: true}` | Algorithm C. `confirmed` must be true (400). Locks the order row; if already GIVEN returns the existing record and writes nothing; otherwise stores the evidence, sets GIVEN (`given_at`, method `ELECTRONIC`, giver = the user who created the link), revokes other unused links, writes `order.given` (no actor: public action). |

Only `sha256(token)` is stored. At most one confirmation per order carries evidence
(partial unique index), so concurrent confirmations cannot both succeed.

Every record (these routes, `GET /orders/{id}/record` and the confirm responses) also
carries `employee_language`: the employee's preferred language as it is now (`en`, `lt`,
`ru` or `null`; `null` too once the employee is deleted). It is looked up, not stored:
the receipt and its document hash never change with it. The confirmation page and
hand-over mode open in it where they speak it (English or Russian); the EN / RU switch
still changes it.

### Receipt and document hash

`order.ReceiptOf` builds the receipt **only from the snapshot**: record number, employee
name and code, ordered date, preparer, lines (item, details, size, quantity, unit price,
line total, currency, service period), total, and the English and Russian confirmation
texts with their `text_version`. `document_hash` is SHA-256 of its canonical JSON and is
stored as evidence; the record of a GIVEN order returns the stored hash. The record's
unit price is the line's accounting price, under the key `unit_price_cents`; it never
shows the purchase price. Its keys are part of the hash, so they never change.

**Archived in the Document Vault** (ADR 0008 decision 10, phase 6; `vault-service.md`,
"Archiving"). A confirmation that makes the order GIVEN tells the `order.Archiver` port after
its commit (`archive.go`), which queues the record's archiving; nothing about the
confirmation, the snapshot or the hash changes, and the upkeep's sweep finds what was missed
(`GivenSince`). The vault's Verify builds the receipt again from the snapshot and compares
its hash.

**Wording versions.** Each order stores the wording it was placed under
(`orders.receipt_text_version`, migration `0013`), and its receipt always shows and hashes
that version from `order.ConfirmationTexts`, so a change of wording never alters a stored
record or makes a confirmed hash disagree with its text. To change the wording, add a
version to `ConfirmationTexts` and point `ReceiptTextVersion` at it; never edit or remove
a version that orders use. Orders not yet confirmed keep their own version too: the
employee confirms the text the order was placed with.

| Version | Used for | English | Russian |
|---|---|---|---|
| `2026-09-v1` | Orders placed before 28 Sep 2026 | I confirm that I have received the items listed above, in the stated sizes and quantities and in good condition, for use in my work. I understand the service period of each item. | Я подтверждаю, что получил(а) перечисленные выше предметы указанных размеров и в указанном количестве, в надлежащем состоянии, для использования в работе. Мне известен срок службы каждого предмета. |
| `2026-09-v2` | New orders | I confirm receipt of the listed items in the stated sizes and quantities, in good condition for work. I know each item’s service period. | Подтверждаю получение перечисленных предметов указанных размеров и количества, в надлежащем состоянии для работы. Знаю срок службы каждого предмета. |

The web app renders the record in `components/receipt.tsx`; A4 print mode hides app
chrome and adds *Employee name and surname / Имя и фамилия работника*, *Signature /
Подпись* and *Date / Дата* lines. Every price shows €.
