# AGENTS.md

This file — rules binding on every frontend app
Frontend apps are built with pnpm reactjs and the latest typescript ver 7. 
UI component are `ui.shadcn.com` based.

What the parts, patterns and states are called, and how the words on screen are written
(casing, verbs, ellipsis, messages), is `docs/ui-language.md`; follow it for every new label.

`pnpm lint` (Biome, `web/biome.jsonc`, linter only, no formatter) must pass; it runs in CI.
Rules the tree broke when it was added are warnings for now (`pnpm lint:all` lists them): fix
a file's warnings when you change it. A rule here that a lint rule or test can check belongs
in `biome.jsonc` or a test rather than in this file.


## Layout

```
web/
  AGENTS.md              this file — rules binding on every app
  package.json           workspace root, no application code
  pnpm-workspace.yaml    which directories are workspace packages
  tsconfig.base.json     strict TypeScript settings apps extend
  packages/
    api-client/          the typed client every app uses, and the permission catalogue
    routing/             where each app is mounted (base path, staffHref, adminHref, launcherHref)
    i18n/                the language in use, plural, localized(); no app's words
    ui/                  the look: shadcn components (with Table stack), styles.css
                         (tokens and variants), panels, relative dates, use-load
    app-shell/           the sign-in and session (permissions, can()), Sign in, Confirm
                         your password, theme, density, password rules, the router
    backups/             how backups read, for Backups and the Dashboard's card
    sim-scan/            Scan SIMs: reading SIM carriers (barcode, PIN and PUK), pairing,
                         the review list and its rules; the readers' files' Vite plugin
    launcher/            App Launcher's list of apps and shortcuts (who sees each, where it
                         opens), its words, and each user's pinned and recent apps
    mrz/                 identity documents' MRZ (ICAO 9303): parsing, check digits, the
                         corrections they confirm, the LT personal code, fold() for names;
                         pure, no DOM, its test vectors shared with Go (testdata/mrz)
    id-docs/             reading an identity document as rules (photo slots, the draft, Save's
                         input, page, portrait and corner geometry): docs-import's, for docs-scan
  spikes/
    mrz/                 docs-import phase 1, throwaway: a bare page reading specimen photos,
                         and the scripts that measured it; never built into an image
    ui-sdk-csp/          docs-scan phase 1, throwaway: @ppe/ui's ui-sdk components served under
                         the device policy, with and without the csp-nonce tag
    viz/                 docs-scan phase 2, throwaway: printed names, dates, place and authority
                         read with tesseract.js and measured on made-up sides (README: verdict)
  apps/
    workwear/            the staff app, at /
    admin/               Administration, at /admin/: Users, Roles & permissions,
                         Settings, Backups
    sim-scan/            Scan SIMs, a trial (ADR 0005), published at /apps/sim-scan/
                         (ADR 0006 phase 3); moves into the staff app once it passes
    launcher/            App Launcher, at /apps/ (ADR 0006): every app a user's roles open
    docs-import/         Import Documents, published at /apps/docs-import/: choose the person, then read
    docs-scan/           Scan Documents, published at /apps/docs-scan/ (docs-scan plan): read first, then find
                         the person (Match), update, merge or add; replaces docs-import after its trial
```

**Two apps, one origin, one sign-in.** Administration is a separate app (ADR 0002) on the
staff app's origin, so both share the session cookie, and so everything the session code
keeps per origin: the Web Lock `workwear.refresh` (`withRefreshLock`: tabs of both apps take turns
to read a refused sign-in again, since another tab's Confirm your password may have rotated the
cookie; the refresh cookie and its exchange are gone since A12-4b), the BroadcastChannel `workwear.session` (Sign out in one signs out every tab of
both; Sign in in one makes the others read the sign-in again, and one that finds another user reloads) and the device's `workwear.theme`, `workwear.language`, `workwear.keepSignedIn` and
`workwear.density.*`. Never rename these per app. A link from one app to the other is a
plain `<a href>` (`staffHref`, `adminHref`), a full page load. In development open
Administration through the staff app's server, `http://localhost:5180/admin/`, which
proxies `/admin` to Administration's (port 5182, `pnpm --dir apps/admin dev`). The Scan SIMs
trial is a third app on the same terms, published on the apps origin (`API_APPS_URL`,
A15-3c; in development at `/apps/sim-scan/`, port 5184, `pnpm --dir apps/sim-scan dev`,
proxied from 5180 for `/apps/sim-scan` before the launcher's `/apps`). A **published app**
(ADR 0006 phase 3, `docs/specs/app-launcher.md`) builds with Vite's `base: './'` (its dev
server keeps `/apps/<slug>/`; nothing in its `index.html` may link from `/`: its favicons
are copies in its `public/`), ships `public/app.json` (`slug`, the folder's name; `profile`,
`standard` or `device`; `actions`, what its screens call, equal to its tile's spec in
`cmd/api/launcher.go`; `devPort`, its dev server's; the
staff app's, Administration's and App Launcher's are `published-apps.ts`' `fixedApps`), which is all the build, the deploy, the staff app's dev proxy
and e2e need to find it (start one with `make new-app SLUG= NAME=`, from
`web/templates/published-app`, which also adds its tile, published, in POC; change the template when the
apps' shared setup changes, as `pnpm check:new-app` in CI builds it), and reads where it is mounted and where its
files are from `@ppe/routing`'s `basePath` and `filesBase` (the apps origin's meta tags), never from
`import.meta.env.BASE_URL`; on the apps origin it signs in by an app token (`@ppe/app-shell`'s
`TokenApiProvider`), so its links to the staff apps are absolute (`staffHref`) and it never
asks for a password (a token passes no step-up); its frame is `@ppe/launcher`'s `SignedIn` and `AppFrame` (the
channel stripe and the channel rules, a way back, the Apps entry, Sign out, tabs), never one of its own: the frame's
bar scrolls away so the screen's `PageHeader` is the only sticky header. A phone's camera needs a secure address:
`VITE_HTTPS=1 pnpm --dir apps/sim-scan dev` serves it on the LAN over https with a throwaway
certificate. App Launcher is a fourth, at `/apps/` (`launcherHref`; port 5186,
`pnpm --dir apps/launcher dev`, proxied from 5180 for `/apps` and `/apps/…` only).

