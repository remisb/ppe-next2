# Ubiquitous language

The words this project uses for its domain and its screens, so the product contract
(the Developer Logic Manual), the Go code, the API, the web app, the Help guide and
conversations all say the same thing in the same way.

How to read an entry:

- **Brief**: one line, good enough for a tooltip or a code comment.
- **Detail**: the rules that make the term precise.
- **Code** / **UI**: the identifiers and the label the app shows (English; the
  Lithuanian and Russian labels are in [Translations](#translations)).

Rules for using it:

1. One concept, one word. Use the term as written here, in code, commits, docs and chat.
   If a new concept appears, add it here first.
2. UI labels are proper names. Write a control's name exactly as the app shows it, in
   **bold** in the Help guide (`**Mark as Ordered**`).
3. Where code and UI names differ (History / Orders, Receipt / Items Given Record), both
   are listed. Do not rename one to match the other unless you rename both.
4. [Words to avoid](#words-to-avoid) lists the synonyms that cause confusion.
5. How screens are built and worded (regions, overlays, states, casing, verbs) is
   [ui-language.md](ui-language.md), the UI and UX companion of this file.

---

## 1. People and access

### User
- **Brief:** a person who signs in to the staff app.
- **Detail:** has a name, a unique email (case-insensitive), a password (bcrypt), one or
  more roles, a language and an active flag. An inactive user cannot sign in; their past
  work keeps their name. Deleting a user is a soft delete, and no one can delete their own account.
- **Code:** `internal/domain/user`, table `users`. **UI:** Users screen, Account.

### Role
- **Brief:** a named bundle of permissions a user holds: the built-in `admin`, `manager`,
  `employee` and `equipment`, or a custom role an administrator adds.
- **Detail:** roles stack: a user may do what any of their roles allows. **Administrator**
  manages users, roles, Settings and Backups, plus everything a manager can do.
  **Manager** manages Item Catalogue prices and Item Sets, and may delete an order, plus
  everything the employee role can do. **Employee** (the role) prepares orders, follows
  them in Orders, and manages employees and sizes. **Equipment Assignments** sees Equipment &
  Furniture and who holds each item, which no other role does. A role change reaches the user at
  their next request. Every route's permission is pinned in
  `cmd/api/routes_test.go`.
- **Code:** `internal/domain/role` (`role.KeyAdmin`, `KeyManager`, `KeyEmployee`,
  `KeyEquipment`); a user's grants in `access`. **UI:** Administrator, Manager, Employee, Equipment
  Assignments.

### Permission
- **Brief:** one thing a role may allow, such as deleting orders or managing users.
- **Detail:** a fixed catalogue in code (`resource.action` keys); a route requires one.
  Administrators bundle permissions into roles; they never grant a permission to a user
  directly. Everything else a signed-in user does needs no permission. Labels say what
  they allow: **See …** to read a screen (**See Item Sets**), **Manage …** to add, edit and
  delete (**Manage Item Catalogue**, **Manage Item Sets**), **Change …** for a part of a
  record (**Change Item prices**: an item's price and purchase price), **Delete …** for
  one action (**Delete employees**).
- **Code:** `role.Permission`, `role.Catalogue()`; `web/packages/api-client/src/permissions.ts`.
  **UI:** Permission (on **Roles & permissions**).

### Built-in role
- **Brief:** Administrator, Manager, Employee or Equipment Assignments: the roles every
  installation has.
- **Detail:** the first three reproduce the access of the three fixed roles that came before
  permissions, less Equipment & Furniture. Equipment Assignments (migration 0032) grants only
  **See Equipment & Furniture** (`asset.equipment.read`): who holds which computer, phone or desk is
  for the people given it, administrators included only when they hold it.
  Administrator cannot be changed or deleted; at least one active user always holds it.

### Administration
- **Brief:** the separate app at `/admin` for managing users, roles, Settings and Backups.
- **Detail:** shares the staff app's sign-in and look; the staff app links to it for users
  who may open one of its screens. Not the same as the **Dashboard**, which stays in the
  staff app.
- **Code:** `web/apps/admin`. **UI:** Administration.

### Employee role
- **Brief:** the role of staff who prepare orders; not the same thing as an Employee.
- **Detail:** say "the employee role" or "staff" when you mean a user. Say "employee"
  alone only for the person receiving workwear. See [Words to avoid](#words-to-avoid).

### Staff member
- **Brief:** any signed-in user acting in the app (preparer, giver).
- **Detail:** on records, a staff member appears as **Prepared by** (who marked the order
  as ordered) and as the **giver** (who handed the items over, for paper and in-person
  confirmation).

### Actor
- **Brief:** the user a change is attributed to.
- **Detail:** taken from the request's sign-in (`actorID`), passed explicitly to every service call
  (`Create(ctx, params, actorID)`), never from the request body. Recorded on audit events
  and `*_by_user_id` columns.
- **Code:** `actorID(r)` in `cmd/api/auth.go`.

### Sign-in (session)
- **Brief:** one browser's signed-in state for one user, which lasts across closed tabs,
  reloads and a sleeping device.
- **Detail:** kept by the server as a session and in the browser as the HttpOnly session
  cookie, which no script can read and every request carries (A11-3; the refresh cookie went
  with A12-4b); the apps hold no token. With **Keep me signed in** a sign-in lasts up to 30 days and ends
  after 14 days unused; without it, it ends when the browser closes and at most 12 hours
  after signing in. It also ends on **Sign out**, when signed out from another device,
  when the password is changed elsewhere or reset by an administrator, and when the account
  is deactivated or deleted. A role change applies to requests within seconds and to the controls shown at the app's next
  read of the sign-in (every 5 minutes, or when the tab is shown again).
- **UI:** Sign in, Sign out.
- **Code:** the foundation's identity module (since A12-4b), called from `cmd/api/identity.go`
  and `cmd/api/auth-routes.go`; spec `docs/specs/session-service.md`.

### Cookie
- **Brief:** what the browser keeps for this site to hold a **Sign-in**; the user meets the
  word only when their browser blocks cookies for this site and so cannot stay signed in.
- **Detail:** the session cookie (see **Sign-in**), HttpOnly.
  Sign in says the password was right but cookies are blocked, rather than "wrong password".
- **UI:** cookies (in Sign in's message only).
- **Code:** `CookiesBlockedError` in `@ppe/app-shell`.

### Keep me signed in
- **Brief:** the box on Sign in that keeps the sign-in after the browser closes.
- **Detail:** ticked by default (staff devices are mostly their own); unticked on a shared
  computer, and then it stays unticked at the next sign-in on that device.

### Signed-in devices
- **Brief:** the card on Account listing every browser the user is signed in on.
- **Detail:** each with its browser and system ("Chrome on Windows"), when it was last used
  and from which address, and whether it is kept signed in. **This device** is first and
  signs out with the usual Sign out; each other has its own **Sign out**, and **Sign out all
  other devices** ends the rest. On Administration's **Security** the same name lists
  every user's, and whoever manages users signs one out.

### Install app (home-screen app)
- **Brief:** the card on Account that adds the app to the device's home screen, and the
  button in it.
- **Detail:** the browser's own prompt where it has one (Android's Chrome, a desktop's Chrome
  or Edge); on an iPhone or iPad it says to tap **Share**, then **Add to Home Screen** (iOS's
  own labels, as iOS words them in each language). Opened from the home screen, the app runs
  in a window of its own and the card says so; a browser that can do neither shows no card.
  The app on the home screen is called **Workwear** under its icon, and a long press on the
  icon (Android) offers **New order**, **Orders**, **People** and **Apps**. "Home screen"
  is the phone's own; it never names App Launcher (§13). EN Install app · LT Įdiegti
  programą · RU Установить приложение.
- **Code:** `@ppe/app-shell` `home-screen.ts`, `InstallApp`; `public/manifest*.json`.

### Confirm your password (recent sign-in)
- **Brief:** the dialog asking for the password again before managing users, when it was last
  entered more than 12 hours ago (`API_RECENT_SIGN_IN`).
- **Detail:** **Continue** confirms it and the change goes ahead; **Cancel** leaves it undone.
  A phone left signed in for weeks cannot add an administrator or reset a password without
  it. Someone with a **second factor** confirms with their **authenticator code** (or a
  recovery code) instead: the same dialog, titled **Confirm it’s you**, asks for it.

### Second factor (authenticator app)
- **Brief:** the code from an **authenticator app** on the person's phone, asked at sign-in after
  the password of everyone whose roles hold a sensitive permission: managing users or roles, or
  seeing or keeping identity or employment documents (A12-5b).
- **Detail:** at their first such sign-in they **set up the authenticator app**: scan the QR code
  (or type the key), enter its six-digit code, and keep the ten **recovery codes** shown once,
  each of which signs in once in place of a code. A lost phone with lost recovery codes is
  **Reset authenticator** by whoever manages users (A12-5c), or by the reset command on the server
  (`make prod-reset-second-factor`); the next sign-in sets one up again. "Two-factor", "2FA",
  "MFA" and "OTP" are code words, never shown. EN Second factor · LT Antrasis veiksnys · RU
  Второй фактор.
- **Code:** `role.SecondFactorPermissions`, `ppeidentity.Access.RequiresMFA`;
  `/api/v1/auth/totp*`; `@ppe/app-shell` `sign-in.tsx`.

### Overview
- **Brief:** Administration's first screen: what needs attention, worst first, then figures.
- **Detail:** each **attention item** (critical, warning or note) links to where it is put
  right: backups not running, a copied sign-in, many failed sign-ins, failing requests, new
  errors, an access review due, a fast-growing database. Each reader sees the areas their
  permissions open. Not the staff app's Dashboard, which is about workwear.
- **Code:** `GET /api/v1/overview`, `internal/overview`. **Spec:** `docs/specs/system-service.md`.

### Usage
- **Brief:** Administration's screen of who uses the apps and from what, sign-ins and
  changes over time, how far confirmation links get, and the data's quality. Needs
  `workwear.usage.read`.
- **Detail:** an **active person** used an app that day, whether they signed in that day or
  not. No page is tracked.
- **Code:** `internal/usage`, `/admin/usage`. **Spec:** `docs/specs/usage-service.md`.

### System
- **Brief:** Administration's screen of the API and its requests, the database, the error
  list, and the backups (a tab of its own, formerly the Backups screen). Needs `ops.system.read`
  (Backups: `workwear.backup.read`).
- **Code:** `/admin/system`, `web/apps/admin/src/routes/system.tsx`.

### Security
- **Brief:** Administration's screen of **Sign-ins**, every user's **Signed-in devices** and
  the **Access review**. Needs `workwear.security_log.read`.
- **Code:** `/admin/security`, `web/apps/admin/src/routes/security.tsx`. **Spec:**
  `docs/specs/security-service.md`.

### Security event (sign-in record)
- **Brief:** a record of a sign-in, a failed attempt, a confirmed password, a password set or
  failed change, a sign-out or a sign-in ending, with the address and browser it came from.
- **Detail:** kept 180 days (`API_AUTH_EVENTS_RETENTION`), apart from the audit trail,
  because addresses are personal data (ADR 0003). The email of a failed attempt is kept only
  as a hash; an attempt at an email nobody has shows as **Unknown account**. A **copied
  sign-in** is a replaced refresh token used again: the sign-in is ended everywhere it was;
  only events from before A12-4b, which removed refresh tokens, can be one.
- **Code:** `internal/security` (reads only), table `identity.auth_events`, written by the
  foundation's identity module since A12-4b. **UI:** the Sign-ins tab; events
  "Signed in", "Sign-in failed", "Sign-in ended", "Signed out other devices", "Password set",
  "Password change failed" and so on.

### Access review
- **Brief:** the periodic check that every user still needs the access their roles give.
- **Detail:** lists each user's roles, what they allow and the last sign-in, and marks
  Administrators and accounts not used for 90 days; **Mark as reviewed** records who
  reviewed and when, on the Audit log ("Access reviewed").
- **Code:** `GET/POST /api/v1/security/access-review`, audit event `access_review.completed`.

---

## 2. Employees and sizes

### Employee
- **Brief:** a person workwear is ordered for and given to; one employed by a company now.
- **Detail:** the employee record also keeps [candidates](#candidate) and [former
  employees](#former-employee): its **status** says which, derived from its
  [employments](#employment). Has a first and last name (required), an optional **employee code** (unique
  among live employees), size defaults (height, clothing size, shoe size), notes, and a
  preferred language. An employee does not sign in. Deleting one is a soft delete; their
  orders keep the name snapshot. Full name is derived, never stored. Planned: an employee
  may also hold [company assets](#12-company-assets), and leaving never returns them.
  The name is everyone's; the rest is the employee's **profile** (code, notes, language,
  photos, an identity document's details), with **See employee profiles** and **Manage
  employee profiles** (`employee.profile.read`/`.manage`, migration 0050).
- **Code:** `internal/domain/employee`, table `employees`. **UI:** the [People](#people-screen)
  list, an employee beside it, the employee's page (`/people/<id>/page`, from anywhere else, and **Open
  page** beside the list), **Add New Employee**, **Edit details**, **Merge with…**, **Delete
  employee…**.

### People (screen)
- **Brief:** the list of everyone the app keeps, employees, candidates and former employees,
  and the navigation's link to it (WARE-83; it was **Employees**).
- **Detail:** its tabs are **All** (everyone; it was People), **Employed** (employed now; it was
  Employees), **Candidates**, **Former** and **Migris**, in that order (WARE-85). Its address is
  `/people` (an employee beside it `/people/<id>`, the page `/people/<id>/page`); the old
  `/employees` addresses still open the same screens. Only the screen and its link are People: a record is still an
  [employee](#employee) (**Add New Employee**, **Merge Employees**), and a shared link's kind
  is still Employees. Not "Persons", not "Staff".
- **Code:** the route `employees` (`ww/lib/router.ts`), `routes/employees.tsx`, i18n
  `t.shell.employees`, `t.employees.title`, `t.employment.tabs.people` (All),
  `t.employment.tabs.employee` (Employed).
  **UI:** People / Žmonės / Люди.

### Company
- **Brief:** one of the organisation's own companies, which employees are employed by.
- **Detail:** a name (required), an optional internal code (unique among live companies),
  company and VAT codes, an address and notes, managed on Administration's **Companies**
  (**Manage Companies**, `workwear.company.write`). Not a [supplier](#supplier), a company items are
  bought from. One that employs anyone now, and the default, are not deleted. The People
  list, the employee's header, the Overview and the Employment section show a company by its
  internal code, the name on pointing at it, and by its name when it has none (WARE-87).
- **Code:** `internal/domain/company`, table `companies` (migration 0057); an employee's
  `company.code`, a period's `company_internal_code`. **UI:** Companies,
  **Add Company**, **Edit**, **Make Default**, **Delete company…**.

### Default company
- **Brief:** the company Add New Employee chooses first, and whose name emails write.
- **Detail:** at most one; the first company added is it, and **Make Default** moves it. It
  replaced Settings' [Company name](#company-name).
- **Code:** `companies.is_default`; `company.Service.Default`. **UI:** a **Default** badge.

### Employment
- **Brief:** a period of a person at a company: from a day (the first day) to the day they
  left, or open.
- **Detail:** a person may be employed by several companies at once (WARE-88): one open
  employment per company, never overlapping at the same company. **Employ…** (by another
  company too), **Move to Another Company…** (ends the employment it moves from, **From
  company** when several are open, the day the next starts), **End Employment…** (asking which
  company while several are open), and Edit or Remove a period entered by mistake, on the
  employee's page. Not Personnel's **Mark Employment Ended**, which keeps its own day for
  retention.
- **Code:** `employee.Employment`, table `employments` (migrations 0058, 0095). **UI:** the
  **Employment** section, **Employed from**, **Employed until**, **Employed by** (every open
  employment), **From company** (LT Iš įmonės, RU Из компании).

### Migris
- **Brief:** Lithuania's migration information system, where a foreign person's documents are
  submitted (for a temporary residence permit, say); the staff record when they submitted a
  person's documents there and Migris's answer (WARE-70).
- **Detail:** anyone may be submitted, an employee again for an extension (WARE-72). **Submit for Migris…**
  records the day the documents went in (the status becomes
  **Waiting**; submitting again starts over); **Update Migris…** records the answer: **Waiting**,
  **Approved** or **Rejected**, the day Migris answered, notes and, with Approved, the permit's
  **Valid until** day (kept when submitted again for an extension). The record's header shows a
  **Migris** tag: grey for a candidate not submitted; while waiting, the weeks since submitting in 0.5
  steps (**Migris 2.5 wk**: green under 4, yellow 4–4.5, red from 5) with the **Indicative decision**
  day (+28 days) or how **Late** it is; once answered nothing, unless the permit ends within 60 days
  (**Migris: ends …**) or has ended. Pointing at it, or a tap, tells the rest. The People list
  shows it after each name too, and its **Migris** tab lists those waiting and the permits ending,
  **Most urgent first**. Dormantas's words: *laukimo trukmė* (waiting time), *orientacinė sprendimo
  data* (indicative decision day), *vėluojama* (late). Part of the profile. The temporary residence permit (Leidimas laikinai
  gyventi, LLG) is a document of the person's, to be added later; not this.
- **Code:** `employee.Migris`, the `employees.migris_*` columns (migration 0089). **UI:** **Migris**,
  **Submit for Migris…**, **Update Migris…**, **Submitted to Migris**, **Migris answered**,
  **Waiting**, **Approved**, **Rejected**, **Not submitted to Migris**.

### Candidate
- **Brief:** a person kept who is not employed yet and may be employed later.
- **Detail:** an employee record without any employment; added with Add New Employee's
  **Candidate**. Orders and company assets may be given to a candidate. Not "applicant".
- **Code:** `employee.StatusCandidate`. **UI:** the **Candidates** tab, a **Candidate** badge.

### Former employee
- **Brief:** a person whose employment has ended.
- **Detail:** their orders and the assets they held stay on their record; Employ… takes them
  on again.
- **Code:** `employee.StatusFormer`. **UI:** the **Former** tab, a **Former employee** badge.

### Possible duplicate
- **Brief:** two employee records whose names are alike, so they may be one person.
- **Detail:** **Same name** (the same words in any order, accents or script) or **Similar
  name** (at least two words alike, allowing a slip of a letter). Add New Employee warns of
  them (**This person may already be an employee**, **Use This Employee**, **Add as New
  Employee**); the People screen lists the pairs with **Review** and **Not the Same
  Person**. Not "duplicate employee" in the UI: the app cannot know they are one person.
- **Code:** `employee.CompareNames`, `MatchKind`, table `employee_distinct_pairs`.

### Merge Employees
- **Brief:** making one person's two records one.
- **Detail:** the record kept takes the values chosen row by row; the other's orders, company
  assets and photos move to it, and it is removed, pointing at the one kept. Snapshots keep the
  name they were signed with. Needs **Merge employees** (`employee.employee.merge`).
- **Code:** `employee.Service.Merge`, `employees.merged_into_id`. **UI:** **Merge with…** (⋯),
  the **Merge Employees** sheet, **Keep record**, its **Merge Employees** button.

### Size defaults (saved sizes)
- **Brief:** the employee's reusable sizes that Create Order resolves lines from.
- **Detail:** height (100–250 cm), clothing size (even EU 44–66) and shoe size (39–46).
  Changing them affects future orders only; order lines snapshot the size they used. There
  is deliberately no glove size. Seen with **See employee sizes** and changed with **Manage
  employee sizes** (`employee.size.read`/`.manage`, migration 0050); Create Order resolves
  from them either way.
- **Code:** `size.Defaults`, `employee.SizesParams`. **UI:** **Edit Sizes** (on the employee page, the
  **Sizes** card's **Edit**, in place; not on the People list since WARE-84), "Affects future orders only."

### Size group
- **Brief:** which size dimension a catalogue item uses: Clothing, Shoes or No size.
- **Detail:** `CLOTHING` takes a clothing size, `SHOES` a shoe size, `NONE` (gloves,
  helmets…) none, stored as null and shown as an en dash. An item's size group is its
  **picture's**: the item has none of its own. Order lines keep the one they were ordered with.
- **Code:** `size.Group`. **UI:** Size group; Clothing, Shoes, No size.

### Clothing size and size band
- **Brief:** an even EU number (44–66), picked by its letter band.
- **Detail:** each **band** covers two EU sizes, `S (44–46)` to `3XL (64–66)`. Pickers offer
  the bands and store the larger number. Letter sizes on order lines from before migration
  0012 are kept as they were.
- **Code:** `size.ClothingSize{Code, Band}`.

### Size resolution
- **Brief:** choosing each line's size from the employee's size defaults (manual §4.4,
  algorithm A).
- **Detail:** clothing uses the saved clothing size, otherwise a size **suggested from
  height** when exactly one band matches. Shoes use the saved shoe size and are never
  inferred. No-size items get none. When nothing resolves, the line has a **missing size**.
- **Code:** `size.Resolve`, `order.Resolve`. **UI:** "Suggested from height".

### Suggested from height
- **Brief:** a clothing size proposed from the employee's height, never stored by itself.
- **Detail:** the user may change it. It becomes a saved size only through **Save as
  Employee Default** or Edit Sizes.

### Missing size
- **Brief:** a line, or an employee, without a size Create Order needs.
- **Detail:** not an error. The line shows an inline size picker, and the order cannot be
  marked as ordered until it is chosen. Employees missing a size are flagged on the
  People list ("Missing a size") and the dashboards.
- **UI:** Missing, **Add sizes**, "Select a size."

### Save as Employee Default
- **Brief:** keep a size picked by hand on an order as the employee's saved size.
- **Detail:** offered, in a pop-up ("Different size selected. Save it to employee profile?"),
  whenever a size picked by hand on a line differs from the employee's saved size for that
  group, or none is saved. **Skip size update** leaves the defaults alone.
- **UI:** **Save**, **Skip size update**.

### Preferred language
- **Brief:** the language an employee reads best: en, lt or ru, or not recorded.
- **Detail:** the confirmation page and hand-over mode open in it when it is English or
  Russian. It is looked up, not stored on the order; the record never changes with it.
- **UI:** set in Add / Edit employee, or with its own **Edit** on the employee page, in place
  ("Edit preferred language").

### Photo, Default photo, Photo uses
- **Brief:** pictures of an employee; one of them is the **default photo**, and each may have
  **uses** saying what it is for.
- **Detail:** an employee has any number of photos (JPEG or PNG, up to 10 MB). The first one
  added becomes the default photo, the one shown as the employee's avatar in the People list;
  **Make Default** moves it, and removing the default passes it to the oldest remaining photo.
  Uses are optional and chosen from a fixed list: **Profile**, **ID badge**, **Sizing**,
  **Receipt**; a photo may have several. Not to be confused with an **Employee Default**,
  which is a saved size.
- **UI:** the **Photos** section on the employee page: **Add Photo**, **Default**,
  **Make Default**, **Used for**, **Remove**.

### Actions (an employee's)
- **Brief:** the employee's actions in one list under **Actions ▾**, by area (Employment, Workwear,
  Company assets, Person, **Record**), with a search box (**Search actions**), beside the main action
  that follows their status (Employ…, New order, Return).
- **Detail:** **Copy Link** copies the address of the employee's page. Other records keep ⋯
  ("More actions for …"). WARE-66.
- **Code:** `employeeRecordActions` (`ww/lib/employee-actions.ts`), `@ppe/ui` `actions-menu.tsx`.

### Edit Photo
- **Brief:** turn, straighten, crop and fix the light of an employee's photo, in the browser.
- **Detail:** saving keeps the edit as a new photo and the **Original** as it was. The edit takes
  over the original's uses and, if it was the default, the default. One picture dropped or chosen
  opens Edit Photo before it is saved: **Save** keeps it edited, **Save as it is** untouched. The
  tools: **Adjust** (**Rotate left**, **Rotate right**, **Straighten**, **Auto-fix**, **Brightness**,
  **Contrast**, **Reset**) and **Crop** (**Free**, **Square**, **3:4 (ID badge)**). No AI: the
  background is not removed.
- **Code:** `POST /api/v1/employee-photos/{id}/{photo}/edits`, `edited_from` (migration 0088),
  `employee.photo_edited`; `ww/components/photo-editor.tsx`, `ww/lib/photo-edit.ts`.

### The employee's page: Overview and tabs
- **Brief:** the employee's page opens on **Overview**, then one tab per area: **Person**,
  **Employment**, **Workwear**, **Company assets**, **Documents**, **Changes** (WARE-65).
- **Detail:** Overview lists **Needs attention** (what is wrong now, worst first, each with what
  puts it right), a card per area and the **Latest changes**. A tab shows only to someone who
  may see something in it, and a dot when something in it needs attention. The pane beside
  the People list has no tabs. Not Administration's Overview, which is about the system.
  Person holds the profile (language, notes), Identity and Photos; it is not "Profile" in
  English, which is the permission's word (See employee profiles).
- **Code:** `ww/lib/employee-page.ts` (`employeeTabs`, `needsAttention`),
  `ww/components/employee-overview.tsx`; `?tab=` in the address.

---

## 3. Catalogue and item sets

### Workwear (sidebar section)
- **Brief:** the desktop sidebar's section over **Orders**, **Item Catalogue** and **Item
  Sets**, listed under it.
- **Detail:** the sidebar's alone: the phone's bar, More and the tablet's rail keep the
  three as sections of their own. Not a screen, and no permission of its own. A click on
  it, as on Company Assets in the sidebar, shows or hides the list; closed, it shows Orders'
  count of orders waiting for confirmation.
- **Code:** `workwearSections` in `apps/workwear/src/app.tsx`, i18n `shell.workwear`.
  **UI:** Workwear / Darbo drabužiai / Спецодежда.

### Item Catalogue
- **Brief:** the list of orderable items with their current names, prices and service periods.
- **Detail:** the only normal source of item values. They are copied into order lines at
  Mark as Ordered, so editing an item never changes an order. Managers and administrators
  edit it.
- **Code:** `internal/domain/catalogue`, table `catalogue_items`. **UI:** Item Catalogue.

### Catalogue item (item)
- **Brief:** one orderable entry: name, details (manufacturer / model), picture (which
  sets its size group), purchase price, accounting price, service period, display order.
- **Detail:** the accounting price and service period may be empty while the item is being
  set up. Such an item is **Incomplete** and cannot be ordered. The purchase price is always
  optional. **Inactive** items are not offered in Add
  Item; orders that hold them keep them. Currency is always EUR.
- **UI:** **Add Item** / **Edit Item**, Active, Inactive, Incomplete, **Deactivate item…**.

### Orderable
- **Brief:** an item that can go on a new order: live, active, with an accounting price and a
  service period.
- **Code:** `catalogue.Item.Orderable()`.

### Purchase price
- **Brief:** what we pay the supplier for one unit, in euro cents in code.
- **Detail:** optional: an item without one can still be ordered. Each order line keeps the
  purchase price the item had when it was ordered (none on lines from before migration 0021).
  Orders, records and dashboards never show or total it.
- **Code:** `purchase_price_cents`. **UI:** Purchase price, Purchase price (€).

### Accounting price
- **Brief:** what the organisation books for one unit, in euro cents in code: the price
  orders show.
- **Detail:** the catalogue holds the current one; each order line keeps the one it was
  ordered at, and order totals, records and dashboards use it. Every change to either price
  is an audit event and shows in an item's **price history** and the Manager Dashboard's
  **Price changes**. Called the unit price before items had two prices.
- **Code:** `accounting_price_cents` (`unit_price_cents` before migration 0021, and still on
  the Items Given Record, whose keys are part of its hash). **UI:** **Price**, Price (€): the
  app's plain "price" is the accounting price, and the other one is always called Purchase
  price. The Items Given Record and the confirmation page, which the employee reads, say
  Unit price / Цена.

### Service period
- **Brief:** how many months an item is meant to last after it is given.
- **Detail:** at least 1 month. With the given date it sets the **replacement date**.

### Display order
- **Brief:** where an item sorts in Add Item; lower comes first.
- **Detail:** the Item Catalogue lists items in it until a column is sorted; managers change
  it there by an item's move handle (or its Display order field in Edit Item). A move changes
  only the moved item's number when its new neighbours leave room, else numbers every item
  again 10, 20, 30…; each changed number is in the item's Changes. Not "Reorder", which is a
  new order for an item due for replacement.
- **Code:** `display_rank`; `catalogue.Service.Move`. **UI:** Display order; Move <item>.

### Picture (icon)
- **Brief:** the category a catalogue item belongs to: a pictogram from a fixed set (shoes,
  jacket, gloves, helmet…) and the size group of every item that has it.
- **Detail:** the set is fixed because the app draws each one; only a picture's size group
  changes, and changing it changes every item with that picture. A new item's picture follows
  its name until someone picks one. Not "category" on screen: Company Assets' **category** is
  something else.
- **Code:** `catalogue.Icon`, `catalogue.Picture`, table `catalogue_pictures`. **UI:**
  Picture; **Pictures** (the Item Catalogue's sheet that sets each picture's size group).

### Item Set
- **Brief:** a named kit of catalogue items with default quantities, applied in one tap.
- **Detail:** stores no sizes, prices or service periods. Applying it resolves those fresh
  from the employee and the catalogue (manual §3.4). Lines holding incomplete or inactive
  items are flagged when applied.
- **Code:** `internal/domain/itemset`. **UI:** Item Sets, **Add Item Set**; **Item Set** buttons on Create Order.

---

## 4. Orders

### Order
- **Brief:** an immutable record that workwear was ordered for one employee.
- **Detail:** exists only from **Mark as Ordered** on. Its only later change is ORDERED →
  GIVEN through a confirmation, apart from a manager deleting a demo or test order. It
  snapshots the employee's name and code, the preparer's name and every line.
- **Code:** `order.Order`, table `orders`. **UI:** Orders, "Order WE-000123".

### Record number
- **Brief:** the order's human number, `WE-000123`.
- **Detail:** from a sequence; search accepts `WE-000004`, `we4`, `WE 4` or `4`.
- **Code:** `FormatRecordNumber`, `ParseRecordNumber`. **UI:** Record column, hover preview.

### Order status: Ordered and Given
- **Brief:** the only two stored statuses.
- **Detail:** **Ordered** (`ORDERED`): marked as ordered, waiting for the employee to
  confirm receipt. **Given** (`GIVEN`): the employee confirmed, the record is locked with
  its evidence. There is no draft, partial or outstanding status.
- **UI:** Ordered, Given; the Orders filters **Ordered**, **Given**, **All**.

### Working order (draft)
- **Brief:** the order being prepared on Create Order, before Mark as Ordered.
- **Detail:** client state only, kept per user in this device's localStorage. It is never
  stored on the server and is not an order. Lines are **working lines**: previews of current
  data, not snapshots.
- **Code:** `web/.../lib/working-order.ts`, `order.WorkingLine`. **UI:** Draft, "(draft, 3 lines)".

### Order line (line)
- **Brief:** one item on an order: item, size, quantity, accounting price, purchase price,
  service period.
- **Detail:** one line per catalogue item; adding the item again raises the quantity.
  Stored lines are **snapshots** that the database refuses to update or delete.
- **Code:** `order.Line`, table `order_lines`. **UI:** Order lines, Remove line.

### Snapshot
- **Brief:** values copied onto the order at Mark as Ordered so it never depends on live data.
- **Detail:** item name, details, size group, size, both prices, currency, service period, and
  the employee and preparer names. Records, History and receipts read only snapshots.

### Create Order
- **Brief:** the screen where a working order is prepared.
- **Detail:** pick the employee in **Assigned to**, add lines with **Add Item** or an
  **Item Set**, resolve sizes, then **Review**. Reached from Orders' **Create Order** button,
  **New order** in the navigation (the phone's raised button; the first link in the rail and
  sidebar), or "New order for …" in Search.
- **Code:** route `createOrder`, `routes/create-order.tsx`. **UI:** Create Order, New order;
  **Clear order** in its header empties the order in progress (asking first).

### Review (Review order)
- **Brief:** the sheet that shows the whole order before it is marked as ordered.
- **Detail:** holds **Mark as Ordered** and **Copy for WhatsApp**. Opened by **Review**
  (phone and tablet bar) or **Review and mark as ordered** / `⌘/Ctrl Enter` (desktop).

### Mark as Ordered
- **Brief:** the one action that creates an order from the working order.
- **Detail:** re-reads every value from the catalogue in one transaction, refuses items
  without a price or service period, writes the order, its snapshot lines, an audit event
  and the employee's first confirmation link. Afterwards the order cannot be edited.
- **Code:** `POST /api/v1/orders`, `order.Service.MarkAsOrdered`. **UI:** **Mark as Ordered**.

### Prepared by
- **Brief:** the user who marked the order as ordered.

### Reorder
- **Brief:** start a new working order with an item that is due for replacement.
- **UI:** **Reorder**, **Reorder it**, **Reorder all N**, "Due for Ona" on Create Order.

### Delete order
- **Brief:** a soft delete of a demo or test order (`order.order.delete`, the built-in Manager's).
- **Detail:** the order leaves Orders, the dashboards and Replacements due, and its link
  stops working. It cannot be undone in the app. Every query over orders filters
  `deleted_at IS NULL`.
- **UI:** **⋯ → Delete order…** (with `order.order.delete`).

### Orders (History)
- **Brief:** the screen listing every order, newest activity first.
- **Detail:** filters by status, employee and the **Date** filter (in the organisation
  timezone): **All dates** (the default), **Last 7 days** (today and the six before),
  **This month** (its 1st to today), **Previous month**, or **Custom range…**. It is one
  control in a select's look, not a native select: it opens over itself with its own list
  of these, and **Custom range…** turns that panel into **From** above **To**, starting
  from the days shown; **Apply** makes the range the field's choice ("2026.09.01 –
  2026.09.30", or "Nuo 2026.09.01" with one day), **Cancel** or Escape leaves the filter.
  Sorts by date or usage time. Opening an order shows it beside the list on a desktop and
  full screen below that.
- **Code:** route `history`, i18n `history`, `order/history.go`, `GET /api/v1/orders`.
  **UI:** Orders.

### Activity time
- **Brief:** when an order last changed status: given time, else ordered time.
- **Detail:** the default sort key and the date the Orders filters match.

---

## 5. Confirmation and the record

### Confirmation
- **Brief:** the employee's acknowledgement that they received the items, turning the order Given.
- **Detail:** recorded once with its evidence: method, time, the employee's name from the
  snapshot, the giver and the **document hash**. Idempotent: confirming a Given order again
  returns the same record and writes nothing.
- **Code:** `order.Confirmation`, table `order_confirmations`.

### Confirmation method
- **Brief:** how receipt was confirmed: electronic, paper or in person.
- **Detail:** **Electronic** (`ELECTRONIC`): the employee used a confirmation link.
  **Paper** (`PAPER`): staff recorded a signed printed record. **In person** (`IN_PERSON`):
  the employee confirmed on a staff device in hand-over mode (an addition to the manual).
- **UI:** "confirmed electronically / on paper / in person on a staff device".

### Confirmation link
- **Brief:** a single-use secure link the employee opens to confirm, without an account.
- **Detail:** valid for 7 days and shown once. Making another revokes earlier unused ones.
  Only the token's SHA-256 hash is stored, and the token travels in request bodies, not URLs
  sent to the API.
- **Code:** `CreateConfirmationLink`, `links.NewToken` (`github.com/remisb/foundation/links`). **UI:** Confirmation link,
  **Share link via WhatsApp**, **Copy link**, **Open Employee Confirmation**, **Send link**.

### Confirmation page
- **Brief:** the public page at `/confirm/<token>` where the employee confirms.
- **Detail:** renders before the sign-in gate, in English or Russian (**EN / RU**), starting
  in the employee's preferred language when it is one of those. It shows the items, prices
  and total, the full record one tap away, and the consent statement to tick, then
  **Confirm receipt**.
- **Code:** `routes/confirm.tsx`, `components/confirmation.tsx`.

### Hand-over mode
- **Brief:** the employee confirms on the staff member's device at the counter.
- **Detail:** fills the screen with no app navigation and shows what the confirmation page
  shows. The staff member is recorded as giver and open links are revoked. **Hand back**
  (held for 1.5 seconds, or `Esc`) leaves it before the employee confirms.
- **Code:** `components/hand-over.tsx`. **UI:** **Hand over now**, Hand back. Hidden for now:
  `HAND_OVER_NOW` in `lib/history.ts` brings the button back on the order pane.

### Paper confirmation
- **Brief:** the employee signs the printed record; staff record that it was signed.
- **UI:** **Print Record** (on the order pane **Print Order**), then **Mark as Signed & Given** (amber pen;
  it says what it does); a Given order then says **Signed**, a green badge with a tick, beside its
  status, at the top of the order; Create Order's sheet still says
  **Record signed paper confirmation**.

### Items Given Record (record)
- **Brief:** the locked bilingual document of an order, in English and Russian.
- **Detail:** built only from the order's snapshot, never from live data (manual §8). It
  carries the confirmation statements of the order's **receipt text version**. Once Given,
  it shows the evidence and its document hash. It prints on one A4 page with signature lines.
- **Code:** `order.Receipt`, `ReceiptOf`, `order.Record`, `components/receipt.tsx`.
  **UI:** **View Record**, **Print Record**, **Download PDF** (on the order pane **View Order**, **Print Order**),
  **Share via WhatsApp**, "Receipt WE-000123" on an
  employee's page.

### Confirmation text (consent statement)
- **Brief:** the statements the employee agrees to, in English and Russian blocks.
- **Detail:** versioned. Each order keeps the **receipt text version** it was placed under,
  so changing the wording never alters a stored record.
- **Code:** `ConfirmationTexts`, `ReceiptTextVersion`.

### Document hash
- **Brief:** the SHA-256 of the record's canonical JSON, stored with the confirmation.
- **Detail:** lets anyone check that a record still matches what the employee confirmed.

### Giver
- **Brief:** the user recorded as having handed the items over.
- **Detail:** the signed-in staff member for paper and in-person confirmation, the user who
  created the link for an electronic one.

---

## 6. Replacement and usage

### Usage time
- **Brief:** months since a Given order was given, to one decimal (algorithm D).
- **Detail:** days ÷ 30.44, counted in the organisation timezone; none for Ordered orders.
- **Code:** `order.UsageMonths`. **UI:** Usage time.

### Replacement date (due date)
- **Brief:** the date an item given to an employee should be replaced: given date plus
  service period.
- **Detail:** **Overdue** once it has passed. **Due soon** within the next 30 days. Only
  the employee's most recent Given line per item counts.

### Replacements due
- **Brief:** every item overdue or due soon and not already on an open order.
- **Code:** route `replacements`. **UI:** Replacements due (from a dashboard tile),
  Overdue, Due soon, Last given.

### Replacement forecast
- **Brief:** the Manager Dashboard's estimate of what will need buying: the same quantity
  again at today's catalogue price.

---

## 7. Supplier

### Supplier
- **Brief:** a company catalogue items are bought from: an internal code, its name and the
  details an organisation is known by (company code, VAT code, address, contact, bank account).
- **Detail:** an item has at most one, optionally. Administrators manage them on
  Administration's **Suppliers**; Add Item and Edit Item choose one. Deleting a supplier
  leaves its items with none; orders do not keep it. The WhatsApp group Copy for WhatsApp
  opens is a separate setting (Supplier's WhatsApp group), not tied to a supplier record.
- **Code:** `internal/domain/supplier`, table `suppliers`, `catalogue_items.supplier_id`,
  permission `catalogue.supplier.write`. **UI:** Suppliers, **Add Supplier**, **Edit**, **Delete
  supplier…**, Supplier, No supplier.

### Internal code (supplier)
- **Brief:** the organisation's own short code for a supplier, unique among suppliers whatever
  the case.
- **Detail:** not the company code (the registry's number) nor the VAT code. An item shows
  its supplier's code as a tag beside its name (WARE-68): in Add Item's list, which also finds
  items by it, the Item Catalogue, the item's Supplier fact, and Create Order's lines and due
  items; the Item Catalogue's Export offers it as a column. Orders and records do not keep it.
- **Code:** `suppliers.code`, read with an item as `supplier_code`; the tag is `SupplierCode`
  (`components/supplier-code.tsx`). **UI:** Internal code; the tag and the export column:
  Supplier's code (pointing at the tag names the supplier).

### Copy for WhatsApp
- **Brief:** copies the supplier message for an order, then offers to open the supplier's group.
- **Detail:** only in Create Order's review. WhatsApp cannot open a group with a message
  typed in, so staff paste it there.
- **UI:** **Copy for WhatsApp**, "Open Superman Rubai Group and paste it there."

### Supplier message
- **Brief:** the WhatsApp text for the supplier: the record number, the employee and the
  lines with sizes and quantities (algorithm E).
- **Detail:** no prices, no status, no preparer or date. Written in the staff member's language.

### Supplier's WhatsApp group
- **Brief:** the organisation setting naming the group Copy for WhatsApp opens.
- **Detail:** a name staff recognise and an invite link `https://chat.whatsapp.com/<code>`.
  Both are set together or both cleared.
- **Code:** `settings.SupplierChat`. **UI:** Settings, **Remove the group**.

---

## 8. Dashboards

### Dashboard
- **Brief:** the administrator's start screen: figures, what needs doing, setup and backups.
- **Detail:** read-only figures in the organisation timezone. Deleted orders never count.
- **Code:** `internal/domain/dashboard`, `GET /api/v1/dashboard`. **UI:** Dashboard (Home on a phone).

### Manager Dashboard
- **Brief:** the manager's start screen about items, prices and purchasing.
- **Detail:** On order, spending by item, the replacement forecast, price changes,
  catalogue and item-set readiness, and **Sizes to stock**.

### Employee Dashboard
- **Brief:** the start screen of the employee role, about the signed-in user's own orders.
- **Detail:** orders still waiting for confirmation (**Send link**), items due, employees
  missing a size, orders by month, recently given.

### Key figures (KPI tile)
- **Brief:** the row of headline numbers at the top of a dashboard or Backups.
- **Detail:** a tile that opens a list shows a chevron. On a phone it shows one brief fact.
- **Code:** `KeyFigures`, `Kpi`.

### Needs you
- **Brief:** the administrator's to-do list, most urgent first, each row with its task button.
- **UI:** **Reorder** (overdue item), **Send link** (unconfirmed order), **Add sizes**
  (missing size), **Fix** (item without a price).

### Setup
- **Brief:** counts of active records and anything that holds up ordering (missing sizes,
  incomplete items, a single administrator).

### Awaiting confirmation
- **Brief:** Ordered orders not yet confirmed, with their value and the oldest wait.

### Median wait
- **Brief:** the median time from Mark as Ordered to the employee's confirmation.

---

## 9. Backups

### Backup service (backup agent)
- **Brief:** the separate service on the server that copies the whole database on a schedule.
- **Detail:** the `backup` compose service, built from the library `github.com/remisb/dbbackup`
  on the same Postgres image as the database. It writes each run and a heartbeat to the
  database; the app only reads them.
- **UI:** "the backup service". **Ops:** `docs/backups.md`.

### Backup
- **Brief:** one complete dump of the database, saved to the backup target.
- **Detail:** a Postgres custom-format dump with a key like
  `ppe2/2026/10/05/ppe2-20261005T030000Z.dump`, optionally encrypted (`.age`).

### Backup run
- **Brief:** one backup attempt, succeeded or failed, with its time, size, duration and
  database version.
- **Code:** table `dbbackup_runs`. **UI:** Recent backups, Succeeded, Failed.

### Schedule
- **Brief:** when backups are taken: a cron expression, nightly at 03:00 by default, in a
  named timezone.
- **UI:** Schedule, "Every day at 03:00".

### Backup target
- **Brief:** where backups are saved: the server's own disk (`file://`) or a bucket (`s3://`).
- **UI:** Saved to.

### Retention
- **Brief:** how long backups are kept before they are deleted: days and a minimum count.
- **Detail:** for example "14 days, at least 7". The newest backup is never deleted. A
  deleted backup stays listed as a run.
- **UI:** Kept, "Deleted after the retention period".

### Backup verdict
- **Brief:** the one line at the top of Backups (and the Dashboard card) saying whether all is well.
- **Detail:** worst first. **Service has not reported** (no agent). **Offline**: no heartbeat
  for 15 minutes. **Last backup failed**. **None yet**. **Overdue (stale)**: the newest
  success is older than the schedule interval plus 2 hours. Otherwise **up to date**.
- **Code:** `backupHealth` in `lib/backups.ts`; `Stale`, `AgentOffline`, `LastRunFailed`.

### Server-only warning
- **Brief:** shown while backups are kept only on the server, because they would be lost with it.

---

## 10. Records and data rules

### Audit event (change)
- **Brief:** an append-only record of a change: who, when, what, and where it was made.
- **Detail:** for example `order.ordered`, `order.given`, `catalogue.price_changed`,
  `employee.updated`, `user.roles_changed`, `item_set.updated`. It is written in the same
  transaction as the change; the database rejects updates and deletes. It records the changed
  fields before and after (never a password or notes text), the request's **reference**, the
  sign-in, and where it was **made in** (Workwear & Equipment, Administration, a confirmation
  link, the API or the system). Every event name is in `audit.Events()`.
- **Code:** `internal/audit`, table `audit_events`. **UI:** a **change**, named by its action
  ("Price changed") beside the record's name.

### Audit log
- **Brief:** Administration's screen of every recorded change, newest first.
- **Detail:** filtered by area, change, person, days and one record, the filters in its
  address; a change opens beside it with every field it changed. Needs `audit.event.read`.
- **Code:** `GET /api/v1/audit-events`, `web/apps/admin/src/routes/audit.tsx`.
  **Spec:** `docs/specs/audit-service.md`.

### Reference (of a request)
- **Brief:** the code a server error shows ("Reference: 9f2c1a7e"), for a person to quote.
- **Detail:** the first 8 characters of the request's ID (`X-Request-ID`). An
  administrator finds the request's log lines with it, and the error on System's error
  list. Audit events record the same ID.
- **UI:** Reference / Nuoroda į užklausą / Номер запроса.

### Error list
- **Brief:** System's list of the errors the API met (5xx answers, crashes) and the apps
  reported from the browser, one row per kind of error with how many times it happened.
- **Detail:** kept 30 days. A crash is a panic the API recovered from. Not the Audit log:
  errors change nothing.
- **Code:** `internal/system`, table `error_events`. **UI:** System → Errors.

### Seal (of the Audit log)
- **Brief:** a day's fingerprint of its changes, chained to the day before, so a change
  altered, added or removed afterwards shows.
- **Detail:** each UTC day is sealed an hour after it ends. **Verify** recomputes every
  seal; a day that does not match is an alert on the Audit log and the Overview.
- **Code:** `internal/audit` (`seal.go`), table `audit_seals`. **UI:** Seals, Sealed through,
  Verify.

### Timestamp (of a seal)
- **Brief:** a public timestamp service's signature that a seal's hash existed at a time,
  which no one can make later with an earlier time. EN "timestamp", LT "laiko žyma", RU
  "метка времени".
- **Detail:** each seal gets one within the hour; Verify checks them. A seal stamped late,
  or never, shows as a mismatch after 7 days.
- **Code:** `internal/tsa`, `internal/audit` (`stamp.go`), table `audit_seal_stamps`,
  `API_AUDIT_TSA_URL`. **UI:** Seals ("Timestamped through …").

### Export (of the Audit log)
- **Brief:** a file of the changes the Audit log's filters select between two days, at most
  a year apart: CSV for a spreadsheet or JSON lines for an archive.
- **Detail:** needs `audit.event.export`; each export is itself on the Audit log ("Audit log
  exported").

### Export (of a list)
- **Brief:** a file of a list's rows, the ticked ones or all the screen shows (its tab and search
  apply), with the columns chosen, as Excel (.xlsx) or CSV. EN "Export", LT "Eksportuoti", RU
  "Экспорт"; the rows ticked are "selected" (LT "pažymėta", RU "выбрано").
- **Detail:** built in the browser from what the screen loaded, so it holds nothing the reader
  could not see there; a column the reader may not read is not offered. Not on the Audit log.
  A list loaded page by page (Orders, SIM Cards, Equipment) offers "All matching the filters (n)"
  instead of All shown: every page matching its tab, filters and sort, fetched when exporting.
  A log loaded page by page as it is read (System's Errors) exports what is shown.
  Since WARE-45 Export starts select mode: the rows are ticked on the list, then the sheet shows
  them ("3 selected", Change) instead of asking.
  Employees first (WARE-43), then every list (WARE-44); the plan and mockups are
  `docs/ux/list-export.html`.
  Only with [Export data](#export-data) (`workwear.data.export`).
- **Code:** `@ppe/ui` `lib/table-export.ts`, `lib/use-selection.ts`, `components/export-sheet.tsx`,
  `components/selection-bar.tsx`; People's columns `apps/workwear/src/lib/employee-export.ts`.
  **UI:** Export (screen header, ⋯ on a phone), the selection bar's Export…, the Export sheet.

### Export data
- **Brief:** the permission to [export a list](#export-of-a-list): EN "Export data", LT
  "Eksportuoti duomenis", RU "Экспортировать данные".
- **Detail:** without it no list shows Export, in the header, under ⋯ or as select mode. The
  built-in Administrator, Manager and Employee hold it (migration 0059 gave it to every role but
  the add-on ones, since everyone could export before); a role added since has it only when
  ticked. Not [Export (of the Audit log)](#export-of-the-audit-log), which is `audit.event.export`.
- **Code:** `role.DataExport`, `workwear.data.export`; the apps' `session.can('data.export')`.
  **UI:** Roles & permissions, under Workwear & Equipment.

### Share (of a few rows)
- **Brief:** sending up to 10 of a list's rows, with the columns chosen, to someone outside the
  app, from the [Export](#export-of-a-list) sheet: **Copy as Text** (LT "Kopijuoti kaip tekstą",
  RU "Копировать как текст") or a **Share Link** (LT "Bendrinimo nuoroda", RU "Ссылка для
  просмотра"). EN "Share", LT "Bendrinti", RU "Поделиться".
- **Detail:** everyone may share; Export data adds the files beside it (without it the header's
  button reads Share, the sheet offers the two ways to share alone). Copy as Text is built in the
  browser and stored nowhere. A Share Link keeps the rows as the sharer saw them (a snapshot) for
  1, 7 or 30 days; anyone with the link opens it without signing in, until it expires or its sharer
  **revokes** it (EN "Revoke", LT "Atšaukti", RU "Отозвать") on [Shared Links](#shared-links).
  Revoking or expiring erases the rows. Employees only for now (WARE-51). Not "publish": nothing
  is public but the link itself.
- **Code:** `internal/domain/share`, `cmd/api/share-routes.go`; `@ppe/ui` `ShareOptions`
  (`components/export-sheet.tsx`), `exportText` (`lib/table-export.ts`); the public page
  `apps/workwear/src/routes/shared.tsx` at `/shared/<token>`. Spec `docs/specs/share-service.md`.
  **UI:** the Export sheet's How (Download a file; Share, up to 10 rows), Create Link, Link
  created, Copy Link.

### Shared Links
- **Brief:** the screen of the user's own links that are still open, to revoke them (WARE-49):
  EN "Shared Links", LT "Bendrinimo nuorodos", RU "Отправленные ссылки".
- **Detail:** name, type, rows, when shared, open until, Revoke (asked first). Someone else's
  links are never listed. Reached from People's ⋯, Link created and ⌘K.
- **Code:** `apps/workwear/src/routes/shared-links.tsx`, `/shared-links`; `GET /api/v1/shares`.

### Select mode
- **Brief:** the state of a list while an action picks its rows: the action's button (Export,
  Change Status…) starts it, and checkboxes and a bar naming the action appear. EN "select
  mode" (builders' word; readers see "3 selected", "Tick the rows…"), LT "žymėjimo režimas",
  RU "режим выбора".
- **Detail:** a click on a row ticks it instead of opening it. Cancel, Escape or the finished
  action ends the mode. No list shows checkboxes outside it (WARE-45, `docs/ux/export-select-mode.html`).
- **Code:** `@ppe/ui` `lib/use-selection.ts`, `components/selection-bar.tsx` (`SelectModeBar`),
  `components/export-mode.tsx`.

### Changes (of a record)
- **Brief:** the section of an employee's, a catalogue item's or an order's page listing
  that record's changes, newest first; a user's are under ⋯ → Changes on Users.
- **Detail:** for whoever may open the record. Not called History, which is the old name of
  Orders. On every record page (an order, an employee, a catalogue item, an asset) it is closed at first (its heading opens it,
  `collapsible`), so what comes before it stays in view.
- **Code:** `GET /api/v1/audit-events/{employees|catalogue|orders|assets|users}/{id}`,
  `RecordChanges` in `@ppe/audit`.

### Soft delete
- **Brief:** marking a row deleted (`deleted_at`) instead of removing it.
- **Detail:** used everywhere; reads filter `deleted_at IS NULL`.

### Organisation timezone
- **Brief:** the one timezone all dates are shown and filtered in.
- **Code:** `API_ORG_TIMEZONE` (Europe/Vilnius). **UI:** "Dates are shown in Europe/Vilnius."

### Date form
- **Brief:** the one way each language writes a date, shown and typed: **2026-10-15** in
  English, **2026.10.15** in Lithuanian, **15.10.2026** in Russian.
- **Detail:** every date field takes it (`DateInput`) and every date is shown in it, whatever
  the browser's own settings; something that is not a real day is refused ("Not a date. Type
  it as 2026-10-16."). Compact rows keep day and month ("24 Sept"). The Items Given Record and
  the confirmation page keep their own English / Russian dates.
- **Code:** `formatDay`, `parseDay` (`@ppe/ui/lib/dates`).

### Developer Logic Manual (the manual)
- **Brief:** the product contract. Section (§) and algorithm (A, C, D, E) references point to it.
- **Detail:** `../PPE-documents/Workwear_Equipment_App_Developer_Logic_Manual.docx`;
  `docs/testing.md` maps its rules to tests.

---

## 11. UI elements

The parts of the screens (navigation, page header, panels, lists and how they stack, the
order pane, form sheets, menus, states), the patterns people move through and the rules for
the words on screen are in [ui-language.md](ui-language.md). This file keeps the domain and
the labels of the domain's own controls.

---

## 12. Company Assets

Specified in [asset-service.md](specs/asset-service.md) and
[ADR 0004](architecture/adr/0004-company-assets.md). The API and the SIM card register are built;
the asset page with giving, returning, Not Returned and the blocking email, Given SIM and
Equipment on the employee page, Equipment & Furniture and signed copies, too. The product contract is
`../PPE-documents/GAVORT_SIM_ir_inventoriaus_apskaitos_uzduotis.pdf` (the **assets brief**,
v1.0, 2026-10-08); § references in this section point to it, not to the manual.

### Company Assets
- **Brief:** the staff app's section for the company's individually tracked items: SIM
  Cards, and Equipment & Furniture.
- **Detail:** a register (list) per kind with tabs that count, an item's page, and the
  employee page's Given SIM and Equipment sections. Not workwear: workwear is ordered by
  catalogue item and quantity, and never comes back.
- **Code:** `internal/domain/asset`, `routes/assets.tsx` (G then A). **UI:**
  Company Assets (short label Assets), with two screens listed under it in the rail, the sidebar and More:
  **SIM Cards** (`/assets/sim-cards`) and **Equipment** (`/assets/equipment`), also the
  screens' titles. Equipment holds equipment and furniture alike.

### Asset
- **Brief:** one physical item the company owns and tracks on its own: a SIM card, a
  computer, a desk.
- **Detail:** one record per physical item; three identical laptops are three assets, never
  one line with a quantity (§2, §15). Its **kind** is SIM or EQUIPMENT. An asset is not a
  catalogue item and is never on an order.
- **Code:** table `assets` (planned). **UI:** "SIM", "asset"; never "item" alone, which
  is a catalogue item.

### SIM card
- **Brief:** an asset of kind SIM: one physical card.
- **Detail:** its **SIM No.** (the number printed on the card) and **Phone No.** are
  different facts: a card has one SIM No. for life, and its phone number may be unknown when
  it arrives (§2, §4). The SIM No. is kept exactly as typed, leading zeros included.
  Seen with **See SIM Cards** (`asset.sim.read`) and changed with **Manage SIMs**
  (`asset.sim.write`), as Equipment & Furniture is with **See Equipment & Furniture** and
  **Manage Equipment & Furniture** (`asset.equipment.write`; migration 0049).
- **UI:** "SIM" (plural "SIMs"), never "SIM card": **Add SIM**, **Edit SIM**, SIM No., Phone No.
  Lithuanian and Russian also say "SIM" (not "SIM kortelė", "SIM-карта"). The one exception
  is the screen's name, **SIM Cards** (SIM kortelės, SIM-карты), since 2026-10-17.

### PIN and PUK
- **Brief:** a SIM card's PIN and PUK, as printed on the back of its **carrier** (the plastic
  card the SIM is snapped out of).
- **Detail:** kept sealed (ADR 0005), never shown until someone with **Show PIN and PUK**
  (whoever sees SIM cards, `asset.sim.read`, since WARE-37) asks, each time recorded. The SIM No. is an **ICCID** in the code and the
  docs: 89 and 17 more digits, sometimes the filler F; the screens say **SIM No.**, never ICCID.
- **UI:** **Show PIN and PUK**, **Hide**, **Add PIN and PUK**, **Save PIN and PUK**. "PIN" and
  "PUK" are the same in every language.

### Scan SIMs
- **Brief:** adding newly received SIM cards in a batch by reading their carriers: the
  **front** (the SIM No.'s barcode) and the **back** (PIN and PUK), with the **Camera** or from
  photos (**Choose Photos**), checked in a list, then **Add N SIMs**.
- **Detail:** a trial app at `/apps/sim-scan/` for now (ADR 0005, 0006); what the batch shares is **For
  every SIM**, read only (a label and its value a line) until **Edit For every SIM** opens its form (**Save**,
  **Cancel**). A card read without its back is added without PIN and PUK (**No Back**). On a phone the
  camera is full screen, as a camera app (**Scan with the Camera**): the SIMs read so far above it, a tap
  opening one to check or correct (a bin, **Remove SIM N**, and **Done**), **Read Now** taking the next reading at once, the
  **Torch** where the phone has one, and the last card's picture with the count going back to the list.
- **UI:** **Scan SIMs**, **SIM N** (the card being scanned), **Photo of the SIM No.**, **Photo
  of the PIN and PUK**, **Next SIM**, **Edit** (the card being scanned's values), **Camera**, **Stop Camera**, **Choose Photos**, **No
  Back**, **Clear List**, **Add N SIMs**; on a phone **Scan with the Camera**, **Close the camera**, **Read Now**,
  **Torch**, **Review N SIMs**, **Edit For every SIM** (the pencil, before the first card), **Try Again** (the camera not
  allowed); the review's filters **All**, **To fix**, **No back**, and **Scan More** beside **Add N SIMs**.

### Equipment & Furniture
- **Brief:** assets of kind EQUIPMENT, each with a **category**: Computer, Phone, External
  Drive, Furniture or Other.
- **Detail:** has a Name and an optional Serial No.; has no connection status (§17).
- **UI:** **Add Asset**; its form's **Save**.

### Inventory No.
- **Brief:** the company's unique number of an asset, `SIM-000001`, `PC-000001`, ….
- **Detail:** suggested from a counter per prefix (SIM, PC, PH, DRV, FUR, AST) or typed in
  when the company already numbered the item. Unique; a number once used is never given to
  another asset, and the system never changes one by itself (§16).

### Provider and Plan
- **Brief:** the mobile operator a SIM card is from, and its tariff plan.
- **Detail:** the provider's e-mail address, on Settings, is the To of the emails staff
  write to it (activation, blocking). Nothing is sent from the app.

### SIM providers, the default provider, the default Non-return Value, a provider's e-mail and default plan
- **Brief:** the providers Add SIM offers, listed by an administrator for the organisation,
  the one of them Add SIM chooses first and the Non-return Value it fills in; each provider
  with the e-mail its activation and blocking emails go to, and the plan Add SIM fills in
  for its new cards and Give SIM for its cards that have none.
- **Code:** `settings.SIMProviders` (`settings.SIMProvider{Name, Email, DefaultPlan}`),
  `sim_providers` (`{name, email, default_plan}`); `settings.DefaultSIMProvider`,
  `default_sim_provider`; `settings.DefaultSIMNonReturnValueCents`,
  `default_sim_non_return_value_cents`. **UI:** **SIM providers** on Settings in
  Administration, with **Default provider**, **No default**, each provider's **E-mail** and
  **Default plan**, and **Default Non-return Value (€)**.
- **Detail:** changing them changes no card already registered; a card whose provider is no
  longer listed keeps it, and a card's own plan is never replaced. Until migration 0039 there
  was one default plan for all providers.

### Company name
- **Brief:** the organisation's name as its emails write it: the [default company](#default-company)'s.
- **Detail:** until migration 0057 it was a field on Settings (**Company**, **Company name**),
  which became the first company.
- **Code:** the mail template field `{{company.name}}`.

### Connection status
- **Brief:** what the provider says about a SIM card's service: **Not Activated**, **Active**
  or **Blocked**.
- **Detail:** recorded by staff with **Change Status** once the provider confirms; changing it
  never activates or blocks anything, and never changes where the card is or who holds it
  (§5). SIM cards only. A blocked card is not a returned card.
- **UI:** Status column, **Change Status**.

### Assignment
- **Brief:** one giving of an asset to one employee, from its **Given Date** until it is
  returned.
- **Detail:** an asset has at most one **open** assignment (not yet returned). A new holder
  is a new assignment with its own form; the old one is never overwritten (§2, §12). The
  brief's *išdavimas*.
- **Code:** table `asset_assignments` (planned). **UI:** **Assignments** on an asset's page.

### Holder (Held By)
- **Brief:** the employee of an asset's open assignment.
- **Detail:** stays the holder when the asset is marked Not Returned, and is still shown as
  the last holder when the whereabouts are Unknown (§3, §13). An employee leaving the company
  never ends an assignment.
- **UI:** Held By column; SIM Cards' Employee column (which says Office or Unknown when no one holds the card, or its whereabouts are unknown).

### Location
- **Brief:** where an asset physically is: **Office**, **With Employee** or **Unknown**.
- **Detail:** follows from the assignment, never typed: no open assignment is Office; an
  open one is With Employee, or Unknown when it is marked Not Returned with unknown
  whereabouts. Any other place is said in the asset's Comment (§3).
- **UI:** Held By / Location column (Equipment), SIM Cards' Employee column (Office or Unknown
  in place of a holder) and a SIM's card, the Office and Unknown filters.

### Give SIM, Give Asset
- **Brief:** registering that an asset was given to an employee: one form.
- **Detail:** only an asset in the Office with no holder can be given, and a SIM card only
  when Active. The employee signs the printed assignment form first (§6, §7, §17).
- **UI:** **Give SIM**, **Give Asset**; on success "SIM given to [Employee Name]."

### Given SIM
- **Brief:** the employee page's section of SIM cards the employee holds or held.
- **UI:** **Given SIM**, and **Equipment** beside it.

### Given Date and Days Held
- **Brief:** the date the asset was actually given, and the days since then (to today, or to
  the return date).
- **Detail:** the given date is a calendar day in the organisation timezone, never in the
  future, and kept apart from when the assignment was typed in. Days Held is how long it was
  held, not how long the service was active (§10).

### Return
- **Brief:** recording that an asset is physically back in the office.
- **Detail:** ends the open assignment; the asset is in the Office again. The connection
  status does not change (§11).
- **UI:** **Return** (LT Priimti, RU Принять: the counterpart of Give), one word for a SIM and
  an item, short enough to sit beside the card's numbers; a help tooltip says what it does.
  Formerly Register SIM Return / Register Asset Return.

### Not Returned
- **Brief:** a mark on an open assignment: the employee has not returned the asset and is
  not expected to soon.
- **Detail:** set with **Mark as Not Returned** and a comment. The asset stays with its
  holder and out of office stock. A later physical return is registered as usual, and the
  mark stays in the assignment (§13).
- **UI:** **Mark as Not Returned**, the Not Returned badge, tile and filter.

### Office stock (In Office)
- **Brief:** the assets in the office with no holder, the only ones that can be given.
- **Detail:** derived from open assignments, never counted by hand.

### Summary tiles
- **Brief:** Total, In Office, With Employees, Not Returned on the dashboards' Company
  Assets card; tapping one opens the register on its tab. The registers show the same
  figures as tabs instead, each with its count: SIM Cards All, Not Activated and Active (its
  Blocked cards are under All, its In Office and With Employees are the Location filter's Office and With Employee, and it
  does not filter Not Returned); Equipment All, In Office, With Employees, Not Returned.
- **Detail:** they overlap (a Not Returned card is also With Employees), so they are never
  added up (§3). Total excludes written-off cards.

### Assignment form (form)
- **Brief:** the paper document an employee signs for an assignment of a SIM card or a
  computer, separate from workwear's Items Given Record.
- **Detail:** printed from the Give form (**Print Form**, **Download PDF**), dated with the
  given date. Once the asset is given, the form's data is kept with the assignment and
  never changes, like a record's snapshot, with its own document hash. **Paper Form Signed**
  is ticked when the employee has signed; changing the form after printing clears it (§8).
- **UI:** Print Form (Print again once printed; prints from the page, no tab),
  Download PDF, and the checkbox "The employee has signed the printed form", recorded as
  Paper Form Signed. On an assignment: Print form again, Download PDF. Give's steps: **Who and when**,
  **Print the form and have it signed**, **Hand over the SIM** (the item). A print and a copied
  blocking email are recorded: "Form printed" (Format: Printed or PDF downloaded), "Blocking email
  prepared".

### Signed copy
- **Brief:** a scan or photo of the signed assignment form, kept with that assignment.
- **Detail:** may be added later, also after the return; its absence never blocks giving once
  Paper Form Signed is ticked (§9). A PDF, JPEG or PNG of up to 10 MB. Uploading again adds a
  copy: the newest is shown, the earlier ones stay. Only an assignment with a form has one.
- **UI:** **Upload Signed Form**, **Signed Copy Uploaded**, **Signed Copy Missing**; the
  register's **Documents** filter finds the missing ones.
- **Code:** kept in the Document Vault (phase 5): an assignment's copies are one document of the
  type **Signed form** (`asset.signed_form`), each copy a version; `SignedForms` in
  `internal/domain/asset`. In the vault it is listed as **Signed form**, never "attachment".

### Blocking email and Activation email
- **Brief:** an email to copy into the user's own e-mail, asking the provider to block a SIM
  card, or to activate one.
- **Detail:** prepared from its mail template, to the provider's e-mail; preparing it
  changes nothing; staff set Blocked or Active with Change Status once the provider confirms
  (§14). A copy is recorded ("Blocking email prepared", "Activation email prepared").
- **UI:** **Prepare Blocking Email** (a card not Blocked), **Prepare Activation Email** (a card
  not Active); on the sheet, **Send Email** opens the user's own mail app with the email
  filled in (a `mailto:` link): the user sends it from there, never the app.

### Mail template
- **Brief:** the text of an email the app prepares, one for each place that prepares one
  (a **use case**: SIM activation, SIM blocking), which administrators edit.
- **Detail:** four parts, **To**, **Cc** (optional), **Subject** and **Message**, writing **fields** as
  `{{key}}` (`{{sim.number}}`, `{{provider.email}}`), filled in when the email is prepared; a
  field without a value shows as its label in brackets, `[Phone Number]`. **Use Default Text**
  puts the default back in the form. Nothing is sent from the app: the user copies the
  email. Not "email template" in the code, and not a "notification".
- **Code:** `internal/domain/mailtemplate` (`Template`, `UseCase`, `Field`, `Message`),
  `mail_templates`, permission `template.email.write`. **UI:** **Mail Templates** in
  Administration, **Change Mail Templates** on Roles & permissions, **Fields**, **Preview**.

### Non-return Value
- **Brief:** what the employee owes if the asset is not returned; printed on the form with
  its currency.

### Received Date
- **Brief:** the date a SIM card arrived from the provider.
- **Detail:** the one place "received" is used; it never means Given.

---

## 13. App Launcher

The front door of the company's apps (ADR 0006; rules in
[app-launcher.md](specs/app-launcher.md)). Phases 1 to 3 are built.

### App Launcher
- **Brief:** the screen at `/apps/` that shows a user, as big tiles in groups, every app
  and shortcut their roles open.
- **Detail:** shares the staff app's sign-in. Someone with several apps lands on it after
  signing in at the staff app's start; someone with one app goes straight to it. Not a
  "portal", "home screen" or "dashboard" (the Dashboard is the staff app's screen).
- **Code:** `web/apps/launcher`, `@ppe/launcher`, `launcherHref`. **UI:** **Apps** (its
  title and every app's entry back to it); **App Launcher** where it is named among apps
  (⌘K).

### App
- **Brief:** something a tile opens by its address: Workwear & Equipment, Administration,
  Scan SIMs, PPE Crew.
- **Detail:** has a slug (`sim-scan`), a name in each language, an icon, a colour, a
  **group** and a **stage**. "Several apps" counts apps, never shortcuts.
- **Code:** `LauncherApp` with `kind: 'app'`, `APPS`, `hasSeveralApps`.

### Shortcut
- **Brief:** a tile that opens one screen inside an app: Create Order, Orders, SIM Cards.
- **Code:** `LauncherApp` with `kind: 'shortcut'` and its `parent`.

### Group
- **Brief:** where a tile sits: **Workwear & PPE**, **Company Assets**, **People & Crew**,
  **Administration**. From `lg` the groups are the launcher's rail.
- **Code:** `AppGroup`.

### Stage
- **Brief:** how far along an app is: **Live**, **Pilot**, **POC**, **In development**,
  **Retired**. Every stage but Live is a badge on the tile.
- **Detail:** POC and In development are **apps in testing**: seen only with **See apps in
  testing**, and shown only with **Show apps in testing** turned on. **Retired** takes a
  tile away from everyone; tiles are never deleted.
- **Code:** `launcher.Stage`, `AppStage`.

### Registry
- **Brief:** App Launcher's list of tiles, kept by the API (`launcher.apps`).
- **Detail:** the code's tiles (`launcherSpecs`) are put back at start-up when missing and
  kept as the code writes them until an administrator changes one, never over a change.
  Managed on **Manage apps**, which says who keeps a tile: **Kept by** (LT *Tvarko*, RU
  *Ведёт*) *The code* (LT *Kodas*, RU *Код*) or *Manage apps: changed here* (LT *Programų
  tvarkymas: pakeista čia*, RU *Управление приложениями: изменено здесь*). A tile may also be
  seen only with every one of some permissions: **Seen only with**, on Manage apps *And only
  with every one of these permissions* (LT *Ir tik turintys visas šias teises*, RU *И только
  со всеми этими правами*).
- **Code:** the foundation's `launcher` (`cmd/api/launcher.go`), `GET /api/v1/launcher`.

### Manage apps
- **Brief:** Administration's screen of App Launcher's tiles: **Register app**, **Edit**,
  **Move earlier** / **Move later**, each app's **Feedback** and **Changes**.
- **Code:** permission `launcher.app.admin` (Administrator's). **UI:** **Manage apps** (short
  **Apps**).

### Testers, See apps in testing, Show apps in testing
- **Brief:** the built-in role (**Testers**) holding the one permission (**See apps in
  testing**, `launcher.app.preview`) that sees apps in testing; the launcher's switch (**Show apps
  in testing**, per device) that shows them.
- **Detail:** administrators see apps in testing only when they are Testers too.
- **Code:** `role.KeyTesters`, `role.AppsPreview`.

### Feedback (on an app)
- **Brief:** what someone says about an app from its tile: **Works well**, **Confusing** or
  **Something broke**, and what they were trying to do.
- **Detail:** sent with the device and language; read on Manage apps. Not an audit event.
- **Code:** `launcher.feedback`, `client.launcher.sendFeedback`.

### Linked site
- **Brief:** an app on another site with its own sign-in, such as PPE Crew; its tile shows ↗
  and opens it in a new tab.
- **Detail:** one of three **hosting tiers**: *built here* (this origin, the user's sign-in),
  *sandbox* (an outside POC on its own domain, never the sign-in; phase 4) and *linked*.
- **Code:** `AppTier` `'linked'`. **UI:** *Another site, with its own sign-in*.

### Pinned, Recent
- **Brief:** tiles a user pinned (**Pin** / **Unpin** in a tile's ⋯), shown first; and the
  last six opened.
- **Detail:** pins are the user's, on every device (the API); recent apps per device.
- **Code:** `launcher.pins`, `togglePin`, `noteOpened`.

### Published app
- **Brief:** an app on this site whose builds are published as versions and opened on the
  apps origin (`API_APPS_URL`, `/<slug>/`; under `/apps/<slug>/` before A15-3c) through
  channels, rather than baked in at a fixed address. Scan SIMs is one.
- **Detail:** not "deployed" (a deploy updates the whole site) nor "released". A deploy
  publishes its build to Preview; `make prod-publish` publishes one from a git ref.
- **Code:** `launcher.versions`, `api -publish-app`, `PUBLISHED_APPS`. **UI:** *Published*
  (a version's date); on Manage apps' **Where it runs**, **Published app** (LT *Publikuota
  programėlė*, RU *Опубликованное приложение*).

### App token
- **Brief:** a published app's own sign-in on its own origin (A15-2, `API_APPS_URL`): its
  user's session hands it over, it lasts an hour at most and ends with the session, and it
  may do only what the app's tile declares (`launcherSpecs`' Actions), as its user holds it.
- **Detail:** not a "session" (the app never holds the session cookie) nor an API token. It
  never confirms the password or the second factor: a step needing one is the staff apps'.
- **Code:** identity's `app_tokens`, `/api/v1/apps/…`, `launcherApps` (the launcher's `AppFor`). **UI:** *Published
  app signed in / signed out* on Security.

### Version, Channel; Audience
- **Version:** one published build of an app, named by its commit's date and hash
  (`2026.11.04-1c7f2a1ee57c`), never changed. **UI:** **Version** (LT *Versija*, RU *Версия*).
- **Channel:** a name that points at one version: **Stable** (LT *Stabili*, RU
  *Стабильная*), **Beta** (*Beta*, *Бета*), **Preview** (*Peržiūra*, *Предпросмотр*).
  **Make Stable** (and Beta, Preview) points it at a version: promoting is making a newer
  one Stable, rolling back an older one. Stable is for whoever sees the app; Beta and Preview
  for testers. Not "branch", "track" or "environment".
- **Trials**, **Stable follows deploys:** removed in A15-3c (2026-12-09, decided 2026-12-08); older
  Audit log entries may still name them.
- **Variant:** removed on 2026-11-05 (a channel with its own name, label and audience); an
  app's channels are Stable, Beta and Preview only. Older Audit log entries still say
  *Channel changed* for one.
- **Versions** (in a tile's ⋯): where a user chooses the channel an app opens on for them;
  kept per user. Off Stable, the app shows a stripe: *You are using Beta · Version …* with
  **Back to Stable**.
- **Profile:** what a version may do beyond the staff app's policy, from the capabilities its
  build declares: *Standard*, or *Camera and readers* (`device`).
- **Code:** `launcher.Channel`, `AppChannel`, `ChannelStripe`, `mayOpenChannel`.
- **Audience** (UI: **Who sees it**): the permissions whose holders see a tile (any of
  them), or everyone signed in. Seeing is not doing: the API still decides what anyone can
  do.

---

## 14. Personnel files

A person's identity documents, kept sealed (ADR 0007; rules in
[personnel-service.md](specs/personnel-service.md) and [ai-usage-service.md](specs/ai-usage-service.md)).
Decided, being built; the app that reads them is **Import Documents** (docs-import), to be
replaced by **Scan Documents** (docs-scan, decided 2026-11-21, to build).

### Personnel files
- **Brief:** the context that owns a person's identity documents and how long they are kept.
- **Detail:** special care: numbers, codes and images are sealed with the person's own key,
  shown only with a permission and a recent sign-in, every showing recorded. Contracts and other
  personal documents may join later. One person's part is their **personnel file** (code:
  subject).
- **Code:** `internal/personnel`, schema `personnel`. **UI:** Personnel files (permission group).

### Identity Document
- **Brief:** a passport, ID card or residence permit of a person, as read and saved.
- **Detail:** its kind, issuing state, date of issue and expiry date are plain; its number,
  personal code, MRZ, place of birth, issuing authority, and the names, birth date, nationality
  and sex it gives are sealed. A later document of the same kind **supersedes** the earlier one,
  which stays in the file until the file goes.
- **Code:** `vault.documents` of type `identity.<kind>` with `vault.identity_details` (ADR 0010; `personnel.identity_documents` before A16-3). **UI:** "ID document", the kind's own name (Passport,
  ID card, Residence permit) where it is known.

### MRZ (machine-readable zone)
- **Brief:** the two or three lines of letters, digits and `<` at the bottom of a passport's
  data page or on the back of an ID card.
- **Detail:** printed in OCR-B, with check digits over the number and the dates (ICAO Doc 9303:
  TD1 3 × 30, TD2 2 × 36, TD3 2 × 44). The app reads it in the browser, no AI; the API checks it
  again. Names in it have no diacritics (`ZUKAUSKAITE`), so the printed names are typed.
- **Code:** `@ppe/mrz`, `internal/personnel/mrz`. **UI:** MRZ, with "the document's code" in
  explanations.

### Document Copy
- **Brief:** the photo of a document's page or side as kept: a passport's data page, an ID card's
  front and back.
- **Detail:** re-encoded on the phone before it is sent (metadata gone), sealed with the person's
  key. Not an employee **photo**, and never sent to the AI.
- **Code:** a `vault.files` row in the role of its side (`personnel.document_copies` before A16-3). **UI:** Document Copy, Document Copies.

### Portrait
- **Brief:** the person's picture on the document, cut out of the page.
- **Detail:** kept sealed with the document's copies. A **photo** may be made from it, grey or
  **AI-coloured**.
- **UI:** Portrait.

### AI-coloured photo
- **Brief:** an employee photo made by colouring a document's grey portrait with AI.
- **Detail:** only colour is taken from the model (the luminance lock), the person's consent is
  recorded, it is labelled AI-coloured wherever it appears, and it is never used as the ID badge
  photo. **Make Colour Photo (AI)** makes one; **AI colour photos** on Settings allows it.
- **Code:** `employee_photos.ai_generated`. **UI:** AI-coloured.

### Add to Employee Record
- **Brief:** the switch on a scan's review step: whether this document's data also goes onto the
  employee record.
- **Detail:** off by default, chosen per document and saved with it. On: birth date, nationality
  and sex are offered for the employee, and the employee page's **Identity** section shows the
  document. Off: the document is filed only; the employee page says "valid until".
- **Code:** `on_employee_record`. **UI:** Add to Employee Record (on the scan's review and the
  employee page), **Take Off Employee Record** (the employee page); the section **Identity**.

### Show Document
- **Brief:** opening a document's sealed fields, or one of its copies.
- **Detail:** needs the permission to read personnel documents and a recent sign-in; recorded
  each time, hidden again after 60 s.
- **UI:** Show Document.

### Scan Document, Recent scans, Download Archive, Save to Personnel
- **Brief:** Import Documents' second screen: one person's passport or ID card photographed page
  by page, each page flattened, then downloaded as one archive or saved to their personnel file.
- **Detail:** each photo becomes a **page** in the browser: turned the way up its MRZ reads, its
  4 corners found and flattened (a perspective transform), drawn anew without the camera's
  metadata. **Download Archive** keeps the pages on the server as a zip named after the person
  and the kind (`Surname_Given_passport.zip`), sealed under the scan's own key, for its maker
  alone, then deleted after `API_PERSONNEL_SCAN_DAYS` (3); **Recent scans** lists them.
  **Save to Personnel** hands the pages to **Import to Personnel** (the first screen), which
  saves the Identity Document as usual. The other screen is **Import to Personnel**.
- **Code:** `web/apps/docs-import/src/routes/scan`, `@ppe/scan-kit/perspective`,
  `internal/personnel/scan`, `personnel.scans`. **UI:** Scan Document, Recent scans, Download
  Archive, Save to Personnel, Import to Personnel.

### Adjust Corners, Check corners
- **Brief:** moving a page's 4 corners by hand, and the mark on a page whose corners were hard
  to find.
- **Detail:** the corners are dragged, or moved with the arrow keys; the page is flattened
  again from them. A page is marked **Check corners** when its edges were weakly found.
- **UI:** Adjust Corners, Check corners; Turn Left, Turn Right.

### Scan Documents, Scans, Find Employee, Update Employee
- **Brief:** the phone app that reads a passport or ID card first and then finds the person; its
  home, the user's recent scans; and its steps.
- **Detail:** **Scans** shows the user's kept scans as a photo grid, each marked saved, not saved
  or MRZ not read. **Scan Document** opens the camera; **Find Employee** offers the employees with
  the **Same name** or a **Similar name**, or holding the document's personal code or number, each
  compared field by field, with **Use This Employee**, **Merge Employees…** for two records of one
  person, and **Add as New Employee**. **Update Employee** lists what the record would **take from
  the document**, field by field, under **Add to Employee Record** (on by default in this app);
  **Save Document** files it. **Scan Next Document** starts again. Not "Scan Document" for the app:
  that is the action, and Import Documents' screen until it is retired.
- **Code:** `web/apps/docs-scan`, `POST /api/v1/personnel/documents/match`. **UI:** Scan
  Documents, Scans, Not saved, Saved, MRZ not read, Find Employee, Choose Another Employee…,
  Update Employee, Take from the document, Already the same, Save Document, Scan Next Document.

### MRZ, MRZ agrees, Printed, Check, Typed (a field's source)
- **Brief:** the mark beside each field Scan Documents read, saying where its value came from.
- **Detail:** **MRZ**: from the MRZ, its check digits right. **MRZ agrees · check the letters**:
  a name read from the printed text whose letters, folded, equal the MRZ's; the MRZ has no
  accents and the OCR may drop one, so the user compares it with the document and ticks **I have
  compared the names with the document**. **Printed**: the date of issue, taken because it lies 5
  or 10 years before the expiry. **Check**: a doubtful reading to compare with the document.
  **Typed**: entered or corrected by the user. When the MRZ cannot be read, **Retake** or **Type
  the MRZ**.
- **UI:** MRZ, MRZ agrees · check the letters, Printed, Check, Typed; I have compared the names
  with the document; Retake, Type the MRZ.

### Mark Employment Ended, Legal Hold, retention
- **Brief:** when the person's employment ended, which starts the clock; and a stop on it.
- **Detail:** documents are kept while the person is employed and 3 years after (the personal
  file's period in Lithuanian law), then **shredded**: the person's key is deleted and nothing
  of theirs opens again. A **Legal Hold** (a date and a reason) keeps them longer.
- **UI:** Mark Employment Ended, Employment ended, Legal Hold.

### Personnel Documents (role)
- **Brief:** the built-in role that may scan, save and show identity documents.
- **Detail:** holds `personnel.document.write` and `personnel.document.read`; no other built-in
  role has them, Administrator included. AI colouring is a third permission, given separately.

### AI Usage, Monthly AI Budget, OpenAI API Key
- **Brief:** the record of every AI call (operation, tokens, cost, who, when), the monthly limit
  on its cost, and the company's key to OpenAI.
- **Detail:** the cost is the app's estimate from the price table on Settings; OpenAI's invoice
  is the bill. The key is entered once and never shown again, only its last four characters.
- **Code:** `internal/aiusage`, `ai_usage`. **UI:** AI Usage (Administration), Settings → **AI**.

## 15. Document Vault

The organisation's documents, of fixed types, with their versions, templates and search
(ADR 0008; rules in [vault-service.md](specs/vault-service.md),
[document-template-service.md](specs/document-template-service.md) and
[outbox-service.md](specs/outbox-service.md)). Phase 1 is built (upload, versions, links, search, the
Documents sections); sealed types, templates, the worker and moving the records in are to come.

### Document Vault
- **Brief:** the context, and the staff app's screen, that keeps documents, makes them from
  templates and finds them.
- **Detail:** stores uploaded documents, generated ones and copies of the app's own records
  (assignment forms, Items Given Records, signed copies); lists identity documents from
  Personnel files without keeping them. Not a general file share: every document has a type.
- **Code:** `internal/vault`, schema `vault`, permissions `vault.*`. **UI:** Document Vault (Main
  nav, `/vault`); the employee page's and an asset's **Documents** section.

### Document
- **Brief:** one paper of a known type (a contract, a certificate, an invoice), with its versions
  and the people and things it is linked to.
- **Detail:** has a type, a title, optional dates and a number, and at least one version. A
  document is what a user finds and opens; the **file** is the bytes a version holds. An Identity
  Document is Personnel files', not a vault document. Company Assets' **Documents** column and
  filter are about signed copies and keep their name.
- **Code:** `vault.documents`, `document.Document`. **UI:** Document, Documents.

### Document type
- **Brief:** what kind of document it is, fixed in code: Employment contract, Certificate,
  Invoice, Assignment form, …
- **Detail:** decides whether it is sealed, how long it is kept, what it must be linked to, who
  may see and change it, how it may come to be (Origin) and which files it takes. Administrators
  choose templates, never types.
- **Code:** `vault.Types()`, `type` (`employment.contract`). **UI:** Type.

### Version
- **Brief:** one state of a document: the first upload or generation, a newer file, the signed
  copy.
- **Detail:** versions are never changed or deleted; the newest is the one shown. Each has its
  **Origin** and a document hash.
- **Code:** `vault.versions`. **UI:** Version, v1, v2…; **Add Version**.

### Origin
- **Brief:** how a document or version came to be.
- **Detail:** a document is **Uploaded**, **Generated** from a template, or **Kept
  automatically** (an assignment form or Items Given Record copied by the worker; code
  `archived`). A version is also **Signed** (Upload Signed Copy) or **Added** (a newer file).
- **Code:** `origin`. **UI:** Origin.

### Linked to (subject)
- **Brief:** the people and things a document is about: an employee, a company, an employment,
  an asset, an order, a supplier.
- **Detail:** a document is found from each of them (the employee page's Documents). Links made
  by generation or by keeping a record automatically are **locked**. Code calls each one a
  **subject**.
- **Code:** `vault.links`, `subject_kind`, `subject_id`. **UI:** Linked to.

### Access label (vault)
- **Brief:** a document's classification for access, never shown: who may see it.
- **Detail:** a document carries its type's access label (`vault`, or `employment` for the
  employment documents) and each linked asset's (`asset.sim`, `asset.equipment`). A reader sees it
  holding every access label's read permission (`vault.document.read`, `vault.employment.read`,
  `asset.sim.read`, `asset.equipment.read`; A11-2b). Not a link's **label**, which is the linked
  subject's name (`vault.links.label`, `Link.Label`).
- **Code:** `labels` (`vault.documents`, `vault.links`), `Document.Labels`, `Link.Labels`,
  `internal/vault/labels.go`. **UI:** none.

### Employment documents
- **Brief:** contracts, their annexes, NDAs and other employment papers: the sealed types.
- **Detail:** seen and changed only by the add-on role **Employment Documents**
  (`vault.employment.read`, `.manage`), Administrator not included. Kept for a period after
  employment ends, then **shredded**; a **Legal Hold** stops it.
- **UI:** Employment documents (group), Employment contract, Annex, NDA.

### Sealed
- **Brief:** a document whose files and values are encrypted with a key of its own.
- **Detail:** a property of its type (Employment documents). Opening one needs a recent sign-in
  and is recorded; its read text is never kept, only search words without digits. Shredding
  deletes the key, so nothing of it opens again.
- **Code:** `sealed`, `vault.document_keys`. **UI:** Sealed (badge), with ⓘ.

### Kept until
- **Brief:** the day a document goes by its type's retention rule.
- **Detail:** empty while it cannot be known (the person is still employed) or when the type is
  kept until removed. Not the document's own validity (**Valid until**, for a certificate).
- **Code:** `retain_until`. **UI:** Kept until.

### Document template
- **Brief:** the text of a kind of document with fields to fill in, edited in Administration.
- **Detail:** belongs to one type; a **Draft** is edited, **Publish** freezes it as a new
  version, **Retire** hides it from Generate. Made of blocks (headings, paragraphs, lists,
  tables, signatures) and fields `{{employee.name}}`; no logic. Later also an uploaded Word
  file. Not a Mail template.
- **Code:** `vault.templates`, `vault.template_versions`, `internal/vault/template`. **UI:**
  Document Templates (Administration), Draft, Published, Retired, **Save Draft**, **Publish**,
  **Retire**.

### Field, Asked field
- **Brief:** a value a template fills in: from the app (the employee's name, the company's
  code) or **asked** of the user when generating (a salary, a position).
- **Detail:** asked fields are declared by the template with a label, a kind (text, long text,
  date, number, money, choice) and whether they are required.
- **Code:** `fields.go`, `input.<key>`. **UI:** Fields (panel), **Add Asked Field**.

### Generate Document…, Preview, Generate
- **Brief:** making a document from a published template for an employee.
- **Detail:** type, template, employment, asked fields, then **Preview** (a PDF marked
  PREVIEW), then **Generate**, which numbers, draws and stores it as a locked PDF. Refused when
  a value changed after the preview.
- **Code:** `POST /api/v1/vault/generate`. **UI:** Generate Document… (employee page), Preview,
  Generate.

### Document number
- **Brief:** a generated document's number, per type and year (`EC-2026-0001`).
- **Detail:** given on Generate, never reused; printed in the footer with the version and hash.
  Not an order's **record number**.
- **Code:** `number`, `vault.document_number_counters`. **UI:** No.

### Upload Document…, Upload Signed Copy
- **Brief:** adding a document from a file; adding the signed paper of a generated one as its
  next version.
- **Detail:** PDF, JPEG or PNG (Word later), up to 20 MB, read from the file's first bytes.
  Company Assets' **Upload Signed Form** stays the assignment's own action; its copies are stored
  in the vault.
- **UI:** Upload Document…, Upload Signed Copy.

### Read text, text states
- **Brief:** the text the worker reads from a version's file, so search finds what is in it.
- **Detail:** from a PDF's own text, else by OCR (Lithuanian, Russian, English). States:
  **Waiting to be read**, **Reading**, **Read**, **No text found**, **Couldn't read**; **Read
  Again** queues it once more. Sealed types keep no text.
- **Code:** `vault.version_text` (`pending`, `reading`, `read`, `none`, `failed`, `skipped`).
  **UI:** the states above, Read Again.

### Verify
- **Brief:** checking that a kept assignment form or Items Given Record still matches its
  source's document hash.
- **UI:** Verify; Matches, Does not match.

### Worker, Job
- **Brief:** the background program that reads text, keeps records and converts files, and one
  piece of its work.
- **Detail:** runs beside the API (`api -worker`, the docworker container) and takes jobs from
  a queue in the database. System shows it; the Overview warns when it is silent or jobs fail.
- **Code:** `internal/outbox`, `outbox.jobs`. **UI:** Worker (System), jobs.

## 16. Qualifications

### Qualifications
- **Brief:** what a person can do: the trades they work in, each **Main** or **Additional**, their
  level and skills in each, the welding they can do and other skills (ADR 0011).
- **Detail:** recorded for anyone, a candidate, an employee or a former employee, and changed over
  time. Chosen from the published **qualifications topology**; no free-text notes. Not
  certificates (a later step: papers with an expiry).
- **Code:** `internal/competence`, schema `competence`. **UI:** Qualifications; See qualifications,
  Manage qualifications (permissions).

### Qualifications topology
- **Brief:** the tag groups and tags qualifications are chosen from, as an administrator edits and
  publishes them.
- **Detail:** kept as **versions**: a published version never changes; there is one shared draft
  at a time; the staff app uses the newest published version. Version 1 was **seeded by
  migration** from the client's lists. Codes never change once published; labels, descriptions and
  rules may. Publishing never rewrites a person's choices.
- **Code:** `internal/competence/topology`, `competence.topology_versions`, `ppe.topology.v1`,
  `@ppe/topology`. **UI:** Qualifications topology; See the qualifications topology, Manage the
  qualifications topology (permissions).

### Tag group, Tag
- **Brief:** a tag group is a named set of choices with a rule (**One** or **Many**, at least a
  minimum: **Required**); a tag is one choice, and holding it may **open** groups shown under it.
- **Detail:** the top-level groups, **Positions**, **Welding Capability** and **Other Skills**, are
  always on the card. A tag defined once may sit in several groups (a **shared tag**: MMA, MIG/MAG,
  TIG); a group opened by several tags (a **shared group**: Level) is filled in separately under
  each. A **record group** (Welding Capability) is added any number of times, each record with its
  own choices. At most five groups deep. Each has a description, shown on hover. A **retired** tag
  leaves the choices but stays in the filters, and people who hold it keep it.
- **Code:** `topology.Group`, `topology.Tag`, `choice` `one`/`many`, `min`, `top`, `record`,
  `opens`, `retired`. **UI:** Tag group, Tag, One, Many, Required, Retired.

### Position, Main, Additional
- **Brief:** a trade a person works in (a tag of the Positions group); each held one is **Main** or
  **Additional**, exactly one Main.
- **Detail:** having no position is allowed and warned of; a Welder with no Welding Capability is
  warned of. A position shows only the groups it opens (Pipefitter: Level, Pipefitter Skills).
- **Code:** `topology.PositionsGroup` (`positions`), `RoleMain`, `RoleAdditional`. **UI:**
  Positions, Main, Additional (the first position on the card is Main).

### Filter by qualifications
- **Brief:** the People list's **Qualifications** filter, in three tabs (WARE-90) put side by side
  for the client to choose one: **B - qualification** (the default; the qualification picker, each
  card a condition, combined by **OR** or **AND**), **A - Tag field** (one box of tag chips) and
  **Old** (each group's tags as chips).
- **Code:** `components/qualifications-filter.tsx`, `components/qualifications-tag-field.tsx`,
  `@ppe/topology` `matchesPickerFilter`, `matchesFilter`. **UI:** Filter by qualifications,
  B - qualification (LT B - kvalifikacija, RU B - квалификация), A - Tag field (LT A - žymų laukas,
  RU A - поле меток), Old (LT Senas, RU Старый), Combine the cards, OR / AND (LT ARBA / IR, RU
  ИЛИ / И), Welding Capability, one record.

### Edit Qualifications…
- **Brief:** changing a person's qualifications on their Qualifications tab.
- **Detail:** the card is built from the newest published topology; a problem (no Main among
  held positions, a required group left empty) stops Save, a warning (no position, a Welder
  without Welding Capability) does not. A tag's description shows on hover, by its ⓘ and by a
  long press. Edited in place on the tab with the **qualification picker**: one box to type tags
  in, adding to a card (a position, a Welding Capability record started by its Process, Other
  Skills), a list (Positions, Welding Capability, Other Skills) or **All tags**; the first
  position is Main, moved by ↑ ↓; **Required ·** names what the cards still lack; **Undo last
  edit**, **Start over**, **Save**, **Cancel**. A save refused because a newer version was
  published while the card was open shows the cards built from that version, the unsaved choices
  kept.
- **Code:** `components/qualifications.tsx` (`useQualificationsEdit`; its editor `@ppe/qualifications`' `QualificationPicker` over `@ppe/topology`'s `picker.ts`), `PUT /api/v1/qualifications/employees/{id}`. **UI:**
  Qualifications (tab), Edit Qualifications…, Add a tag to *part* (LT Pridėti žymą, RU Добавить
  метку), Tags for *part*, All tags (LT Visos žymos, RU Все метки), Required · (LT Privaloma, RU
  Обязательно), Undo last edit (LT Atšaukti paskutinį keitimą, RU Отменить последнее изменение),
  Start over (LT Pradėti iš naujo, RU Начать заново), Move *position* up / down, Remove *card*.

### Draft, Edit draft, Check draft, Publish, Discard draft
- **Brief:** the one shared **draft** of the qualifications topology, which whoever may manage the
  topology changes item by item and then publishes as the next version, or discards.
- **Detail:** **Edit draft** starts it from the newest published version (or opens it). Each group
  and tag is saved on its own; a published one is **Retired** (and **Restored**), never deleted; one
  new in the draft may be **Deleted**. **Check draft** lists what keeps it from being published.
  **Publish…** lists every change and its effect on people's cards; publishing never rewrites anyone's
  choices. **Discard draft…** drops it. A choice a newer version took away is shown on the card with
  **Take away**.
- **Code:** `topology.Service` (`StartDraft`, `SaveGroup`, `SaveTag`, `Publish`, `Discard`), `CheckDraft`, `Diff`;
  `routes/qualifications-draft.tsx`. **UI:** Draft, Edit draft, Check draft, Publish…, Publish version n,
  Discard draft…, Retire group, Retire tag, Restore, New tag…, New group…, Take away.

### Locked, Take over
- **Brief:** an item of the topology's draft another editor is changing is **Locked**: read-only to
  others, with **Take over**, which ends their lock and drops their unsaved changes to it (Q6).
- **Detail:** a lock is taken on the first change, renewed every 30 seconds and lapses 2 minutes after
  the last; the editor taken over is told at their next renew or save, naming who took over.
- **Code:** `topology.Lock`, `Service.Lock`, `TakeOver`, `competence.topology_locks`. **UI:** Locked,
  Take over.

### Canvas, Tidy layout, Find
- **Brief:** the qualifications topology drawn as boxes and lines (the **canvas**), beside the outline
  (Q5b): each group a box with its tags, a line from a tag to each group it opens.
- **Detail:** in the draft, a group is dragged to place it, a line is drawn from a tag to a group to
  link them; **Tidy layout** places every group again; **Find** zooms to a tag or group. Where boxes
  sit is no change of the rules.
- **Code:** `routes/qualifications-canvas.tsx`, `lib/topology-canvas.ts`, the body's `layout`. **UI:** Outline,
  Canvas, Show as, Tidy layout, Find a tag or group.

### Outline, Card preview
- **Brief:** Administration's read-only **Qualifications topology** screen shows a version of the
  topology as an **outline** (each group, its rule, its tags and what each opens) and a **card
  preview** (Edit Qualifications as that version builds it, to try; nothing is saved).
- **Detail:** opened by See the qualifications topology (WARE-79). The outline is the canvas's
  list form, for a phone and a screen reader; the canvas itself comes with editing (Q5).
- **Code:** `@ppe/topology` `outline`, `@ppe/qualifications` `QualificationPicker`, `apps/admin/src/routes/qualifications.tsx`.
  **UI:** Qualifications topology, Read-only, Version, Outline, Card preview, Clear the card.

### Welding Capability
- **Brief:** one combination a person can weld: **Process** (one, required), **Scope** (Plate,
  Pipe or both) and **Material** (when known).
- **Detail:** a record group; search matches its choices inside one record. Welding is recorded
  this way for anyone, a Welder or not; Tack Welding's methods are a Pipefitter's skill.
- **Code:** the group `welding`. **UI:** Welding Capability, Process, Scope, Material.

---

## Translations

The staff app speaks English, Lithuanian and Russian (each user's choice). The
confirmation page, hand-over mode and the Items Given Record stay English / Russian.

| English | Lietuvių | Русский |
|---|---|---|
| Dashboard | Suvestinė | Сводка |
| Manager Dashboard | Vadovo suvestinė | Сводка менеджера |
| Employee Dashboard | Darbuotojo suvestinė | Сводка сотрудника |
| Create Order | Kurti užsakymą | Создать заказ |
| Clear order | Išvalyti užsakymą | Очистить заказ |
| Orders | Užsakymai | Заказы |
| People (the screen; was Employees) | Žmonės | Люди |
| Employed / Candidates / Former (tabs) | Dirbantys / Kandidatai / Buvę | Работающие / Кандидаты / Бывшие |
| All (tab: everyone) / Migris (tab) / Most urgent first | Visi / Migris / Skubiausi pirmi | Все / Migris / Сначала самые срочные |
| Waiting (time) / Indicative decision / Late / wk | Laukimo trukmė / Orientacinė sprendimo data / Vėluojama / sav. | Время ожидания / Ориентировочная дата решения / Опоздание / нед. |
| Valid until / Migris: ends … / Migris: ended … | Galioja iki / Migris: baigiasi … / Migris: baigėsi … | Действует до / Migris: истекает … / Migris: истекло … |
| Candidate / Former employee | Kandidatas / Buvęs darbuotojas | Кандидат / Бывший сотрудник |
| Employment / Employed by / Employed from / Employed until | Įdarbinimas / Dirba / Dirba nuo / Dirbo iki | Трудоустройство / Работает в / Работает с / Работал до |
| Employ… / Move to Another Company… / End Employment… | Įdarbinti… / Perkelti į kitą įmonę… / Baigti darbą… | Принять на работу… / Перевести в другую компанию… / Завершить работу… |
| Migris / Submit for Migris… / Update Migris… | Migris / Pateikti į Migris… / Atnaujinti Migris… | Migris / Подать в Migris… / Обновить Migris… |
| Submitted to Migris / Migris answered / Not submitted to Migris | Pateikta į Migris / Migris atsakė / Nepateikta į Migris | Подано в Migris / Ответ Migris / Не подано в Migris |
| Waiting / Approved / Rejected (Migris) | Laukiama / Patvirtinta / Atmesta | Ожидается / Одобрено / Отклонено |
| Item Catalogue | Prekių katalogas | Каталог предметов |
| Item Set / Item Sets | Prekių rinkinys / Prekių rinkiniai | Набор предметов / Наборы предметов |
| Add Item Set | Pridėti rinkinį | Добавить набор |
| Users | Naudotojai | Пользователи |
| Administration | Administravimas | Администрирование |
| Roles & permissions | Rolės ir teisės | Роли и права |
| Role / Permission | Rolė / Teisė | Роль / Право |
| Equipment Assignments (role) / See Equipment & Furniture (permission) | Įrangos išdavimai / Matyti įrangą ir baldus | Выдачи оборудования / Видеть оборудование и мебель |
| See Item Sets (permission) | Matyti prekių rinkinius | Видеть наборы предметов |
| Change Item prices (permission) | Keisti prekių kainas | Изменять цены предметов |
| Export data (permission) | Eksportuoti duomenis | Экспортировать данные |
| Share / Copy as Text / Share Link | Bendrinti / Kopijuoti kaip tekstą / Bendrinimo nuoroda | Поделиться / Копировать как текст / Ссылка для просмотра |
| Shared Links / Revoke | Bendrinimo nuorodos / Atšaukti | Отправленные ссылки / Отозвать |
| Settings | Nustatymai | Настройки |
| Backups | Atsarginės kopijos | Резервные копии |
| Audit log | Audito žurnalas | Журнал аудита |
| Changes (of a record) / Change | Pakeitimai / Pakeitimas | Изменения / Изменение |
| Made in / Reference | Kur atlikta / Nuoroda į užklausą | Где сделано / Номер запроса |
| Replacements due | Reikia pakeisti | Требуется замена |
| Assigned to | Kam skirta | Для кого |
| Add Item | Pridėti prekę | Добавить предмет |
| + Add New Employee | + Naujas darbuotojas | + Новый сотрудник |
| Use This Employee / Add as New Employee | Naudoti šį darbuotoją / Pridėti kaip naują darbuotoją | Выбрать этого сотрудника / Добавить как нового сотрудника |
| Same name / Similar name | Tas pats vardas / Panašus vardas | То же имя / Похожее имя |
| Review / Not the Same Person (possible duplicates) | Peržiūrėti / Ne tas pats žmogus | Просмотреть / Это разные люди |
| Merge with… / Merge Employees / Keep record | Sujungti su… / Sujungti darbuotojus / Palikti įrašą | Объединить с… / Объединить сотрудников / Оставить запись |
| Review / Review order | Peržiūrėti / Užsakymo peržiūra | Проверить / Проверка заказа |
| Mark as Ordered | Pažymėti kaip užsakytą | Отметить как заказанный |
| Ordered / Given | Užsakyta / Išduota | Заказано / Выдано |
| Open Employee Confirmation | Atidaryti darbuotojo patvirtinimą | Открыть подтверждение сотрудника |
| Confirmation link | Patvirtinimo nuoroda | Ссылка для подтверждения |
| Send link | Siųsti nuorodą | Отправить ссылку |
| Hand over now | Išduoti dabar | Выдать сейчас |
| Record signed paper confirmation | Pažymėti pasirašytą popierinį patvirtinimą | Отметить подписанное подтверждение на бумаге |
| Mark as Signed & Given / Signed | Pažymėti kaip pasirašytą ir išduotą / Pasirašyta | Отметить как подписанный и выданный / Подписано |
| View Record / Print Record | Peržiūrėti įrašą / Spausdinti įrašą | Открыть запись / Печать записи |
| View Order / Print Order (order pane) | Peržiūrėti užsakymą / Spausdinti užsakymą | Открыть заказ / Печать заказа |
| Delete order… | Ištrinti užsakymą… | Удалить заказ… |
| Copy for WhatsApp | Kopijuoti į WhatsApp | Копировать для WhatsApp |
| Supplier's WhatsApp group | Tiekėjo WhatsApp grupė | Группа поставщика в WhatsApp |
| Suppliers / Add Supplier / Delete supplier… | Tiekėjai / Pridėti tiekėją / Ištrinti tiekėją… | Поставщики / Добавить поставщика / Удалить поставщика… |
| Supplier / No supplier | Tiekėjas / Tiekėjas nenurodytas | Поставщик / Поставщик не указан |
| Internal code / Company code / VAT code | Vidinis kodas / Įmonės kodas / PVM mokėtojo kodas | Внутренний код / Код предприятия / Код плательщика НДС |
| Supplier's code (an item's tag) | Tiekėjo kodas | Код поставщика |
| Edit Sizes | Keisti dydžius | Изменить размеры |
| Save as Employee Default | Išsaugoti kaip numatytąjį | Сохранить как размер сотрудника |
| Preferred language | Pageidaujama kalba | Предпочитаемый язык |
| Photos / Add Photo / Remove | Nuotraukos / Pridėti nuotrauką / Pašalinti | Фото / Добавить фото / Удалить |
| Actions / Search actions / Record / Copy Link | Veiksmai / Ieškoti veiksmų / Įrašas / Kopijuoti nuorodą | Действия / Искать действия / Запись / Копировать ссылку |
| Edit Photo / Adjust / Crop / Original | Redaguoti nuotrauką / Koreguoti / Apkarpyti / Originalas | Редактировать фото / Настроить / Обрезать / Оригинал |
| Rotate left / Rotate right / Straighten / Auto-fix / Brightness / Contrast / Reset | Pasukti į kairę / Pasukti į dešinę / Ištiesinti / Automatiškai pataisyti / Šviesumas / Kontrastas / Atstatyti | Повернуть влево / Повернуть вправо / Выровнять / Автокоррекция / Яркость / Контраст / Сбросить |
| Free / Square / 3:4 (ID badge) / Save as it is | Laisvai / Kvadratas / 3:4 (pažymėjimui) / Išsaugoti kaip yra | Свободно / Квадрат / 3:4 (пропуск) / Сохранить как есть |
| Default (photo) / Make Default | Pagrindinė / Padaryti pagrindine | Основное / Сделать основным |
| Used for: Profile, ID badge, Sizing, Receipt | Naudojama: Profilis, Pažymėjimas, Dydžių matavimas, Gavimo patvirtinimas | Используется для: Профиль, Пропуск, Подбор размера, Получение |
| Size group | Dydžių grupė | Группа размеров |
| Picture / Pictures | Paveikslėlis / Paveikslėliai | Изображение / Изображения |
| Clothing / Shoes / No size | Drabužiai / Avalynė / Be dydžio | Одежда / Обувь / Без размера |
| Purchase price | Pirkimo kaina | Закупочная цена |
| Price (the accounting price) | Kaina | Цена |
| Service period | Naudojimo laikotarpis | Срок службы |
| Usage time | Naudojimo trukmė | Срок использования |
| Items given | Išduotos prekės | Выданные предметы |
| Active / Inactive / Incomplete | Aktyvi / Neaktyvi / Neužpildyta | Активен / Неактивен / Не заполнен |
| Reorder | Užsakyti vėl | Заказать снова |
| Needs you | Reikia jūsų dėmesio | Требует внимания |
| Key figures | Pagrindiniai rodikliai | Основные показатели |
| Setup | Sąranka | Настройка |
| Last backup | Paskutinė kopija | Последняя копия |
| Recent backups | Naujausios kopijos | Последние копии |
| Keep me signed in | Likti prisijungus | Оставаться в системе |
| Cookies | Slapukai | Cookie (файлы cookie) |
| Signed-in devices / This device | Prisijungę įrenginiai / Šis įrenginys | Устройства со входом / Это устройство |
| Sign out all other devices | Atjungti visus kitus įrenginius | Выйти на всех других устройствах |
| Confirm your password | Patvirtinkite slaptažodį | Подтвердите пароль |
| Second factor | Antrasis veiksnys | Второй фактор |
| Authenticator app / Set up your authenticator app | Autentifikavimo programėlė / Nustatykite autentifikavimo programėlę | Приложение-аутентификатор / Настройте приложение-аутентификатор |
| Authenticator code / Use a recovery code | Autentifikavimo kodas / Naudoti atkūrimo kodą | Код аутентификатора / Использовать код восстановления |
| Recovery codes / I have saved them | Atkūrimo kodai / Išsisaugojau | Коды восстановления / Я их сохранил(а) |
| Reset authenticator | Išvalyti autentifikavimo programėlę | Сбросить аутентификатор |
| Second factor (a badge) / Not set up yet | Antrasis veiksnys / Dar nenustatytas | Второй фактор / Ещё не настроен |
| N recovery codes left | Liko N atkūrimo kodų | Осталось N кодов восстановления |
| Enter your authenticator code / Use the authenticator code | Įveskite autentifikavimo kodą / Naudoti autentifikavimo kodą | Введите код аутентификатора / Использовать код аутентификатора |
| Save your recovery codes / Copy codes | Išsisaugokite atkūrimo kodus / Kopijuoti kodus | Сохраните коды восстановления / Скопировать коды |
| Back to sign in | Grįžti į prisijungimą | Вернуться ко входу |
| Confirm it’s you (Confirm your password, with a second factor) | Patvirtinkite, kad tai jūs | Подтвердите, что это вы |
| Wrong authenticator code / Recovery code used / Authenticator code confirmed | Neteisingas autentifikavimo programėlės kodas / Panaudotas atkūrimo kodas / Autentifikavimo kodas patvirtintas | Неверный код приложения-аутентификатора / Использован код восстановления / Код аутентификатора подтверждён |
| Authenticator app set up / Authenticator app reset | Autentifikavimo programėlė nustatyta / Autentifikavimo programėlė išvalyta | Приложение-аутентификатор настроено / Приложение-аутентификатор сброшено |
| Published app signed in / Published app signed out | Publikuota programėlė prisijungė / Publikuota programėlė atsijungė | Опубликованное приложение вошло / Опубликованное приложение вышло |
| Security | Sauga | Безопасность |
| Overview / Needs attention | Apžvalga / Reikia dėmesio | Обзор / Требует внимания |
| Overview / Person / Employment / Workwear / Company assets / Documents / Changes (the employee page's tabs) | Apžvalga / Asmuo / Įdarbinimas / Darbo drabužiai / Įmonės turtas / Dokumentai / Pakeitimai | Обзор / Профиль / Трудоустройство / Спецодежда / Имущество компании / Документы / Изменения |
| Latest changes / Open <area> (the employee's Overview) | Naujausi pakeitimai / Atidaryti: <sritis> | Последние изменения / Открыть: <раздел> |
| Seals / Verify / Export | Antspaudai / Patikrinti / Eksportuoti | Печати / Проверить / Выгрузить |
| Usage / Active people | Naudojimas / Aktyvūs asmenys | Использование / Активные люди |
| System / Errors / Status | Sistema / Klaidos / Būsena | Система / Ошибки / Состояние |
| Sign-ins / Sign-in failed / Unknown account | Prisijungimai / Prisijungti nepavyko / Nežinoma paskyra | Входы / Неудачный вход / Неизвестная учётная запись |
| Signed out other devices / Password set / Password change failed | Atjungė kitus įrenginius / Slaptažodis nustatytas / Slaptažodžio pakeisti nepavyko | Выход на других устройствах / Пароль установлен / Не удалось сменить пароль |
| Access review / Mark as reviewed | Prieigos peržiūra / Pažymėti kaip peržiūrėtą | Проверка доступа / Отметить как проверенный |

The dictionaries in `web/apps/workwear/src/i18n/{en,lt,ru}` are the source; this
table follows them.

Company Assets (proposed: not in the dictionaries yet, which become the source when the
screens are built):

| English | Lietuvių | Русский |
|---|---|---|
| Company Assets | Įmonės turtas | Имущество компании |
| SIMs / SIM | SIM | SIM |
| SIM Cards (the screen) | SIM kortelės | SIM-карты |
| Equipment (the screen) | Įranga | Оборудование |
| Equipment & Furniture | Įranga ir baldai | Оборудование и мебель |
| Inventory No. / SIM No. / Phone No. / Serial No. | Inventoriaus Nr. / SIM Nr. / Telefono Nr. / Serijos Nr. | Инвентарный № / № SIM / № телефона / Серийный № |
| Provider / Plan | Tiekėjas / Planas | Оператор / Тариф |
| SIM providers | SIM tiekėjai | Операторы SIM |
| Default provider / No default | Numatytasis tiekėjas / Be numatytojo | Оператор по умолчанию / Без оператора по умолчанию |
| Default Non-return Value | Numatytoji negrąžinimo vertė | Стоимость при невозврате по умолчанию |
| Default plan | Numatytasis planas | Тариф по умолчанию |
| E-mail (a provider's) | El. paštas | E-mail |
| Company / Company name | Įmonė / Įmonės pavadinimas | Компания / Название компании |
| Companies / Add Company / Delete company… | Įmonės / Pridėti įmonę / Ištrinti įmonę… | Компании / Добавить компанию / Удалить компанию… |
| Default company / Default / Make Default | Numatytoji įmonė / Numatytoji / Padaryti numatytąja | Компания по умолчанию / По умолчанию / Сделать по умолчанию |
| Not Activated / Active / Blocked | Neaktyvuota / Aktyvi / Užblokuota | Не активирована / Активна / Заблокирована |
| Change Status | Keisti būseną | Изменить статус |
| Office / With Employee / Unknown | Biure / Pas darbuotoją / Nežinoma | В офисе / У сотрудника / Неизвестно |
| Held By | Kas turi | У кого |
| Assignment / Assignments | Išdavimas / Išdavimai | Выдача / Выдачи |
| Give SIM / Give Asset | Išduoti SIM / Išduoti turtą | Выдать SIM / Выдать имущество |
| Given SIM | Išduotos SIM | Выданные SIM |
| Given Date / Days Held | Išdavimo data / Turima dienų | Дата выдачи / Дней на руках |
| Return | Priimti | Принять |
| Not Returned / Mark as Not Returned | Negrąžinta / Pažymėti kaip negrąžintą | Не возвращено / Отметить как не возвращённое |
| Total SIMs / In Office / With Employees | Iš viso SIM / Biure / Pas darbuotojus | Всего SIM / В офисе / У сотрудников |
| Print Form / Paper Form Signed | Spausdinti aktą / Aktas pasirašytas | Печать акта / Акт подписан |
| Download PDF / Print again | Atsisiųsti PDF / Spausdinti dar kartą | Скачать PDF / Напечатать ещё раз |
| Preview PDF / PDF Preview / Print / Open in New Tab (SIM Cards' list) | Peržiūrėti PDF / PDF peržiūra / Spausdinti / Atidaryti naujame skirtuke | Просмотр PDF / Предпросмотр PDF / Печать / Открыть в новой вкладке |
| Upload Signed Form / Signed Copy Uploaded / Signed Copy Missing | Įkelti pasirašytą aktą / Pasirašyta kopija įkelta / Trūksta pasirašytos kopijos | Загрузить подписанный акт / Подписанная копия загружена / Нет подписанной копии |
| Prepare Blocking Email | Paruošti blokavimo laišką | Подготовить письмо о блокировке |
| Prepare Activation Email | Paruošti aktyvavimo laišką | Подготовить письмо об активации |
| Mail Templates / Change Mail Templates | Laiškų šablonai / Keisti laiškų šablonus | Шаблоны писем / Изменять шаблоны писем |
| To / Cc / Subject / Message (an email's) | Kam / Kopija / Tema / Laiškas | Кому / Копия / Тема / Текст письма |
| Send Email | Siųsti laišką | Отправить письмо |
| Fields / Preview / Use Default Text | Laukai / Peržiūra / Naudoti numatytąjį tekstą | Поля / Предпросмотр / Взять текст по умолчанию |
| Non-return Value / Received Date | Negrąžinimo vertė / Gavimo data | Стоимость при невозврате / Дата получения |
| Add SIM / Add Asset | Pridėti SIM / Pridėti turtą | Добавить SIM / Добавить имущество |
| Scan SIMs / Camera / Stop Camera / Choose Photos | Skenuoti SIM / Kamera / Išjungti kamerą / Pasirinkti nuotraukas | Сканировать SIM / Камера / Выключить камеру / Выбрать фото |
| Front / Back (a carrier's) / No Back | Priekis / Nugarėlė / Be nugarėlės | Лицевая / Обратная / Без обратной стороны |
| Scan with the Camera / Close the camera / Read Now / Torch | Skenuoti kamera / Uždaryti kamerą / Nuskaityti dabar / Žibintuvėlis | Сканировать камерой / Закрыть камеру / Считать сейчас / Фонарик |
| Review N SIMs | Peržiūrėti N SIM | Просмотреть N SIM |
| All / To fix / No back (the review's filters) / Try Again | Visos / Taisyti / Be nugarėlės / Bandyti dar kartą | Все / Исправить / Без обратной / Повторить |
| For every SIM / Clear List / Add N SIMs | Visoms SIM / Išvalyti sąrašą / Pridėti N SIM | Для всех SIM / Очистить список / Добавить N SIM |
| Photo of the SIM No. / Photo of the PIN and PUK / Next SIM | SIM Nr. nuotrauka / PIN ir PUK nuotrauka / Kita SIM | Фото № SIM / Фото PIN и PUK / Следующая SIM |
| PIN / PUK | PIN / PUK | PIN / PUK |
| Show PIN and PUK / Add PIN and PUK / Save PIN and PUK | Rodyti PIN ir PUK / Pridėti PIN ir PUK / Išsaugoti PIN ir PUK | Показать PIN и PUK / Добавить PIN и PUK / Сохранить PIN и PUK |

App Launcher (the source is `@ppe/launcher`'s `text.ts`):

| English | Lietuvių | Русский |
|---|---|---|
| Apps (the launcher, the entry back to it) | Programos | Приложения |
| App Launcher | Programų sąrašas | Список приложений |
| All apps / Pinned / Recent | Visos programos / Prisegtos / Neseniai atidarytos | Все приложения / Закреплённые / Недавние |
| Workwear & PPE / People & Crew (groups) | Darbo drabužiai ir AAP / Žmonės ir brigados | Спецодежда и СИЗ / Люди и бригады |
| Live / Pilot / POC / In development | Veikia / Bandoma / Prototipas / Kuriama | Работает / Пилот / Прототип / В разработке |
| Pin / Unpin | Prisegti / Atsegti | Закрепить / Открепить |
| On this site, with your sign-in / Another site, with its own sign-in | Šioje svetainėje, su jūsų prisijungimu / Kita svetainė, su savu prisijungimu | На этом сайте, с вашим входом / Другой сайт, со своим входом |
| Retired | Nebenaudojama | Выведено из работы |
| Show apps in testing | Rodyti bandomas programas | Показывать приложения на испытании |
| Feedback / Works well / Confusing / Something broke / Send feedback | Atsiliepimas / Veikia gerai / Neaišku / Kažkas sugedo / Siųsti atsiliepimą | Отзыв / Работает хорошо / Непонятно / Что-то сломалось / Отправить отзыв |
| Manage apps (Administration) / Register app / Move earlier / Move later / Who sees it | Programų tvarkymas / Registruoti programą / Perkelti aukščiau / Perkelti žemiau / Kas mato | Управление приложениями / Зарегистрировать приложение / Переместить выше / Переместить ниже / Кто видит |
| Testers (role) / See apps in testing / Manage apps (permissions) | Bandytojai / Matyti bandomas programas / Tvarkyti programas | Тестировщики / Видеть приложения на испытании / Управлять приложениями |
| Personnel files / Personnel Documents (role) | Asmens bylos / Asmens dokumentai | Личные дела / Личные документы |
| Import Documents (app) | Dokumentų importas | Импорт документов |
| ID document / Passport / ID card / Residence permit | Asmens dokumentas / Pasas / Asmens tapatybės kortelė / Leidimas gyventi | Документ личности / Паспорт / ID-карта / Вид на жительство |
| Document Copy / Document Copies / Portrait | Dokumento kopija / Dokumento kopijos / Portretas | Копия документа / Копии документа / Портрет |
| Issued on / Expires on / Place of Birth / Issuing Authority | Išduotas / Galioja iki / Gimimo vieta / Išdavusi institucija | Дата выдачи / Действует до / Место рождения / Орган, выдавший документ |
| Add to Employee Record / Identity (section) | Įrašyti į darbuotojo duomenis / Asmens duomenys | Добавить в данные сотрудника / Личные данные |
| Show Document | Rodyti dokumentą | Показать документ |
| Import to Personnel / Scan Document / Recent scans | Importuoti į asmens bylas / Nuskaityti dokumentą / Naujausi nuskaitymai | Импорт в личное дело / Сканировать документ / Недавние сканы |
| Download Archive / Save to Personnel | Atsisiųsti archyvą / Išsaugoti asmens bylose | Скачать архив / Сохранить в личном деле |
| Scan Documents (app) / Scans / Not saved / Saved / MRZ not read | Dokumentų skenavimas / Nuskaitymai / Neišsaugota / Išsaugota / MRZ neperskaityta | Сканирование документов / Сканы / Не сохранено / Сохранено / MRZ не прочитана |
| Find Employee / Choose Another Employee… / Update Employee / Take from the document / Already the same | Rasti darbuotoją / Pasirinkti kitą darbuotoją… / Atnaujinti darbuotoją / Paimti iš dokumento / Jau sutampa | Найти сотрудника / Выбрать другого сотрудника… / Обновить сотрудника / Взять из документа / Уже совпадает |
| Save Document / Scan Next Document | Išsaugoti dokumentą / Nuskaityti kitą dokumentą | Сохранить документ / Сканировать следующий документ |
| MRZ / Printed / MRZ agrees · check the letters / Check / Typed | MRZ / Atspausdinta / MRZ sutampa · patikrinkite raides / Patikrinkite / Įvesta | MRZ / Напечатано / MRZ совпадает · проверьте буквы / Проверьте / Введено |
| I have compared the names with the document | Palyginau vardą ir pavardę su dokumentu | Я сверил имя и фамилию с документом |
| Retake / Type the MRZ | Fotografuoti iš naujo / Įvesti MRZ | Переснять / Ввести MRZ |
| Adjust Corners / Check corners / Turn Left / Turn Right | Pataisyti kampus / Patikrinkite kampus / Pasukti kairėn / Pasukti dešinėn | Поправить углы / Проверьте углы / Повернуть влево / Повернуть вправо |
| Mark Employment Ended / Employment ended / Legal Hold | Pažymėti darbo pabaigą / Darbas baigtas / Draudimas naikinti | Отметить окончание работы / Работа окончена / Запрет удаления |
| Make Colour Photo (AI) / AI-coloured / AI colour photos | Sukurti spalvotą nuotrauką (DI) / Spalvinta DI / DI spalvotos nuotraukos | Сделать цветное фото (ИИ) / Раскрашено ИИ / Цветные фото с ИИ |
| AI Usage / Monthly AI Budget / OpenAI API Key | DI naudojimas / Mėnesio DI biudžetas / OpenAI API raktas | Использование ИИ / Месячный бюджет ИИ / API-ключ OpenAI |

Document Vault (decided, not built; ADR 0008):

| English | Lietuvių | Русский |
|---|---|---|
| Document Vault | Dokumentų saugykla | Хранилище документов |
| Qualifications / Qualifications topology | Kvalifikacijos / Kvalifikacijų topologija | Квалификации / Топология квалификаций |
| Tag group / Tag / Retired (tag) | Žymų grupė / Žyma / Nebenaudojama | Группа меток / Метка / Выведена |
| One / Many / Required (a group's rule) | Viena / Kelios / Privaloma | Одна / Несколько / Обязательно |
| Positions / Main / Additional / Not held | Pozicijos / Pagrindinė / Papildoma / Nėra | Позиции / Основная / Дополнительная / Нет |
| Edit Qualifications… | Keisti kvalifikacijas… | Изменить квалификации… |
| Welding Capability / Process / Scope / Material | Suvirinimo gebėjimas / Procesas / Apimtis / Medžiaga | Сварочный навык / Процесс / Область / Материал |
| Other Skills / Level | Kiti įgūdžiai / Lygis | Другие навыки / Уровень |
| Read-only / Outline / Card preview / Clear the card | Tik skaityti / Sąrašas / Kortelės peržiūra / Išvalyti kortelę | Только чтение / Список / Просмотр карточки / Очистить карточку |
| Draft / Edit draft / Check draft / Publish… / Discard draft… | Juodraštis / Redaguoti juodraštį / Tikrinti juodraštį / Paskelbti… / Atmesti juodraštį… | Черновик / Редактировать черновик / Проверить черновик / Опубликовать… / Отменить черновик… |
| Locked / Take over | Užrakinta / Perimti | Заблокировано / Перехватить |
| Canvas / Tidy layout / Find a tag or group | Schema / Sutvarkyti išdėstymą / Rasti žymą ar grupę | Схема / Упорядочить / Найти метку или группу |
| Retire / Restore / New tag… / New group… / Take away | Nebenaudoti / Grąžinti / Nauja žyma… / Nauja grupė… / Pašalinti | Вывести / Вернуть / Новая метка… / Новая группа… / Снять |
| Document / Documents (also the employee page's section) | Dokumentas / Dokumentai | Документ / Документы |
| Type (document type) / Version / Origin / Linked to | Tipas / Versija / Kilmė / Susieta su | Тип / Версия / Происхождение / Связан с |
| Uploaded / Generated / Kept automatically / Signed / Added (origins) | Įkelta / Sugeneruota / Išsaugota automatiškai / Pasirašyta / Pridėta | Загружено / Сформировано / Сохранено автоматически / Подписано / Добавлено |
| Upload Document… / Add Version / Upload Signed Copy | Įkelti dokumentą… / Pridėti versiją / Įkelti pasirašytą kopiją | Загрузить документ… / Добавить версию / Загрузить подписанную копию |
| Employment documents / Employment Documents (role) | Darbo dokumentai / Darbo dokumentai | Трудовые документы / Трудовые документы |
| Employment contract / Annex / NDA | Darbo sutartis / Priedas / Konfidencialumo sutartis | Трудовой договор / Приложение / Соглашение о неразглашении |
| Certificate / Training / Invoice / Other | Pažymėjimas / Mokymai / Sąskaita faktūra / Kita | Сертификат / Обучение / Счёт-фактура / Другое |
| Signed form (document type: an assignment's signed copies) | Pasirašytas aktas | Подписанный акт |
| Sealed / Kept until / Valid until | Užšifruota / Saugoma iki / Galioja iki | Зашифровано / Хранится до / Действует до |
| Document Templates / Document template | Dokumentų šablonai / Dokumento šablonas | Шаблоны документов / Шаблон документа |
| Draft / Published / Retired; Save Draft / Publish / Retire | Juodraštis / Paskelbta / Nebenaudojama; Išsaugoti juodraštį / Paskelbti / Nebenaudoti | Черновик / Опубликовано / Выведено из работы; Сохранить черновик / Опубликовать / Вывести из работы |
| Fields / Add Asked Field / Required | Laukai / Pridėti klausiamą lauką / Privalomas | Поля / Добавить запрашиваемое поле / Обязательное |
| Generate Document… / Preview / Generate | Generuoti dokumentą… / Peržiūra / Generuoti | Сформировать документ… / Предпросмотр / Сформировать |
| Document number (No.) | Dokumento numeris (Nr.) | Номер документа (№) |
| Waiting to be read / Reading / Read / No text found / Couldn't read / Read Again | Laukia nuskaitymo / Skaitoma / Nuskaityta / Teksto nerasta / Nepavyko nuskaityti / Nuskaityti dar kartą | Ожидает распознавания / Распознаётся / Распознано / Текст не найден / Не удалось распознать / Распознать снова |
| Verify / Matches / Does not match | Patikrinti / Sutampa / Nesutampa | Проверить / Совпадает / Не совпадает |
| Worker (System) | Foninė apdorojimo programa | Фоновый обработчик |

---

## Words to avoid

| Avoid | Say instead | Why |
|---|---|---|
| SIM card, SIM Card (in the UI), SIM kortelė, SIM-карта | **SIM**, **SIMs** | Since 2026-10-10 the screens say SIM; the code and these docs may still say SIM card. |
| ICCID (on screen) | **SIM No.** | The code checks an ICCID; people know the number on the card. |
| "employee" for a user | **user**, **staff member**, **the employee role** | An Employee receives workwear and never signs in. |
| Employees (for the screen or its link), the Employees list | **People**, the People list | Since WARE-83 the screen lists everyone, candidates and former employees too; its tab of those employed now is **Employed** (WARE-85). |
| applicant, recruit, prospect | **candidate** | The record of a person not employed yet; "applicant" suggests a hiring process the app does not have. |
| competency, skill matrix, skill tag (for the lists) | **qualifications**, **tag**, **tag group** | One word each: the lists are the qualifications topology, a choice is a tag. A certificate is a paper with an expiry, a later step. |
| employer, organisation, legal entity (for the employing company) | **company** | A supplier is a company too: say **supplier** for one items are bought from. |
| hired, fired, dismissed | **Employ…**, **End Employment…** | Neutral words, the same for any reason a person starts or leaves. |
| draft order, pending, partial, outstanding (as statuses) | **working order**; **Ordered** | Only ORDERED and GIVEN exist; a working order is not stored. |
| delivered, received, completed, closed | **Given** | The status is GIVEN, set only by a confirmation. A SIM card's **Received Date** (from the provider) is the one exception. |
| hand-over, issue, allocation (for an asset) | **assignment**; **Give SIM** / **Give Asset** | Hand-over mode is workwear's in-person confirmation. |
| act, receipt, record, hand-over form (for an asset) | **assignment form** (UI: Form) | Record and receipt are the order's Items Given Record. |
| returned (for a blocked card), deactivated, disconnected | **Blocked** | Blocking is a connection status; only Return makes a card returned. |
| lost, missing, stolen (for an asset) | **Not Returned**; location **Unknown** | Loss and write-off are not defined yet (assets brief §20). |
| stock, warehouse, free (for assets) | **In Office** (office stock) | One word for the tile, the filter and the location. |
| item, product (for an asset) | **asset**, **SIM card** | An item is a catalogue item, ordered by quantity. |
| quantity (of assets) | (none: one asset is one physical item) | |
| receipt (in the UI) | **Items Given Record** / **record** | `Receipt` is the code name. The UI says "Receipt WE-…" only on an employee's page. |
| History (in the UI) | **Orders**; a record's **Changes** | `history` is the route and namespace name; the screen is Orders. A record's list of changes is Changes. |
| activity log, change log, event log | **Audit log** | One screen, one name. |
| product, article, SKU | **item** / **catalogue item** | |
| cost, cost price, savikaina, supplier price, buy price | **purchase price** | "Cost" says nothing about to whom; *savikaina* is production cost. |
| sell price, sale price, net / gross price | **accounting price** | Nothing is sold to employees, and net / gross suggest VAT. |
| unit price, accounting price (in the UI) | **Price**; **Purchase price** for the other one | "Price" alone is the accounting price; the purchase price is never called just "price". The Items Given Record keeps "Unit price". |
| kit, bundle, template | **Item Set** | |
| expiry, lifetime, warranty | **service period** | |
| age, worn for | **usage time** | |
| approve, sign off (online) | **confirm receipt** | Signing is only for paper confirmation. |
| invite link (for the employee) | **confirmation link** | "Invite link" is the supplier group's WhatsApp link. |
| edit an order | (not possible) | After Mark as Ordered an order is immutable; delete is for demo and test orders only. |
| backup settings (as editable) | **backup service settings**, set on the server | The app only shows them. |
| Settings (for Account or Backups' panel) | **Account**; Backups **Settings** panel | Settings is the organisation's screen. |
| remember me, stay logged in, session (in the UI) | **Keep me signed in**; **sign-in** | One phrase on every screen; "session" is the code name. |
| log in, log out | **sign in**, **sign out** | |
| 2FA, two-factor, MFA, OTP, TOTP, one-time password (in the UI) | **second factor**; **authenticator app**; **authenticator code**; **recovery code** | The code's names stay in code. |
| login history, auth log, security log (in the UI) | **Sign-ins** on **Security** | "Security log" is the code's name for `identity.auth_events`. |
| revoke, kill (a session) | **sign out** (a device) | The same words as Account. |
| dashboard (in Administration) | **Overview** | The Dashboard is the staff app's screen of workwear figures. |
| error ID, trace ID, correlation ID (in the UI) | **reference** | One word on every error message. |
| logs, incidents (for the error list) | **Errors** on **System** | |
| portal, home screen, dashboard (for the launcher) | **Apps** (App Launcher) | The Dashboard is the staff app's screen of figures. |
| module, tool (for a tile) | **app** or **shortcut** | A shortcut opens a screen in an app; only apps count as "several apps". |
| scan, ID copy, passport copy (for what is kept) | **Document Copy** | "Scan" is what the person does; a photo is an employee's picture. |
| HR file, dossier, personal file (in the UI) | **Personnel files**; a person's **personnel file** | One name for the context and its part. |
| delete, erase (a person's documents, by retention) | **shred** (code), the documents **go** (UI) | Removing one document is Remove; the whole file is shredded by the retention rule. |
| file, attachment (for a stored document) | **document**; a version's **file** | A document has versions; a file is the bytes one version holds. |
| archive, repository, storage (for the Document Vault) | **Document Vault** | **Download Archive** is Scan Document's zip; "archived" is only the code's name for the origin Kept automatically. |
| revision, edition (of a document) | **version** | A template's versions are the same word: Draft, then Published. |
| form, blank, pattern (for a template) | **document template** | A form is Company Assets' assignment form; a mail template is an email's. |
| issue, create, produce (a document from a template) | **Generate** | "Issued on" is an ID document's date; nothing in the vault is issued. |
| encrypted, protected, private (for a document) | **Sealed** | One word for the badge and the rule. |