**Every app has a way back to App Launcher, and no app gains a row for it** (ADR 0006,
`docs/specs/app-launcher.md`). For a user with several apps (`hasSeveralApps(tiles)`
from `@ppe/launcher`, over `useLauncher().mine`: the user's launcher, loaded once per user and
page; a published app's frame by its view's `several`; `@ppe/launcher` binds `@remisb/foundation-core` and `-react`, A15-3c), an **Apps** entry (`Grip` icon, `launcherText().apps`, `launcherHref('/')`) sits in the
app's own menu: the More panel on a phone and the rail's or sidebar's foot elsewhere, or an
icon in the header of an app with no menu. For the same users the top-left logo (`Brand`'s `to`,
`launcherText().launcherName`) links there too, named by the app's name and a visually hidden ", App Launcher"
(never just "Apps", which the Apps entry is called); for anyone else it is a plain mark. A new tile is registered on Administration's
**Manage apps** (or, for every installation, added to `cmd/api/launcher.go`'s `launcherSpecs`).
Each app's `ApiProvider` sends its own slug as `app` (the `X-PPE-App` header), and an app
that shows records' sources calls `setAppNames(appNames(list.apps))` (`@ppe/audit`).

**Shared code lives in a package; an app keeps only its own screens and words.** A package
is TypeScript source like `api-client` (explicit `.ts` imports, no build step). Import a
component from `@ppe/ui/components/<name>`, never copy one into an app. An app's
`index.css` starts with `@import '@ppe/ui/styles.css'`, which also tells Tailwind to scan
the package. Tailwind scans nothing else outside the app: a package with components of its
own (`@ppe/app-shell`, `@ppe/audit`) is named with `@source '../../../packages/<name>/src'` in the `index.css`
of every app that uses it, or its classes are silently missing (each app's
`src/tailwind-sources.test.ts` fails then). Run shadcn's CLI in
`packages/ui` (its `components.json`).

**ui-sdk** (`@ui-sdk/react`, `@ui-sdk/core`, vercel-labs/ui; a beta, pinned exactly) is installed
in `packages/ui` beside shadcn/ui, so components built with it are `@ppe/ui`'s like any other.
Before using ui-sdk, follow the ui-sdk skill if it is installed, and read
`packages/ui/node_modules/@ui-sdk/react/docs/llms.txt` (pnpm keeps it under `packages/ui`, not
`web/node_modules`). To build a new component, also search `docs/core.md` there by heading, and
read `docs/rendering.md` next to it. Apps never import `@ui-sdk/*`: `@ppe/ui` wraps it, and uses it
only where shadcn/ui has nothing that fits (docs-scan plan D9): `drawer.tsx` (a bottom sheet a
finger drags, with snap points; `ActionSheet` and `createActionSheet`), `toast.tsx` (`toast()` and
`<Toaster />`, once at the root), `gallery.tsx` (pages over a thumbnail strip), `image-cropper.tsx`.
`styles.css` declares `@layer ui-sdk;` first, so every style of ours wins; `@ui-sdk/core/web.css`
is not loaded. **Every app's `index.html` carries `<meta property="csp-nonce" />`** (its
`csp.test.ts` checks it): with `style-src 'self'` and no nonce, ui-sdk then adds its CSS as
constructed style sheets; without the tag it adds `<style>` elements, which the policy blocks
(proved in `spikes/ui-sdk-csp`). Tests of a ui-sdk wrapper use `src/test/ui-sdk.ts` (jsdom's
stubs, strict mode, a render).

**Permissions, not roles, decide what a screen shows.** `session.can('order.order.delete')`,
from the sign-in's permissions (`GET /auth/session`; the user's roles may change, their names say nothing). The
server checks every request again; the UI only hides what would be refused.

## Languages

Both apps are in English, Lithuanian and Russian, each user's choice on Account, saved
on their account (`PUT /api/v1/users/me/language`) and so on every device; before sign-in,
the language last used on the device. Every word a user reads comes from `t` in `src/i18n`
(`t.history.title`, `t.common.days(3)`): one typed dictionary per language, split into
namespaces (`i18n/<lang>/<ns>.ts`), the Lithuanian and Russian typed against the English so
a missing key fails the typecheck. Counted phrases are functions using `plural`
(Intl.PluralRules: Lithuanian one / few / other, Russian one / few / many / other); a
sentence with a value in it is one function, never glued fragments. Never read `t` at
module level (a constant array of labels is evaluated once, in the language of the moment):
build it in the component or a function. Dates and amounts use `intlLocale()`;
`formatEuro`, `formatNumber` and `formatMonths` already do (`@ppe/i18n`). An amount field
shows cents with `euroInput` and reads them back with `parseEuro`; a locked document prints
€ with `formatDocumentEuro`, the same in every language. The app remounts when the language changes.
Not translated: data (names, codes, sizes, record numbers), server error messages, and the
employee-facing confirmation page, hand-over mode and the Items Given Record, which keep
their English / Russian as the manual defines. `src/i18n/i18n.test.ts` fails when a
Lithuanian or Russian text is missing, empty or left identical to the English
(`dictionaryProblems` from `@ppe/i18n/testing`). A package that draws words keeps a small
dictionary of its own (`localized({ en, lt, ru })`, read as `uiText().close` when
drawing), with the same test; a word moves to the package with the component that shows it.
Lithuanian and Russian labels are often longer than the English, so a button
in a narrow column wraps (`h-auto min-h-11 py-2 whitespace-normal`) rather than keep the
Button's one line; the e2e *Language* step fails when a visible button's text on Create
Order is wider than the button in Lithuanian.

## Colours

The apps' colours are tokens in `packages/ui/src/styles.css`, defined once for light and once for dark
(the media query and `.dark` share the same values). The screens use the neutral shadcn
palette. Gavort's navy is the `brand` tokens (`bg-brand` and its foreground for the
button, `text-brand-mark` for the logo and the app's name, white in dark mode), used only
by the sign-in page, which sets them on the page's own background, never a panel colour
of its own. WhatsApp's icon is WhatsApp green, `text-whatsapp` (its darker #1DAA61 in
light mode, its #25D366 in dark), on every button that copies or shares for WhatsApp. A
new colour gets a token in all three places, never a literal.
The logo is `@ppe/ui/components/gavort-logo`, traced from the brand book: it takes the text
colour: navy, and white in dark mode (the book's variation 3, without its navy background).
Keep the book's clear space around it, an eighth of its width. `GavortEmblem` is its emblem alone, the
app's mark in the app bar and on the confirmation page. The favicon (`public/favicon.svg`,
navy on a light tab, white on a dark one) and the home-screen icons (white on navy, in
`manifest.json` and `apple-touch-icon.png`) are the same emblem; `icons/build.sh` redraws
the PNGs with `rsvg-convert`.
The theme is the device's choice on Account (and ⌘K): Light or Dark pin `<html
data-theme>`, System leaves it to the media query. `@ppe/app-shell`'s `theme.ts` keeps it in
localStorage, and an inline script in each app's `index.html` applies it before the first
paint; keep the two in step, and the two apps' scripts byte for byte the same (CSP below). The `dark:` variant follows all three triggers.

## User guide

The Help screen (`/help`, `routes/help.tsx`) shows the user guide, which lives in
`src/help/{en,lt,ru}.ts` as typed data: sections, paragraphs, lists, shortcut tables and
screenshots, with `**names**` and `` `keys` `` marked up. A section or part carries
`roles` when only those roles can do it, and Help leaves it out for everyone else. It
carries `devices` where the screens differ: a phone (below 768px: the bar and More), a
tablet (the rail, up to 1279px) and a desktop (the sidebar, a keyboard and a mouse), so
keys, hover and "beside the list" are desktop words. Help reads the device from the
window's width, follows a resize, and shows that device's screenshots; the guide opens in
the user's language, and its switches change only the guide. Change the guide with the
screen it describes, in all three languages: `help.test.ts` fails when their sections,
parts, roles, devices or screenshots differ. `pnpm guide` in `web/e2e` retakes the
screenshots (`public/help-img/<lang>/<device>/`) from the demo data on each device and
writes `docs/guide` from the desktop guide, so never edit `docs/guide` by hand.

## Responsive layout

Mobile first: unprefixed classes are the phone layout, `sm:`/`md:`/`lg:` add to it.
The workwear app is the reference.

- **Screen width**: `<main>` has no width cap and the same gutter from a tablet up
  (`px-4`, `md:px-6`), in both apps, so a list grows with the window and stacks or
  scrolls only when the window itself is narrow. Never cap a list or table's width;
  cap what is read as text or filled in instead (a form's `Card md:max-w-xl`, a sheet,
  the Items Given Record's `max-w-4xl`). An element that bleeds to the screen's edge
  (Create Order's sticky bar) uses the same gutter as a negative margin. A table's cells
  are one line (`TableCell`'s `whitespace-nowrap`); give a cell of words (a name, a plan, a
  place, a date with its days) `whitespace-normal` so long real values wrap rather than
  scroll, as Company Assets' registers do. Numbers, badges and buttons stay one line.

- **Navigation** is one `<nav aria-label="Main">` that changes shape: a bottom tab bar on
  a phone, an icon rail from `md`, a labelled sidebar from `xl`. The rail stays up to `xl`
  so a landscape tablet (1024px) keeps room for tables; the sidebar's 15rem there would
  stack them. From `xl` the user can collapse the sidebar and expand it again (WARE-75).
  Collapsed, it is a 4rem column of icons alone, not the rail: no words under them, each
  item's name a tooltip beside it (`NavTip`, Base UI's portalled tooltip, so the scrolling
  nav does not clip it; the foot's items too), and a section with screens of its own
  (Company Assets) a link to its first screen with a flyout of its screens on hover or focus
  (`NavFlyout`, a preview card); the keyboard reaches those screens in the list under it,
  shown while one has focus. The app gives `NavNarrowContext` around its `<aside>`, so they
  show only then, and only from `xl`. The switch is **Collapse sidebar** / **Expand sidebar**, an icon button at the start of the page
  header, before the screen's title: `@ppe/ui`'s `SidebarSwitch`, which each app gives its screens
  through `SidebarSwitchContext` around `<main>`, drawn by `PageHeader` and by a record's
  `RecordHeader` on its own page, never beside a list; the Items Given Record and an asset's form
  have no header and so no switch), saved per user on the device and shared by both apps (`@ppe/app-shell`'s `nav-width`,
  `<html data-nav="narrow">`). So the navigation's classes use the `sidebar:`, `rail:` (the
  tablet's rail and the collapsed sidebar) and `narrow:` (the collapsed sidebar alone; its short
  labels `railLabel`, hidden) variants (`@ppe/ui` `styles.css`), never `xl:` and `md:max-xl:`; a screen's own layout
  keeps `xl:` and follows the window. The phone bar holds the first four sections and More, which opens a panel
  above it with the rest (Company Assets, Item Catalogue, Item Sets), Administration, the account and Sign out.
  Create Order is the raised New order button in the middle of that bar (Draft, with the
  line count, while a draft is saved); the bar reorders with `max-md:order-*`, so the markup
  keeps one order for the rail and sidebar. The rail and sidebar have a New order link of
  their own instead (`max-md:hidden`, the phone's button `md:hidden`), first, above
  Dashboard, current while Create Order is open; Orders also has its Create Order button,
  and ⌘K or G then O open it too. From
  `md` those links flow on in the rail (`md:contents`), never a second list. A section
  with screens of its own (`screens` on its tab: Company Assets' SIM Cards and Equipment,
  when the user may open both) lists them under it in the rail, as short centred links under its icon, and in the
  sidebar (`navSubList`, `navSubItem`) and the phone's More panel (`moreSubList`); the
  section's link opens the first and is `aria-current="true"` while one of them is the
  page, which is the link highlighted. The screens offer no switcher of their own. The
  sidebar alone groups Orders, Item Catalogue and Item Sets under **Workwear**
  (`workwearSections` in `app.tsx`), in Orders' place: the three are listed under it as
  `navSubItem`s (Orders with its count), and their own links are `xl:hidden`; the bar,
  More and the rail keep them as sections. The sidebar also lists People below Company
  Assets (`belowAssets`): an `xl`-only link there, its own link `xl:hidden`, so the focus
  order is the order on screen; the bar and the rail keep it after Orders. In the sidebar, Workwear and a section with
  screens are a `SidebarGroup`: its row is a button (`aria-expanded`, a chevron) that shows
  or hides the list and opens no screen, open at first and remembered per user on the
  device (`useOpenKey('nav.<id>')`); it is `aria-current="true"` while it is the current
  section, and highlighted so while closed, when it also shows its screens' count
  (Orders' waiting, under Workwear). An
  administrator, a manager or the employee role has six sections on a phone (their
  Dashboard first); the rail and sidebar show the same six, New order first. Whoever may
  open a screen in Administration also has its link, under More on a phone and at the foot
  of the rail and sidebar. Administration's navigation (`@ppe/ui/components/main-nav`
  styles, the same three shapes) holds the screens the user's permissions open; on a phone
  Roles & permissions, System, Usage and Settings (`inMore` in `app.tsx`) are under More, so
  its bar holds at most four (Overview, Users, Audit, Security) and More. Under More or at its foot is the way back to the staff app, Account
  and Sign out. Orders shows the number of orders waiting for
  confirmation. Links take their accessible name from their text (a visually hidden full
  label), never `aria-label`, which would also match label lookups such as a field named
  "Item Set".
- **Tables** that can run wider than a phone use `<Table stack>` (or `stack="grid"` for
  two cards to a row where they fit). Below 48rem *of the table's own width* each row
  becomes a card; give every `TableCell` a `label` for its column. A table whose columns
  need more than 48rem side by side (Orders, Item Catalogue) adds `stackBelow="lg"` to
  stack below 60rem instead; measure it beside the `md` rail. Restyle cards with the
  `stacked:` variant, a screen-only container query: never `max-md:`, which also matches
  an A4 print and would print the receipt as cards. The printed Items Given Record is
  the same from a phone, a tablet or a desktop: every style that differs by breakpoint
  (`sm:`, `md:`) has a `print:` value, the print root size is fixed in `index.css`, and the
  record keeps A4's printable width on paper. Never render a list twice (a table
  for desktop plus cards for phones). Lists people scan to find a record (Orders,
  People, Item Catalogue, Users) use `stack="list"`: stacked, they are one bordered list
  of short rows, a title line and a facts line (a stacked row may lay its cells out on a
  `stacked:grid` so a picture or avatar spans both lines, hiding the table-only cells with
  `stacked:hidden`). A row that opens a page carries no buttons while stacked; its actions
  live on that page. `TableGroupRow` heads a group of rows (Orders' months while sorted
  by date, the Catalogue's size groups while sorted by size group). Other lists (order
  lines) keep one compact card a row rather than `stack="grid"`: from 36rem of room
  (`stacked-wide:`, a tablet in portrait) a card's actions move beside its title and its
  facts share a line.
- **Orders** is the screen the code still calls History (`routes/history.tsx`, `t.history`,
  the route `history`): it was renamed for users only, so `t.orders` never sits beside
  `t.order`. Its address is `/orders`.
- **List and detail**: a row that has more to show opens it at its own address (Orders:
  `/orders/<id>`; People: `/people/<id>` (WARE-83; the old `/employees` addresses still open it); SIM Cards and Equipment: `/assets/sim-cards/<id>`,
  `/assets/equipment/<id>`; Item Catalogue: `/catalogue/<id>`; Administration's Audit log and
  System's Errors). From `lg` the detail sits beside the list; below it, it replaces the
  list, which keeps its filters and page behind it. Build it with `ListDetail`, `DetailPane`,
  `PaneBar`, `useListKeys` and `useCloseFilteredOut` (`@ppe/ui`: a filter, search or tab that
  leaves the open record out of the list closes it; ui-ux-guidelines.md §2 "When the list
  changes"), and `useMarkedRow` for the row's mark, which stays on a record just closed
  ("Closing a record"). A record's Add or Edit form saved from the list opens the saved record with
  the list's own open helper, and remounts or refreshes the pane when it was open already (WARE-56,
  "The list and its open record"). Give the record's `RecordHeader` its `nav`
  (back to the list, Close): its first row sticks in the pane and on a phone, and holds the
  way out once the record is loaded (`PaneBar` then hides; `styles.css`). The record's
  parts are siblings in its `<article>`, so the row sticks the length of the record: never
  wrap `RecordHeader` in a box of its own. The list and an open record are one element in
  `app.tsx`, so the list keeps its state when a record opens. A record that also has a page
  (an asset, an employee: `docs/ux/employee-page.md`) is opened beside its list only from that
  list; every other link opens its page, naming where it was in the route's `from` (kept with
  the history entry by the router's `fromOf`, read back with `cameFrom`), and the page's way back
  goes there. The list's names link to the page (`linkOpening`: a new tab gets the page, a click
  the pane). One component, a `place` prop, both places. The row's actions live in the
  detail, not in an Actions column. A record's actions are data: one function per record kind
  returns its `RecordAction[]` (`lib/order-actions.ts`, `asset-actions.ts`,
  `employee-actions.ts`), which `RecordHeader`'s `actions` draws as its action bar (the main
  action with its words, icon tools from `actionIcons`, ⋯), never free buttons in the row or
  the body (docs/ux/record-actions.md). A new icon meaning goes into `actionIcons` first; a
  main action over 24 characters needs `short` words (`record-actions-budget.test.ts`). Beside a detail the list drops to the columns that
  find the next record (Orders: no Usage time, no time of day, the wait as the status;
  SIM Cards: Numbers, Employee, Status, Location; Equipment: Inventory No., Item, Held By;
  Item Catalogue: Item, Price, Status)
  and stacks only under 30rem (`stackBelow="sm"`), so from about 1200px it stays one line
  a row; J / K step through it and Escape closes the detail.
- **Sorting**: sortable columns use `SortableHead` (`components/sortable.tsx`, `aria-sort`
  on the header) and the same state in a `SortMenu` (Sort ▾) passed as the Table's
  `sortControl`, which shows only while the table is stacked and its header hidden. Give
  each `SortColumn` a `kind` (`text`, `date`, `number`, `duration`, `size`) so the order is
  said in words ("Date, newest first"); a column without one (a status) shows its name
  alone. A long list's table takes `stickyHead` (its heads stay under the stuck page
  header); it must then never scroll sideways: stack it. A filter bar does not stick, but
  the Audit log's (`StickyFilters`, Option C of docs/ux/screen-header-toolbar.md): a direct
  child of an `@container` wrapping the list, it sticks in one row from 56rem of that
  container and sets `--filter-bar` while it does; give no other list one without a reason
  as strong (a long log filtered deep in it).
  Lists loaded whole sort with `sortRows` (`lib/sort.ts`: empty values last, sizes by
  their line's size group via `sizeRank`, never by whether a size looks numeric); a paged
  list (Orders) sends `sort`/`dir` to the API.
- **Density**: Comfortable (the default) or Compact, a user's choice on Account and in
  ⌘K, saved per user on the device (`@ppe/app-shell`'s `density.ts`, `<html data-density>`). Style it
  with the `compact:` variant, which needs a screen with a fine pointer: Compact never
  shrinks a touch target or the printed record. `Table` already gives unstacked rows 32px
  and their buttons and ⋯ 28px (WCAG 2.5.8's 24px minimum); a stacked table keeps its
  own spacing, so `compact:` is declared before `stacked:` in `index.css`.
- **Collapsible sections** on a record page are `DisclosureSection` (`@ppe/ui`; Changes is
  `RecordChanges`): closed at first, a count beside the title, the explanation its
  `description`, drawn as an ⓘ that a tap opens too (`InfoTip`), an action such as Give
  beside it. How panes, sections, help and status badges are designed:
  [docs/ux/ui-ux-guidelines.md](../docs/ux/ui-ux-guidelines.md). Pass `rememberAs={useOpenKey('<page>.<section>')}`
  (`lib/open-sections.ts`) so it stays as the user left it on this device, per kind of
  section, not per record (`workwear.open.<user>.<page>.<section>`, `lib/remembered-open.ts`).
- **Actions ▾** (WARE-66): a record with many actions (so far the employee) passes `grouped`
  words to `RecordHeader`/`ActionBar`, and a `group` on each action. Every action but the main one is
  then listed under Actions ▾ by area, with a search box, in place of ⋯. Other records keep ⋯.
  An action listed there must do what its name says; one done on another record's page is that
  record's **Open …**.
- **Tabs on a record's page** are `@ppe/ui`'s `Tabs`, `TabList`, `Tab`, `TabPanel` (Base UI: a
  tablist, arrows, Home and End; only the open panel mounted), so far only on the employee's
  page (WARE-65). The tab is in the address and each choice a history entry; `TabList sticky`
  sticks under the record header. Inside a tab, wrap the parts in `OpenSections`: its
  `DisclosureSection`s show open, their headings plain words. A list's status filter is
  `Segmented`, not tabs. Show a tab only when the viewer may see something in it (`session.can`).
- **Dates in lists** are relative (`RelativeDate`: "Today 14:03", "3 days ago", "in 5
  days", then the date), in the organisation timezone, with the exact time in the
  `title`. Records, receipts and the order pane keep absolute dates.
- **One date form per language** (`@ppe/ui/lib/dates`): 2026-10-15 in English, 2026.10.15
  in Lithuanian, 15.10.2026 in Russian. Show a date with `formatDay` (a YYYY-MM-DD day),
  `formatDate` / `formatDateTime` (a timestamp, in the organisation timezone), never
  `toLocaleDateString` or a sliced string; compare and send `isoDay`. Only a day and month
  in a compact row ("24 Sept", `formatShortDate`, `RelativeDate`) and month headings are
  written out. The confirmation page keeps its own English / Russian dates.
- **Printed documents** (the Items Given Record, the assignment form and its PDF, drawn by
  `internal/formpdf`) write every date one way in all languages: "2026 10 15", with the
  time "2026 10 15 14:03" (`printDay`, `printDateTime`; Go `formpdf.Day`). File names keep
  YYYY-MM-DD.
- **Two selects.** Forms use the native `Select` (`components/field.tsx`): the platform's own
  picker, one-handed on a phone. A register's filters (SIM Cards' and Equipment's, beside
  their search on one line) use shadcn's `Select` (`components/select.tsx`, Base UI), set to
  look like Orders' Date filter (`period-filter.tsx`): its list opens over the field, as
  wide and in its place, its head the field's row (which closes it), the choice ticked on
  the left. A choice among a few views (Dashboards, Help's guide language and device, a
  list's sort) is a `MenuButton` instead.
- **Date fields** are `DateInput` (`@ppe/ui/components/date-input`), never `<input
  type="date">`, whose form follows the browser, not the app. It takes the language's form
  (separators added as the parts are typed, so a phone needs only its number pad; typed
  into an empty field it starts in the current year, which can be typed over; a date
  pasted in another order is read), has a calendar button, and passes on YYYY-MM-DD, or ''
  with a problem when it is left with something that is not a real day: show that problem
  as the field's error, and filter or save nothing with it. A range checks From after To
  itself. Its calendar button opens shadcn's Calendar (`components/calendar.tsx`, React
  DayPicker) in a `Popover` (`components/popover.tsx`, Base UI): month and weekday names in
  the language, Monday first, month and year lists, days outside `min`/`max` not offered.
  It is loaded on first use (`date-calendar.tsx`, its own chunk). Inside a `FormSheet` the
  popover is portalled into the sheet's `<dialog>` (outside a modal dialog is inert), and
  Escape in it closes the calendar only. Label it with `htmlFor` or `Field`, never a wrapping `<label>`: the calendar
  button inside would join the field's name.
- **Tooltips** (`components/tooltip.tsx`, Base UI) explain on hover and keyboard focus,
  never on touch, so they only add to what the screen says. Base UI leaves the tooltip out
  of the accessibility tree: the trigger names the same words with `aria-describedby`.
  `HelpTooltip` does both, set as a small card (a heading, a sentence, a note below a rule),
  not a dark label: use it, as `Kpi`'s `help` and SIM Cards' tabs do.
- **Long press**: where a control acts on a click and also has words to show on touch (a tag's
  description on Edit Qualifications…), a long press of 500 ms shows them without acting
  (`@ppe/ui/lib/long-press`'s `useLongPress`: spread its handlers, start onClick with
  `takeClick()`), the control `select-none [-webkit-touch-callout:none]`. It is never the only
  way: the same words have an ⓘ button beside the control, and a `HelpTooltip` on hover.
- **Record previews**: a record number that links away from a list is a `RecordPreview`,
  which shows the order's status, lines and total on hover or focus and stays a link;
  a tap on a touch screen follows it. Not where the row already opens the order beside
  the list (Orders with an order open).
- **Touch targets** are at least 44px. `Button` sizes `sm` and `icon-sm` grow to 44px on
  touch screens (`pointer-coarse:`); controls are `h-11`.
- **Screen header**: every screen starts with one `PageHeader`, a direct child of the
  screen's own element (a box around it ends its sticking): a row that sticks at the top
  (`--page-header`; `--header-offset` for what sticks below it, `--list-offset` below a
  stuck filter bar too, for column heads and `scroll-padding-top`) and
  covers the phone's bar with the app's name. Pass its controls by slot (`filters`,
  `refresh`, `secondary`, `menu`, `primary`, `more`, `moreAsk`), never as free buttons: it
  draws them in the toolbar's order and moves a `secondary` with `showFrom` into the
  screen's ⋯ below that width. A long primary gets `short: t.common.add` for a phone; a
  phone's Create Order is the tab bar's (`hiddenBelow: 'md'`). Rules in
  [docs/ui-language.md](../docs/ui-language.md) (Page header, Toolbar, Menu button) and
  [docs/ux/screen-header-toolbar.md](../docs/ux/screen-header-toolbar.md).
- **Primary actions** on long screens sit in a sticky bar above `var(--bottom-nav)`, the
  phone tab bar's height (0 from `md`). An action that cannot be undone (Mark as Ordered)
  opens a review of what it will store, confirmed there. Where a screen has room for it,
  the bar can become a sticky panel beside the content, chosen by container width: Create
  Order's summary uses `composer-wide:` (container `order`, 60rem and up).
- **Keyboard**: shortcuts live in `lib/shortcuts.ts` and never fire while typing in a
  field (⌘K / Ctrl+K excepted) or while a dialog is open. A screen's main search field
  carries `data-shortcut="search"` so `/` reaches it. Every shortcut has a visible way to do
  the same with a pointer; the ⌘K palette also opens from Search in the sidebar and More.
- **Row actions**: one visible everyday action per row or card at most (Edit Sizes,
  Edit), the rest in a ⋯ menu (`RowActions` from the record's action model where it has
  one, `docs/ux/record-actions.md`; else `MoreActions`), destructive ones last and asking first
  (Delete, Deactivate, and Reset password on Users; Delete order in Orders' order pane,
  for the manager role only). A record with its own page (an
  employee, a catalogue item) has the same ⋯ on that page, the only place a phone reaches it. The ⋯ button is always shown, never revealed on hover: touch
  screens have no hover.
- **Empty states** give the next step in words and never repeat the header action as a
  second button with the same name.
- **Safe areas**: the viewport is `viewport-fit=cover`; bars pad with
  `env(safe-area-inset-*)`.
- **On-screen keyboard**: it never covers a sheet's field or actions (Apple's Human Interface
  Guidelines, Keyboards). `FormSheet` follows it (`@ppe/ui/lib/keyboard`'s `useKeyboard`, from
  `window.visualViewport`, the same on an iPhone and on Android): while one is up the sheet slides
  up above it by its height, shrinks to the height left when it does not fit (its body then
  scrolls), and brings the focused field into view. A screen of its own with fields at the bottom
  uses `useKeyboard` the same way; never a fixed bar that the keyboard would hide.

## Sign-in and password forms

Password managers (iCloud Keychain, Google Password Manager, 1Password, Bitwarden) must be
able to fill and save every credential form:

- Every credential field has a stable `name` and the right `autocomplete` token: sign-in
  `name="email"` / `autocomplete="username"` and `name="password"` /
  `autocomplete="current-password"`; a new password `autocomplete="new-password"`.
- A form that changes the signed-in user's password carries a hidden
  `autocomplete="username"` field with their email, so the manager updates that account.
- Sign in reads its values from the form on submit, not from React state, and its button
  is never disabled for empty fields: autofill does not always fire the events React
  listens for. Empty fields get a message instead.
- `/.well-known/change-password` redirects to `/account` (`deploy/Caddyfile`), where
  password managers send people to change a saved password.
- A second factor (A12-5b) follows the password in the same Sign in (`sign-in.tsx`): login answers
  `next` (`totp` or `enroll_totp`) and the screen asks for the authenticator code, or sets the app up
  (the QR code, the key, a code, then the recovery codes shown once). The code field is
  `autocomplete="one-time-code"`, numeric; the QR code is the server's SVG shown as an
  `<img src="data:image/svg+xml,…">`, never as markup.

## Sign-in state

The sign-in is one HttpOnly cookie the server sets, the session cookie
(`docs/specs/session-service.md`; a refresh cookie from before A11-3a is only cleared); the
apps hold no token (`@ppe/app-shell`:
`api.tsx`, `session.ts`), and all of them share the sign-in (Layout above):

- Never store a token in localStorage, sessionStorage, IndexedDB or a readable cookie: an
  injected script could take it. The e2e step *the sign-in survives a reload…* checks.
- The app starts on "Checking your sign-in…" while `GET /auth/session` answers; render
  nothing that needs a session before `status` is `ready`.
- Calls go through `client`, which sends the CSRF header the API requires of a cookie's
  writes (`X-Requested-With`): never call the API with a bare `fetch`. A 401 reads the
  sign-in again once and repeats the call, and a 403
  `recent sign-in required` opens Confirm your password (`@ppe/app-shell`'s `ConfirmPassword`)
  and repeats it. For someone with a second factor (the session's `secondFactor`, or a password
  refused with `auth.step_up_required`) it is **Confirm it’s you** and asks for the authenticator
  code or a recovery code (`client.reauthenticateWithCode`). Screens need no handling of their own; `errorText` words the cancelled case.
- Charts are `@ppe/ui/components/charts` (`BarChart`, `Sparkline`, `HeatStrip`, `BarList`): plain
  elements and SVG, drawn `aria-hidden`, with the figures in a visually hidden table or an
  `aria-label`. No chart library.
- Show errors through `errorText` (or `ErrorState`, which uses it): a 5xx becomes the user's
  language's "The server could not do this…" with its reference, never the API's raw words.
- A load's states are `<Loaded load={…} emptyState={…}>{(data) => …}</Loaded>` (error with
  Retry, a `ListSkeleton`, empty, content); several loads a screen needs together are
  `combineLoads(a, b)`. A list that loads again (a filter, a page, Refresh) stays on screen
  with `<Table busy={load.loading}>`. A log read a page at a time is `useCursorPages(fetch,
  deps)` with `<OlderButton pages label>`, never its own older-pages state. An action (Delete, Deactivate, Change Status) runs through
  `useAction().run(fn, { confirm, mapError })`, which asks first, clears the last error and
  keeps the new one for `<ActionError error={action.error} />`; never a try/catch with an
  error state of its own.
- Uncaught errors and unhandled rejections are reported to System's error list by
  `@ppe/app-shell` while someone is signed in; an app adds nothing. Catch an error only to
  handle it, never to hide it from that report.
- The Vite proxy keeps the browser's `Host` header (`changeOrigin: false`): the sign-in
  routes check `Origin` against it.

## Home-screen app

Added to a phone's home screen, the apps open as one app of their own, without the browser's
bars: the staff app's `public/manifest.json` (`display: standalone`, `id` and `scope` `/`, so
Administration and App Launcher open inside it too), linked from the
staff app's, Administration's and App Launcher's `index.html`, which also carry iOS's
`apple-mobile-web-app-*` tags (title Workwear, the default status bar). `@ppe/app-shell`'s
`home-screen.ts` holds the rest, started by `ApiProvider`:

- The manifest is one per language (`manifest.json` English, `manifest.lt.json`,
  `manifest.ru.json`), and the page links the user's (`localizeManifest`), so the app is
  installed named in it. Each has the icon's shortcuts (a long press on Android): New order,
  Orders, People, Apps, which every user may open (`startRoute` sends anyone else to their
  start screen). `src/manifest.test.ts` keeps the three alike and their words the app's.
- **Install app** on Account (`InstallApp`) keeps the browser's own Install prompt
  (`beforeinstallprompt`, Chrome and Edge) for its button, says on an iPhone or iPad to tap
  Share, then Add to Home Screen, and says when the app runs from the home screen; a browser
  that can do neither shows no card.
- The **offline screen**: a production build registers `public/sw.js` (scope `/`), which
  caches only `offline.html` and its files and stands it in for a page load that fails (no
  network, the server down), its files too (network first: Caddy sends them no-cache, so the
  browser's own cache cannot); `offline.js` words it with the shell's Offline gate's words in
  the device's language and theme. Every other request goes straight to the network (Chrome's
  static routing, else a fetch handler that lets it through): nothing of the apps is cached,
  so a deploy is never hidden. The cache is named after the offline files' hash, which
  `src/offline.test.tsx` checks, so changing them changes `sw.js`. e2e's main context blocks
  service workers (`page.route` must see every request); the step *offline: …* runs one,
  behind Caddy only.

- There is no browser Back, address bar or reload. Every screen that is not one of the tab
  bar's has its own way back (`back(fallback)` in the staff app); never rely on the
  browser's Back alone.
- `@ppe/app-shell`'s `AppUpdateNotice`, mounted once in each app's `main.tsx`, offers Reload
  when a newer build is deployed (`app-update.ts`: the deployed `index.html` names another
  hashed entry script; checked every 30 minutes while shown and each time the app is shown
  again) and reloads once when a lazily loaded file of the old build is gone
  (`vite:preloadError`). It never reloads unasked otherwise: a form being filled in would be
  lost. A new app on the origin mounts it too (`aboveNav={false}` without a tab bar).
- The tab bars take no text selection or link preview on a long press
  (`select-none [-webkit-touch-callout:none]`, below md).
- On iOS a home-screen app has its own cookies: it asks to sign in once, apart from Safari.
- A published app is on another origin (`API_APPS_URL`), outside the manifest's scope, so from
  the home-screen app its tile opens in the browser's sheet over it (iOS: Done and the
  address on top). The sheet keeps the home-screen app's cookies, so the hand-over signs it in
  without the password, and its Apps link closes the sheet and opens App Launcher in the
  home-screen app again (tried on the iOS Simulator, A15-4). Nothing in the apps handles this.
- No inline script or style on the offline screen either: the Content-Security-Policy allows neither.

## Content-Security-Policy

Caddy sends a Content-Security-Policy (`deploy/Caddyfile`): scripts, styles, fonts,
images and requests come from the app's own origin only. So:

- No script, stylesheet, font or image from another host, and no `eval` or `new Function`.
  Self-host what you need, as the Geist font is.
- The only inline script is the theme in `index.html`, allowed by its hash, and it is the
  same in every app so one hash allows them all. Changing it, whitespace included, changes the
  hash: each app's `src/csp.test.ts` fails and names the new value to put in the
  Caddyfile; Administration's also fails when its script differs from the staff app's.
  Do not add another inline script.
- React's `style` props are fine (they go through the DOM, which `style-src` does not
  restrict); a `<style>` element or a `style` attribute written as HTML is not.
  Base UI renders `<style>` elements of its own (Select, ScrollArea): wrap such a part in
  `CSPProvider disableStyleElements` and put its rule in `@ppe/ui`'s `styles.css`, as
  `components/select.tsx` does (`select.test.tsx` checks it).
- Links to other sites (WhatsApp) are navigation and are not affected.
- A frame may show only the app's own origin or a `blob:` URL the page made (`frame-src
  'self' blob:`): the PDF preview (`PdfPreview`) shows a PDF the API sent that way. Never
  frame another host. `object-src 'none'` stays: the browser's PDF viewer in a frame needs
  no `<object>` or `<embed>`. `frame-ancestors` is `'self'`, not `'none'`: the `blob:`
  frame inherits the page's policy and Safari applies its `frame-ancestors` to it, so
  `'none'` left the preview blank in Safari (Chrome ignores it). Other sites still may not
  frame the app.
- **Published apps get their policy by profile**, from the API on the apps origin (A15-3c,
  `cmd/api/apps-origin.go` `appsPolicies`: the foundation's `launcherhttp.DefaultPolicies` with
  the theme script's hash): `standard` (its own files, the API's origin to call and load
  pictures from, no framing, no forms posted, no camera) or `device` (the manifest's profile,
  Scan SIMs, ADR 0005), which adds `'wasm-unsafe-eval'` in `script-src` (its readers are
  WebAssembly; still no `eval`), `worker-src 'self' blob:`, `media-src 'self' blob:` and
  `Permissions-Policy: camera=(self)`. Caddy sets none on that site (two would both be
  enforced). Each app's `csp.test.ts` checks its inline scripts are the staff app's and hash to
  `themeScript`; Go's `TestAppsPoliciesAllowTheTheme` the same from the API's side. The staff
  origin's policy is the first and only one in `deploy/Caddyfile`, which the staff and
  Administration `csp.test.ts` read. Its readers' files
  (WebAssembly, the worker, the cores and the English data) are its own build's, under
  `<filesBase>readers/` (`@ppe/sim-scan/reader-files`, on `@ppe/scan-kit`'s plugin), never from a CDN.
- The e2e suite fails on any violation when run behind Caddy (`E2E_WEB_SERVER=caddy`, as CI does).

