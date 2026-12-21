import { execFileSync } from 'node:child_process'
import { mkdtemp, readFile, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { type Browser, type BrowserContext, type Download, type Page, chromium, devices as deviceProfiles, expect, test } from '@playwright/test'
import pg from 'pg'

import { signInWith } from '../second-factor.ts'
import { admin, apiEnv, appsURL, caddyMode, dbDSN, giveRoleSQL, openAIPort, publishBuild, repoRoot, runsApp, takeRoleSQL, webURL } from '../env.ts'
import { unzipStored } from '../../packages/ui/src/lib/table-export.ts'
import { mrzOf, specimenDocuments } from '../fixtures/documents/specimens.ts'

// One ordered story, run in sequence: each step builds on the data the
// previous one created. It covers the manual's §7 validation rows and every
// status transition through the real UI, API and database.
test.describe.configure({ mode: 'serial' })

let page: Page
let recordNumber = ''
/** The second order, signed on paper after the price change. */
let paperRecord = ''
let confirmationURL = ''
/** What the browser refused under the Content-Security-Policy, in any tab of the run's context (Caddy sends it; Vite does not). */
/** Whether ordered orders show Hand over now: in step with HAND_OVER_NOW in the app's lib/history.ts. */
const HAND_OVER_NOW = false

const cspViolations: string[] = []

test.beforeAll(async ({ browser }) => {
  // Its own context, so a step can open a second tab in it (a tab closed and reopened shares localStorage).
  // No service worker (behind Caddy the build registers the offline screen's): page.route must see every request.
  const context = await browser.newContext({ baseURL: webURL, serviceWorkers: 'block' })
  context.on('console', (msg) => {
    if (/Content Security Policy/i.test(msg.text())) cspViolations.push(`${msg.location().url}: ${msg.text()}`)
  })
  page = await context.newPage()
  // Print Record opens the print dialog; record the call instead.
  await page.addInitScript(() => {
    window.print = () => {
      ;(window as unknown as { __printed: number }).__printed = ((window as unknown as { __printed?: number }).__printed ?? 0) + 1
    }
  })
})

test.afterAll(async () => {
  await page.context().close()
})

/** Administration's sections: the staff app links there, and it links back. */
const administrationTabs = ['Overview', 'Users', 'Roles & permissions', 'Audit log', 'Security', 'System', 'Usage', 'Settings', 'Mail Templates', 'Suppliers', 'Companies', 'Manage apps', 'Qualifications topology']

/** Follows a link at the foot of the rail or sidebar, or under More on a phone, to the other app. */
async function switchApp(linkName: string) {
  // In the navigation, not the screen: Manage apps lists a tile of the same name.
  const link = page.locator('nav, aside').getByRole('link', { name: linkName, exact: true }).filter({ visible: true })
  if ((await link.count()) === 0) await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'More' }).click()
  await link.first().click()
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
}

/**
 * Opens a section from the Main navigation; on a phone the fifth and later are
 * under More. Users, Settings and System are in Administration, reached by
 * its link and left by Workwear & Equipment, as people do.
 */
/** Opens a collapsible section unless it is open already: sections are remembered as they were left. */
async function openSection(name: RegExp) {
  const toggle = page.getByRole('button', { name })
  await expect(toggle).toBeVisible()
  if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
}

async function openTab(name: string) {
  const inAdministration = new URL(page.url()).pathname.startsWith('/admin/')
  if (administrationTabs.includes(name) && !inAdministration) await switchApp('Administration')
  if (!administrationTabs.includes(name) && inAdministration) await switchApp('Workwear & Equipment')
  const nav = page.getByRole('navigation', { name: 'Main' })
  const link = nav.getByRole('link', { name })
  // The rail and sidebar's Create Order is their New order link.
  if (name === 'Create Order' && !(await link.isVisible())) {
    await nav.getByRole('link', { name: 'New order' }).click()
    return
  }
  // In the sidebar a section with screens of its own shows or hides them: open it, then its first screen.
  const group = nav.getByRole('button', { name, exact: true })
  if (!(await link.isVisible()) && (await group.isVisible())) {
    if ((await group.getAttribute('aria-expanded')) === 'false') await group.click()
    await nav.locator(`[id="${await group.getAttribute('aria-controls')}"]`).getByRole('link').first().click()
    return
  }
  if (!(await link.isVisible())) await nav.getByRole('button', { name: 'More' }).click()
  await link.click()
}

/** Create Order's Clear order…: it empties the work and asks first, so it is under the screen's ⋯. */
async function clearOrder() {
  await page.getByRole('button', { name: 'More actions for Create Order' }).click()
  await page.getByRole('menuitem', { name: 'Clear order…' }).click()
}

/** Add Item is a search: type part of the name, then choose the item. */
async function addItem(search: string, name: RegExp) {
  await page.getByRole('combobox', { name: 'Add Item' }).fill(search)
  await page.getByRole('option', { name }).click()
}

/** Opens an order from the Orders list; its detail and actions show beside the list (or instead of it on a phone). */
async function openOrder(record: string) {
  await page.getByRole('link', { name: record, exact: true }).click()
  return page.getByRole('complementary', { name: 'Order' })
}

/** Create Order's way on to the review: "Review · 3 lines · €…" in the bar, or "Review and mark as ordered" in the panel. */
function reviewButton() {
  return page.getByRole('button', { name: /^Review/ })
}

/** Mark as Ordered asks for a review first; confirm it there. Every new order gets its confirmation link. */
async function markAsOrdered() {
  await reviewButton().click()
  const review = page.getByRole('dialog', { name: 'Review order' })
  await review.getByRole('button', { name: 'Mark as Ordered' }).click()
}

/** Adds an item; its picture, guessed from its name, must bring the size group named. */
async function addCatalogueItem(item: { name: string; details: string; group: 'Clothing' | 'Shoes' | 'No size'; price?: string; months?: string; rank: string }) {
  await page.getByRole('button', { name: 'Add Item' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Item name').fill(item.name)
  await dialog.getByLabel('Manufacturer / model').fill(item.details)
  await expect(dialog.getByText(`Size group: ${item.group}, set by the picture.`)).toBeVisible()
  if (item.price) await dialog.getByLabel('Price (€)', { exact: true }).fill(item.price)
  if (item.months) await dialog.getByLabel('Service period (months)').fill(item.months)
  await dialog.getByLabel('Display order').fill(item.rank)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row', { name: new RegExp(item.name) })).toBeVisible()
  // The item just added opens beside the list, its row marked (WARE-56).
  await expect(page).toHaveURL(/\/catalogue\/[^/]+$/)
  await expect(page.getByRole('complementary', { name: 'Item' })).toContainText(item.name)
  await expect(page.getByRole('row', { name: new RegExp(item.name) })).toHaveAttribute('aria-current', 'true')
}

test('sign in', async () => {
  await page.goto('/')
  // Gavort's logo from the brand book, navy on the page's own background (one drawn at a time: with its tagline from lg).
  const logo = page.getByRole('img', { name: 'GAVORT' })
  await expect(logo).toBeVisible()
  expect(await logo.evaluate((e) => getComputedStyle(e).fill)).not.toMatch(/^url/)
  // Its emblem is the tab's icon and the home-screen icon: every one the page and its manifest name is served.
  const icons = await page.locator('link[rel=icon], link[rel=apple-touch-icon]').evaluateAll((links) => links.map((l) => (l as HTMLLinkElement).href))
  const manifest = (await (await page.request.get('/manifest.json')).json()) as { icons: { src: string }[]; display: string; scope: string }
  expect(icons).toHaveLength(3)
  // Added to a home screen it opens as an app of its own, every app on the origin inside it.
  expect(manifest).toMatchObject({ display: 'standalone', scope: '/' })
  expect(await page.locator('link[rel=manifest]').getAttribute('href')).toBe('/manifest.json')
  expect(manifest.icons.length).toBeGreaterThan(0)
  for (const src of [...icons, ...manifest.icons.map((i) => i.src)]) {
    const icon = await page.request.get(src)
    expect(icon.ok(), src).toBe(true)
    expect(icon.headers()['content-type'], src).toMatch(/^image\//)
  }
  // Password managers find the account by the fields' names and autocomplete tokens.
  const email = page.getByLabel('Email')
  const password = page.getByLabel(/^Password/)
  await expect(email).toHaveAttribute('name', 'email')
  await expect(email).toHaveAttribute('autocomplete', 'username')
  await expect(password).toHaveAttribute('name', 'password')
  await expect(password).toHaveAttribute('autocomplete', 'current-password')
  // Keep me signed in starts ticked (staff devices are mostly their own).
  await expect(page.getByRole('checkbox', { name: /^Keep me signed in/ })).toBeChecked()
  // Sign in is never disabled, since autofill may not tell the page: it says what is missing.
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('Enter your email and password.')).toBeVisible()
  // Behind Caddy, a password manager's "change password" link lands on Account.
  if (process.env['E2E_WEB_SERVER'] === 'caddy') {
    const res = await page.request.get('/.well-known/change-password', { maxRedirects: 0 })
    expect(res.status()).toBe(302)
    expect(res.headers()['location']).toBe('/account')
  }
  await email.fill(admin.email)
  await password.fill(admin.password)
  // Show password checks what was typed, and hides it again.
  const show = page.getByRole('button', { name: 'Show password' })
  await expect(password).toHaveAttribute('type', 'password')
  await show.click()
  await expect(password).toHaveAttribute('type', 'text')
  await expect(password).toHaveValue(admin.password)
  await expect(page.getByRole('button', { name: 'Hide password' })).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Hide password' }).click()
  await expect(password).toHaveAttribute('type', 'password')
  await show.click()
  await signInWith(page, admin.email, { wrongCodeFirst: true })
  // An administrator has several apps, so signing in lands on App Launcher (ADR 0006); Workwear's tile opens it.
  await throughLauncher(page)
  // An administrator starts on the Dashboard; an empty database still gives a whole one.
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await expect(page.getByText('Nothing needs you: every order is confirmed and nothing is due.')).toBeVisible()
})

/** The refresh cookie the API set in context, if any. */
async function refreshCookie(context: BrowserContext) {
  return (await context.cookies()).find((c) => c.name === 'ppe_refresh')
}

/** The session cookie the API set in context, if any (ppe_session over e2e's http; __Host-ppe_session over https). */
async function sessionCookie(context: BrowserContext) {
  return (await context.cookies()).find((c) => c.name === 'ppe_session')
}

test('the sign-in survives a reload and a new tab, kept in cookies no script can read', async () => {
  // No refresh cookie since A12-4b: the session cookie alone, which signs every request in (A11-3);
  // HttpOnly, neither sent from another site's page; with Keep me signed in, for 30 days.
  expect(await refreshCookie(page.context())).toBeUndefined()
  const session = await sessionCookie(page.context())
  expect(session).toMatchObject({ httpOnly: true, sameSite: 'Strict', path: '/' })
  expect(session!.expires * 1000).toBeGreaterThan(Date.now() + 29 * 24 * 60 * 60_000)
  // No token in the page's reach: not in document.cookie, not in storage.
  expect(await page.evaluate(() => document.cookie)).toBe('')
  expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))).not.toMatch(/eyJ/)
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  const tab = await page.context().newPage()
  await tab.goto('/')
  await expect(tab.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await tab.close()
})

test('Backups: an administrator sees whether the database is backed up', async () => {
  // The test database has no backup service, so System's Backups tab and the Dashboard say so.
  await openTab('System')
  await page.getByRole('navigation', { name: 'System sections' }).getByRole('link', { name: 'Backups' }).click()
  await expect(page).toHaveURL(/\/admin\/system\/backups$/)
  await expect(page.getByRole('main').getByRole('status')).toContainText('The backup service has not reported')
  await expect(page.getByText('No backups yet.')).toBeVisible()
  await openTab('Dashboard')
  const card = page.getByRole('region', { name: 'Backups' })
  await expect(card).toContainText('The backup service has not reported')
  // The card opens Backups in Administration.
  await card.getByRole('link').click()
  await expect(page.getByRole('heading', { name: 'System', exact: true })).toBeVisible()
  await expect(page).toHaveURL(/\/admin\/system\/backups$/)
  await expect(page.getByText('No backups yet.')).toBeVisible()
})

test('Administration shares the sign-in: signed in there at once, and Sign out there signs the staff app out', async ({ browser }) => {
  const staff = await signInElsewhere(browser, admin.email, admin.password)
  await throughLauncher(staff)
  await expect(staff.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  // Its screens open signed in at once.
  await staff.goto(webURL + '/admin/users')
  await expect(staff).toHaveURL(/\/admin\/users$/)
  await expect(staff.getByRole('heading', { name: 'Users' })).toBeVisible()
  const nav = staff.getByRole('navigation', { name: 'Main' })
  await expect(nav.getByRole('link', { name: 'Users' })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Dashboard' })).toHaveCount(0)
  // Another tab of the staff app, then Sign out in Administration: both are signed out.
  const tab = await staff.context().newPage()
  await tab.goto(webURL + '/')
  await expect(tab.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await staff.getByRole('button', { name: 'Sign out' }).filter({ visible: true }).click()
  await expect(staff.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(tab.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await staff.context().close()
})

test('App Launcher: the apps of the roles as tiles, pinned on this device, and an Apps entry in every app', async () => {
  await page.goto('/apps/')
  const main = page.getByRole('main')
  await expect(page.getByRole('searchbox', { name: 'Search apps and screens' })).toBeVisible()
  // Workwear, opened on signing in, is a recent app too.
  await expect(page.getByRole('heading', { name: 'Recent' })).toBeVisible()
  // An administrator's apps and shortcuts, in groups; Equipment is for Equipment Assignments alone.
  for (const name of ['Workwear & Equipment', 'Create Order', 'SIM Cards', 'Administration']) await expect(main.getByRole('link', { name, exact: true }).last()).toBeVisible()
  // A published app opens on its own origin (A15-3c).
  // The badge is read apart from the name, after a hidden comma (the foundation's screen; Chrome's name has a
  // space before it, as the comma is positioned apart).
  await expect(main.getByRole('link', { name: 'Scan SIMs , Pilot', exact: true })).toHaveAttribute('href', `${appsURL}/sim-scan/`)
  await expect(main.getByRole('link', { name: 'Equipment', exact: true })).toHaveCount(0)
  // PPE Crew is another site, with its own sign-in: it opens in a new tab.
  await expect(main.getByRole('link', { name: 'PPE Crew , Pilot', exact: true })).toHaveAttribute('target', '_blank')
  await expect(page.getByRole('heading', { name: 'People & Crew' })).toBeVisible()

  // Typing narrows the tiles; Enter opens the first.
  await page.getByRole('searchbox', { name: 'Search apps and screens' }).fill('sim')
  await expect(main.getByRole('listitem')).toHaveCount(2)
  await page.getByRole('searchbox', { name: 'Search apps and screens' }).fill('')

  // ⋯ says where a tile runs, and pins it; pins stay on this device.
  await page.getByRole('button', { name: 'More about Scan SIMs' }).click()
  const about = page.getByRole('dialog', { name: 'Scan SIMs' })
  await expect(about.getByText('An address of its own, with your sign-in')).toBeVisible()
  await about.getByRole('button', { name: 'Pin' }).click()
  await about.getByRole('button', { name: 'Close' }).click()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Pinned' })).toBeVisible()
  await page.getByRole('button', { name: 'More about Scan SIMs' }).first().click()
  await page.getByRole('dialog', { name: 'Scan SIMs' }).getByRole('button', { name: 'Unpin' }).click()
  await page.getByRole('dialog', { name: 'Scan SIMs' }).getByRole('button', { name: 'Close' }).click()
  await expect(page.getByRole('heading', { name: 'Pinned' })).toHaveCount(0)

  // Each app has an Apps entry back here: Administration, Scan SIMs and Workwear.
  await main.getByRole('link', { name: 'Administration', exact: true }).last().click()
  await expect(page).toHaveURL(/\/admin\/$/)
  await page.getByRole('link', { name: 'Apps', exact: true }).filter({ visible: true }).click()
  await expect(page).toHaveURL(/\/apps\/$/)
  if (runsApp('sim-scan')) {
    // On the apps origin it signs in by hand-over; its Apps entry is the staff origin's launcher.
    await page.goto(`${appsURL}/sim-scan/`)
    await expect(page.getByRole('link', { name: 'Apps', exact: true })).toHaveAttribute('href', `${webURL}/apps/`)
  }
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Apps', exact: true }).filter({ visible: true })).toHaveAttribute('href', '/apps/')
})

test('Manage apps: register a POC, change it, move it; its feedback and pins follow the user', async ({ browser }) => {
  await page.goto('/admin/apps')
  await expect(page.getByRole('heading', { name: 'Manage apps' })).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: 'Scan SIMs' })).toBeVisible()

  // Register app: the slug follows the English name; another site needs an https address.
  await page.getByRole('button', { name: 'Register app' }).first().click()
  const form = page.getByRole('dialog', { name: 'Register app' })
  await form.getByLabel(/^English/).fill('Size Helper')
  await form.getByLabel(/^Lithuanian/).fill('Dydžių pagalbininkas')
  await form.getByLabel(/^Russian/).fill('Помощник по размерам')
  await expect(form.getByLabel(/^Slug/)).toHaveValue('size-helper')
  await form.getByRole('button', { name: 'Another site' }).click()
  await form.getByLabel(/^Address/).fill('http://size.example.org/')
  await form.getByRole('checkbox', { name: 'Everyone signed in' }).check()
  await form.getByRole('button', { name: 'Register app' }).click()
  await expect(form.getByText('Use an https address.')).toBeVisible()
  await form.getByLabel(/^Address/).fill('https://size.example.org/')
  await form.getByRole('button', { name: 'Register app' }).click()
  await expect(form).toBeHidden()
  await expect(page).toHaveURL(/\/admin\/apps\/size-helper$/)
  const pane = page.getByRole('article', { name: 'Size Helper' })
  await expect(pane.getByText('App · POC')).toBeVisible()

  // A POC is for testers: the administrator, not one, does not see it. As a Pilot, everyone does.
  await page.goto('/apps/')
  await expect(page.getByRole('main').getByRole('link', { name: /^Size Helper/ })).toHaveCount(0)
  await page.goto('/admin/apps/size-helper')
  await pane.getByRole('button', { name: 'Edit' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit Size Helper' })
  await edit.getByLabel(/^Stage/).selectOption('pilot')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  await expect(pane.getByText('App · Pilot')).toBeVisible()
  await pane.getByRole('button', { name: 'Move earlier' }).click()
  await expect(pane.getByRole('status')).toContainText('Size Helper is now')

  // In App Launcher: a Pilot badge, a new tab; feedback and a pin.
  await page.goto('/apps/')
  const sizeTile = page.getByRole('main').getByRole('link', { name: /^Size Helper/ })
  await expect(sizeTile).toHaveAttribute('target', '_blank')
  await page.getByRole('button', { name: 'More about Size Helper' }).click()
  const about = page.getByRole('dialog', { name: 'Size Helper' })
  await about.getByRole('button', { name: 'Pin' }).click()
  await about.getByRole('button', { name: 'Feedback' }).click()
  await about.getByRole('button', { name: 'Send feedback' }).click()
  await expect(about.getByText('Choose how it worked.')).toBeVisible()
  await about.getByRole('button', { name: 'Confusing' }).click()
  await about.getByLabel('What were you trying to do?').fill('Which jacket size fits a 182 cm chest?')
  await about.getByRole('button', { name: 'Send feedback' }).click()
  await expect(about.getByRole('status')).toHaveText('Thanks. The Size Helper team will read it.')
  await about.getByRole('button', { name: 'Close' }).click()

  // Pins are the user's, on any device.
  const other = await signInElsewhere(browser, admin.email, admin.password)
  await expect(other).toHaveURL(/\/apps\/$/)
  await expect(other.getByRole('heading', { name: 'Pinned' })).toBeVisible()
  await expect(other.getByRole('main').getByRole('link', { name: /^Size Helper/ }).first()).toBeVisible()
  await other.context().close()

  // Manage apps reads the feedback; Retired takes the tile away from everyone.
  await page.goto('/admin/apps/size-helper')
  await openSection(/^Feedback/)
  await expect(pane.getByText('Which jacket size fits a 182 cm chest?')).toBeVisible()
  await expect(pane.getByText('Confusing')).toBeVisible()
  await pane.getByRole('button', { name: 'Edit' }).click()
  await edit.getByLabel(/^Stage/).selectOption('retired')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  await page.goto('/apps/')
  await expect(page.getByRole('main').getByRole('link', { name: /^Size Helper/ })).toHaveCount(0)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
})

test("Settings: an administrator sets the supplier's WhatsApp group", async () => {
  await openTab('Settings')
  const card = page.getByRole('region', { name: "Supplier's WhatsApp group" })
  await expect(card.getByRole('status')).toContainText('Not set')
  const name = page.getByLabel('Group name')
  const link = page.getByLabel('Invite link')
  // A person's link is not a group's; a link needs a name.
  await name.fill('Superman Rubai Group')
  await link.fill('https://wa.me/37060000000')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('it starts with https://chat.whatsapp.com/')).toBeVisible()
  await name.fill('')
  await link.fill('https://chat.whatsapp.com/E2eSupplierGroup123?mode=ems_copy_t')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Give the group a name')).toBeVisible()
  // Saved as WhatsApp copied it; the server drops the ?mode=… suffix.
  await name.fill('Superman Rubai Group')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(card.getByRole('status')).toContainText('Saved. Copy for WhatsApp opens Superman Rubai Group.')
  await expect(link).toHaveValue('https://chat.whatsapp.com/E2eSupplierGroup123')
  await expect(card.getByRole('link', { name: 'Open the group' })).toHaveAttribute('href', 'https://chat.whatsapp.com/E2eSupplierGroup123')
})

test('Settings: an administrator lists the SIM providers, the default one, the default value, and each one’s e-mail and plan', async () => {
  await openTab('Settings')
  const card = page.getByRole('region', { name: 'SIM providers' })
  await expect(card.getByRole('status')).toContainText('None listed')
  const name = card.getByLabel('Provider name')
  // The first one added is the default; one listed twice, in any case, is refused.
  await name.fill('Bitė')
  await name.press('Enter')
  await name.fill(' Telia ')
  await card.getByRole('button', { name: 'Add', exact: true }).click()
  await name.fill('telia')
  await card.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(card.getByText('This provider is already listed.')).toBeVisible()
  await expect(card.getByRole('radio', { name: 'Bitė' })).toBeChecked()
  await name.fill('Tele2')
  await name.press('Enter')
  await card.getByRole('radio', { name: 'Telia' }).check()
  await card.getByRole('button', { name: 'Remove Tele2' }).click()
  await expect(card.getByRole('status')).toContainText('Changes not saved yet.')
  // The Non-return Value Add SIM fills in, beside the default provider: an amount in euros, saved with them.
  const value = card.getByLabel('Default Non-return Value')
  await expect(value).toHaveValue('')
  await value.fill('twenty')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(card.getByText('Type an amount in euros, such as 25.00.')).toBeVisible()
  await value.fill('25')
  // Each provider's plan, which Add SIM fills in for its cards and Give SIM for one without a plan, trimmed;
  // and its e-mail, where its activation and blocking emails go: one address or none.
  const telia = card.getByRole('group', { name: 'Telia' })
  const plan = telia.getByLabel('Default plan')
  await expect(plan).toHaveValue('')
  await plan.fill(' Biz 5 GB ')
  const email = telia.getByLabel('E-mail')
  await email.fill('telia')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(card.getByText('Type one e-mail address, such as sim@provider.lt, or leave it empty.')).toBeVisible()
  await email.fill(' verslas@telia.lt ')
  await card.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(card.getByRole('status')).toHaveText('Saved. Add SIM chooses Telia first.')
  await expect(card.getByRole('radio')).toHaveCount(3)
  await expect(value).toHaveValue('25.00')
  await expect(plan).toHaveValue('Biz 5 GB')
  await expect(email).toHaveValue('verslas@telia.lt')
  await expect(card.getByRole('group', { name: 'Bitė' }).getByLabel('E-mail')).toHaveValue('')
  await expect(card.getByRole('button', { name: 'Save', exact: true })).toBeDisabled()
})

test('Companies: an administrator adds companies; the first is the default, which Make Default moves and mail templates name', async () => {
  // Settings no longer holds a company name: the default company is it.
  await expect(page.getByRole('region', { name: 'Company', exact: true })).toHaveCount(0)
  await openTab('Companies')
  await expect(page.getByRole('heading', { name: 'Companies', exact: true })).toBeVisible()
  await expect(page.getByText('No companies yet.')).toBeVisible()

  // Only the name is required; the first company becomes the default.
  await page.getByRole('button', { name: 'Add Company' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add Company' })
  await dialog.getByRole('button', { name: 'Add Company' }).click()
  await expect(dialog.getByText('Enter the company’s name.')).toBeVisible()
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('  UAB   Gavort ')
  await dialog.getByLabel('Internal code').fill('GV')
  await dialog.getByLabel('Country').fill('lt')
  await dialog.getByRole('button', { name: 'Add Company' }).click()
  await expect(dialog).toHaveCount(0)
  const gavort = page.getByRole('row', { name: /UAB Gavort/ })
  await expect(gavort).toContainText('Default')
  await expect(gavort).toContainText('LT')

  await page.getByRole('button', { name: 'Add Company' }).click()
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('UAB Statyba')
  await dialog.getByRole('button', { name: 'Add Company' }).click()
  await expect(dialog).toHaveCount(0)
  const statyba = page.getByRole('row', { name: /UAB Statyba/ })
  await expect(statyba).not.toContainText('Default')

  // Make Default moves it; the default is never deleted.
  await statyba.getByRole('button', { name: 'More actions for UAB Statyba' }).click()
  await page.getByRole('menuitem', { name: 'Make Default' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'UAB Statyba is now the default company.' })).toBeVisible()
  await expect(statyba).toContainText('Default')
  await expect(gavort).not.toContainText('Default')
  await statyba.getByRole('button', { name: 'More actions for UAB Statyba' }).click()
  await page.getByRole('menuitem', { name: 'Delete company…' }).click()
  await expect(page.getByText('The default company cannot be deleted. Make another company the default first.')).toBeVisible()
  // UAB Gavort again, for Add New Employee and the SIM emails later.
  await gavort.getByRole('button', { name: 'More actions for UAB Gavort' }).click()
  await page.getByRole('menuitem', { name: 'Make Default' }).click()
  await expect(gavort).toContainText('Default')
  await expect(statyba).not.toContainText('Default')
})

test('Mail Templates: an administrator edits the SIM activation email, with its fields and a preview', async () => {
  await openTab('Mail Templates')
  await expect(page.getByRole('heading', { name: 'Mail Templates', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Edit SIM blocking' })).toContainText('Default text')
  await page.getByRole('link', { name: 'Edit SIM activation' }).click()
  await expect(page).toHaveURL(/\/admin\/mail-templates\/sim\.activation$/)
  const preview = page.getByRole('region', { name: 'Preview' })
  // The default text, and the preview with sample values.
  await expect(page.getByLabel('To', { exact: true })).toHaveValue('{{provider.email}}')
  await expect(preview).toContainText('SIM activation request - 8937 0011 2233 4455 667')
  // A field the template does not have is named, and the preview says why it cannot show it.
  const subject = page.getByLabel('Subject')
  await subject.fill('Please activate {{sim.colour}}')
  await expect(page.getByText('{{sim.colour}} is not a field of this template.')).toBeVisible()
  await subject.fill('Please activate ')
  // A field clicked goes where the cursor is.
  await subject.press('End')
  await page.getByRole('button', { name: 'Insert The card’s SIM number.' }).click()
  await expect(subject).toHaveValue('Please activate {{sim.number}}')
  await expect(preview).toContainText('Please activate 8937 0011 2233 4455 667')
  // Cc may be empty; here a copy goes to whoever prepares the email.
  await page.getByLabel('Cc', { exact: true }).fill('{{user.email}}')
  await expect(preview).toContainText('ona.onaite@pavyzdys.lt')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Saved. The next email prepared uses it.')).toBeVisible()
  await expect(page.getByText('Changed', { exact: true }).first()).toBeVisible()
  // Use Default Text puts the default back in the form, for Save to keep; Discard changes leaves what is saved.
  await page.getByRole('button', { name: 'Use Default Text' }).click()
  await expect(subject).toHaveValue('SIM activation request - {{sim.number}}')
  await page.getByRole('button', { name: 'Discard changes' }).click()
  await expect(subject).toHaveValue('Please activate {{sim.number}}')
  await page.getByRole('button', { name: 'Back to Mail Templates' }).click()
  await expect(page.getByRole('link', { name: 'Edit SIM activation' })).toContainText('Please activate {{sim.number}}')
})

test('Item Catalogue: items with and without a price', async () => {
  await openTab('Item Catalogue')
  await addCatalogueItem({ name: 'Safety shoes', details: 'S3 SRC', group: 'Shoes', price: '49.99', months: '12', rank: '1' })
  await addCatalogueItem({ name: 'Work jacket', details: 'Winter', group: 'Clothing', price: '39.99', months: '24', rank: '2' })
  await addCatalogueItem({ name: 'Protective gloves', details: 'Nitrile', group: 'No size', price: '2.50', months: '1', rank: '4' })
  await addCatalogueItem({ name: 'Safety helmet', details: 'EN 397', group: 'No size', rank: '5' })
  await expect(page.getByRole('row', { name: /Safety helmet/ })).toContainText('Incomplete')
  await expect(page.getByRole('row', { name: /Safety shoes/ })).toContainText('€49.99')
  // The last one added is open beside the list; closed, the list has its columns and row actions back.
  await page.getByRole('button', { name: 'Close item' }).click()
  await expect(page).toHaveURL(/\/catalogue$/)
  // A new item's picture follows its name: a welding helmet and an insulated jacket have their own.
  await page.getByRole('button', { name: 'Add Item' }).click()
  const form = page.getByRole('dialog')
  await form.getByLabel('Item name').fill('Welding helmet')
  await expect(form.getByRole('radio', { name: 'Welding helmet' })).toBeChecked()
  await form.getByLabel('Item name').fill('Insulated jacket')
  await expect(form.getByRole('radio', { name: 'Insulated jacket' })).toBeChecked()
  // The size group is the picture's: picking another brings its own.
  await expect(form.getByText('Size group: Clothing, set by the picture.')).toBeVisible()
  await form.getByText('Gloves', { exact: true }).click()
  await expect(form.getByText('Size group: No size, set by the picture.')).toBeVisible()
  await form.getByRole('button', { name: 'Cancel' }).click()

  // Pictures: a picture's size group is every item's that has it, so changing it says how many items it changes.
  const gloves = page.getByRole('row', { name: /Protective gloves/ })
  await expect(gloves).toContainText('No size')
  const setGlovesTo = async (group: string, warns: boolean) => {
    // Set up once, so never a button: under the screen's ⋯.
    await page.getByRole('button', { name: 'More actions for Item Catalogue' }).click()
    await page.getByRole('menuitem', { name: 'Pictures' }).click()
    const pictures = page.getByRole('dialog', { name: 'Pictures' })
    await pictures.getByLabel('Size group for Gloves').selectOption({ label: group })
    await expect(pictures.getByText('Changes the size group of 1 item.')).toBeVisible({ visible: warns })
    await pictures.getByRole('button', { name: 'Save' }).click()
    await expect(pictures).toBeHidden()
  }
  await setGlovesTo('Clothing', true)
  await expect(gloves).toContainText('Clothing')
  await setGlovesTo('No size', true)
  await expect(gloves).toContainText('No size')
  // One status per item: the tabs count the items and show one status at a time.
  await page.getByRole('button', { name: 'Incomplete 1' }).click()
  await expect(page.getByRole('row', { name: /Safety shoes/ })).toHaveCount(0)
  await expect(page.getByRole('row', { name: /Safety helmet/ })).toBeVisible()
  await page.getByRole('button', { name: 'All 4' }).click()

  // Deactivate is under ⋯ and asks first; dismissing keeps the item active.
  const shoes = page.getByRole('row', { name: /Safety shoes/ })
  await shoes.getByRole('button', { name: 'More actions for Safety shoes' }).click()
  page.once('dialog', (d) => void d.dismiss())
  await page.getByRole('menuitem', { name: 'Deactivate item…' }).click()
  await expect(shoes).not.toContainText('Inactive')

  // Moving an item: pressed on its handle and moved, the rows reorder under the pointer, showing where it lands;
  // let go, the order is saved, and a reload keeps it.
  const order = page.locator('tr[data-row-id] a')
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  // Only a drop is sent: one request, none while moving, none when it lands where it was.
  let moves = 0
  const countMoves = (r: { method(): string; url(): string }) => {
    if (r.method() === 'POST' && /\/api\/v1\/catalogue\/[^/]+\/move$/.test(r.url())) moves++
  }
  page.on('request', countMoves)
  const handle = (await page.getByRole('button', { name: 'Move Protective gloves' }).boundingBox())!
  const top = (await page.getByRole('row', { name: /Safety shoes/ }).boundingBox())!
  await page.mouse.move(handle.x + handle.width / 2, handle.y + handle.height / 2)
  await page.mouse.down()
  await page.mouse.move(handle.x + handle.width / 2, top.y + 4, { steps: 12 })
  await expect(order).toHaveText(['Protective gloves', 'Safety shoes', 'Work jacket', 'Safety helmet'])
  await expect(page.getByRole('row', { name: /Protective gloves/ })).toHaveClass(/outline-primary/)
  expect(moves, 'requests while moving').toBe(0)
  await page.mouse.up()
  await expect(page.getByText('Protective gloves moved to place 1 of 4.')).toBeAttached()
  expect(moves, 'requests for one drop').toBe(1)
  await page.reload()
  await expect(order).toHaveText(['Protective gloves', 'Safety shoes', 'Work jacket', 'Safety helmet'])
  // Moved down and back up, it lands where it was: the rows moved meanwhile, but nothing is sent.
  const glovesHandle = page.getByRole('button', { name: 'Move Protective gloves' })
  const box = (await glovesHandle.boundingBox())!
  moves = 0
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2, box.y + 150, { steps: 8 })
  await expect(order).not.toHaveText(['Protective gloves', 'Safety shoes', 'Work jacket', 'Safety helmet'])
  await page.mouse.move(box.x + box.width / 2, box.y + 2, { steps: 8 })
  await expect(order).toHaveText(['Protective gloves', 'Safety shoes', 'Work jacket', 'Safety helmet'])
  await page.mouse.up()
  await page.waitForTimeout(300)
  expect(moves, 'requests for a drop where it started').toBe(0)
  page.off('request', countMoves)
  // Escape while moving puts it back; the arrow keys on the handle move it one place at a time.
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2, box.y + 150, { steps: 8 })
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(order).toHaveText(['Protective gloves', 'Safety shoes', 'Work jacket', 'Safety helmet'])
  await glovesHandle.focus()
  await page.keyboard.press('ArrowDown')
  await expect(order).toHaveText(['Safety shoes', 'Protective gloves', 'Work jacket', 'Safety helmet'])
  await page.keyboard.press('ArrowDown')
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  // The moves are sent one after another: the second is saved once it is announced, and only then kept on reload.
  await expect(page.getByText('Protective gloves moved to place 3 of 4.')).toBeAttached()
  await page.reload()
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  // Dropped lower down (the moved row shifts in the page as it goes), one request, kept on reload.
  moves = 0
  page.on('request', countMoves)
  const down = (await page.getByRole('button', { name: 'Move Protective gloves' }).boundingBox())!
  const last = (await page.getByRole('row', { name: /Safety helmet/ }).boundingBox())!
  await page.mouse.move(down.x + down.width / 2, down.y + down.height / 2)
  await page.mouse.down()
  await page.mouse.move(down.x + down.width / 2, last.y + last.height - 4, { steps: 10 })
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Safety helmet', 'Protective gloves'])
  expect(moves, 'requests while moving down').toBe(0)
  await page.mouse.up()
  await expect(page.getByText('Protective gloves moved to place 4 of 4.')).toBeAttached()
  expect(moves, 'requests for one drop down').toBe(1)
  page.off('request', countMoves)
  await page.reload()
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Safety helmet', 'Protective gloves'])
  await page.getByRole('button', { name: 'Move Protective gloves' }).focus()
  await page.keyboard.press('ArrowUp')
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  await page.reload()
  await expect(order).toHaveText(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  // Sorted by a column, there is no order to change: no handles.
  await page.getByRole('columnheader', { name: 'Price' }).getByRole('button').click()
  await expect(page.getByRole('button', { name: /^Move / })).toHaveCount(0)
  await page.getByRole('columnheader', { name: 'Price' }).getByRole('button').click()
  await page.getByRole('columnheader', { name: 'Price' }).getByRole('button').click()
  await expect(page.getByRole('button', { name: /^Move / })).toHaveCount(4)

  // The helmet has two issues: its pane's Incomplete badge counts them, and opens a list of each on its own line.
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  const pane = page.getByRole('complementary', { name: 'Item' })
  const badge = pane.getByRole('button', { name: 'Incomplete (2)', exact: true })
  // The badge is the only place the pane lists them: nothing under the badges.
  await expect(pane.getByRole('note')).toHaveCount(0)
  await expect(pane.getByText('Price is missing.', { exact: false }).filter({ visible: true })).toHaveCount(0)
  await expect(badge).toHaveAccessibleDescription(
    'Price is missing. An authorised user must specify the price in Edit Item. Service period is missing. An authorised user must specify the service period in Edit Item. Without a price and a service period this item cannot be ordered: Mark as Ordered refuses it.',
  )
  // Hover opens it.
  await badge.hover()
  const issues = page.locator('[data-slot=popover-content]').filter({ hasText: 'Incomplete (2)' })
  await expect(issues.getByText('Price is missing.', { exact: false })).toBeVisible()
  await expect(issues.getByText('Service period is missing.', { exact: false })).toBeVisible()
  await page.mouse.move(0, 0)
  await expect(issues).toBeHidden()
  // So does the keyboard: Enter on the badge, and Escape closes it.
  await badge.focus()
  await page.keyboard.press('Enter')
  await expect(issues.getByText('Price is missing.', { exact: false })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(issues).toBeHidden()
  // Deactivated, its Inactive badge says what that means, as Incomplete does, and nothing is written under the badges.
  await pane.getByRole('button', { name: 'More actions for Safety helmet' }).click()
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('menuitem', { name: 'Deactivate item…' }).click()
  const inactive = pane.getByRole('button', { name: 'Inactive', exact: true })
  await expect(inactive).toHaveAccessibleDescription('Not offered in Add Item. Orders that hold it keep it.')
  await expect(pane.getByText('Not offered in Add Item.').filter({ visible: true })).toHaveCount(0)
  await inactive.click()
  await expect(page.locator('[data-slot=popover-content]').filter({ hasText: 'Not offered in Add Item.' })).toBeVisible()
  await page.keyboard.press('Escape')
  // In the list, the same words in a tooltip on the row's Inactive badge.
  await expect(page.getByRole('row', { name: /Safety helmet/ }).getByText('Inactive', { exact: true })).toHaveAccessibleDescription(
    'Not offered in Add Item. Orders that hold it keep it.',
  )
  await pane.getByRole('button', { name: 'More actions for Safety helmet' }).click()
  await page.getByRole('menuitem', { name: 'Activate item' }).click()
  await expect(pane.getByRole('button', { name: 'Inactive', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Close item' }).click()
})

test('Item Sets: a set of item references and default quantities', async () => {
  await openTab('Item Sets')
  await page.getByRole('button', { name: 'Add Item Set' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill('Starter kit')
  for (const item of ['Work jacket', 'Safety shoes', 'Protective gloves']) {
    await dialog.getByLabel('Item to add').selectOption({ label: item })
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
  }
  await dialog.getByLabel('Default quantity for Protective gloves').fill('10')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Protective gloves × 10')).toBeVisible()
  // A set says what it comes to at today's prices (39.99 + 49.99 + 10 × 2.50), and starts an order with its items.
  await expect(page.getByText('3 items · €114.98')).toBeVisible()
  await page.getByRole('link', { name: 'Use Starter kit in a new order' }).click()
  await expect(page).toHaveURL(/\/orders\/new$/)
  await expect(page.getByRole('button', { name: 'Apply Starter kit (on this order)' })).toBeDisabled()
  await expect(page.getByRole('button', { name: /^Remove / })).toHaveCount(3)
  page.once('dialog', (d) => void d.accept())
  // It empties the work and asks first, so it is under the screen's ⋯, with "…".
  await clearOrder()
  await expect(page.getByRole('button', { name: /^Remove / })).toHaveCount(0)
})

test('Item Catalogue: a row opens the item beside the list, at its own address', async () => {
  await openTab('Item Catalogue')
  // Anywhere on the row opens it, not only the name's link.
  await page.getByRole('row', { name: /Protective gloves/ }).getByRole('cell', { name: 'Nitrile' }).click()
  await expect(page).toHaveURL(/\/catalogue\/[^/]+$/)
  const pane = page.getByRole('complementary', { name: 'Item' })
  await expect(pane.getByRole('heading', { name: 'Protective gloves' })).toBeVisible()
  // Beside the list, which keeps the columns that find the next item; the row's actions are in the pane.
  await expect(page.getByRole('heading', { name: 'Item Catalogue', level: 1 })).toBeVisible()
  await expect(page.getByRole('row', { name: /Protective gloves/ })).toHaveAttribute('aria-current', 'true')
  await expect(page.getByRole('columnheader', { name: /Details/ })).toHaveCount(0)
  await expect(page.getByRole('row', { name: /Protective gloves/ }).getByRole('button', { name: 'Edit' })).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Item Catalogue' })).toHaveAttribute('aria-current', 'page')
  // The item's facts, not its Changes below, which hold the same values.
  const details = page.getByLabel('Item details').getByRole('definition')
  await expect(details.filter({ hasText: '€2.50' })).toBeVisible()
  await expect(details.filter({ hasText: 'No size' })).toBeVisible()
  // Orders and Item Sets are closed at first, each counting what it holds beside its title; its heading opens it.
  const setsToggle = page.getByRole('button', { name: /^Item Sets\s*\d+$/ })
  await expect(setsToggle).toHaveAttribute('aria-expanded', 'false')
  await expect(setsToggle).toHaveText(/^Item Sets\s*1$/)
  await expect(page.getByRole('button', { name: /^Orders\s*\d+$/ })).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByRole('listitem').filter({ hasText: 'Starter kit' })).toHaveCount(0)
  await setsToggle.click()
  await expect(page.getByRole('listitem').filter({ hasText: 'Starter kit' })).toContainText('× 10')
  // The address works on its own (a bookmark or a reload).
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Protective gloves' })).toBeVisible()

  // Another row opens its item in the same pane; an item missing its price says why it cannot be ordered, in its Incomplete badge.
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  await expect(pane.getByRole('heading', { name: 'Safety helmet' })).toBeVisible()
  await expect(pane.getByRole('button', { name: 'Incomplete (2)', exact: true })).toHaveAccessibleDescription(/cannot be ordered/)
  await expect(pane.getByText('No item set holds this item.')).toBeVisible()
  // Escape closes it, as Close does, and the list has its columns again.
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/\/catalogue$/)
  await expect(pane).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: /Details/ })).toBeVisible()
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  // Once the item is in: while it loads, the pane's own Close shows, then the record header's takes over.
  await expect(pane.getByRole('heading', { name: 'Safety helmet' })).toBeVisible()
  await page.getByRole('button', { name: 'Close item' }).click()
  await expect(pane).toHaveCount(0)
})

test('Suppliers: an administrator adds and edits a supplier, Edit Item names it on an item, and deleting it leaves the item with none', async () => {
  await openTab('Suppliers')
  await expect(page.getByRole('heading', { name: 'Suppliers', exact: true })).toBeVisible()
  await expect(page.getByText('No suppliers yet.')).toBeVisible()

  // The internal code and name are required; a country is two letters, an email an address.
  await page.getByRole('button', { name: 'Add Supplier' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add Supplier' })
  await dialog.getByLabel('Country').fill('Lithuania')
  await dialog.getByLabel('Email').fill('orders at example')
  await dialog.getByRole('button', { name: 'Add Supplier' }).click()
  await expect(dialog.getByText('Enter an internal code.')).toBeVisible()
  await expect(dialog.getByText('Enter the company’s name.')).toBeVisible()
  await expect(dialog.getByText('Enter a two-letter country code, such as LT.')).toBeVisible()
  await expect(dialog.getByText('Enter an email address, such as orders@example.com.')).toBeVisible()
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Darbo rūbai, UAB')
  await dialog.getByLabel('Internal code').fill('SUP-1')
  await dialog.getByLabel('Company code').fill('300000001')
  await dialog.getByLabel('City').fill('Vilnius')
  await dialog.getByLabel('Country').fill('lt')
  await dialog.getByLabel('Email').fill('orders@example.com')
  await dialog.getByLabel('Bank account').fill('lt12 1000 0111 0100 1000')
  await dialog.getByRole('button', { name: 'Add Supplier' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('status').filter({ hasText: 'Darbo rūbai, UAB added.' })).toBeVisible()
  const row = page.getByRole('row', { name: /Darbo rūbai, UAB/ })
  await expect(row).toContainText('SUP-1')
  await expect(row).toContainText('Vilnius, LT')

  // A code is unique whatever the case.
  await page.getByRole('button', { name: 'Add Supplier' }).click()
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Another company')
  await dialog.getByLabel('Internal code').fill('sup-1')
  await dialog.getByRole('button', { name: 'Add Supplier' }).click()
  await expect(dialog.getByText('Another supplier has this code.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('row', { name: /Another company/ })).toHaveCount(0)

  // Edit keeps what it does not change: the IBAN as saved, without spaces.
  await row.getByRole('button', { name: 'Edit Darbo rūbai, UAB' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit Darbo rūbai, UAB' })
  await expect(edit.getByLabel('Bank account')).toHaveValue('LT121000011101001000')
  await edit.getByLabel('City').fill('Kaunas')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toHaveCount(0)
  await expect(row).toContainText('Kaunas, LT')
  // The search reads the code, name and contact details.
  const search = page.getByRole('searchbox', { name: 'Search suppliers' })
  await search.fill('kaunas')
  await expect(row).toBeVisible()
  await search.fill('Klaipėda')
  await expect(page.getByText('No suppliers match “Klaipėda”.')).toBeVisible()
  await search.fill('')

  // Edit Item names the supplier, which the item's facts and Changes then show.
  await openTab('Item Catalogue')
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  const pane = page.getByRole('complementary', { name: 'Item' })
  const details = page.getByLabel('Item details')
  await expect(details).toContainText('No supplier')
  await pane.getByRole('button', { name: 'Edit', exact: true }).click()
  const itemForm = page.getByRole('dialog', { name: 'Edit Item' })
  await itemForm.getByLabel('Supplier', { exact: true }).selectOption({ label: 'Darbo rūbai, UAB (SUP-1)' })
  await itemForm.getByRole('button', { name: 'Save' }).click()
  await expect(itemForm).toHaveCount(0)
  await expect(details).toContainText('Darbo rūbai, UAB')
  // Its internal code is the tag beside the supplier, and beside the item's name in the list (WARE-68).
  await expect(details).toContainText("Supplier's code: SUP-1")
  const helmetRow = page.getByRole('row').filter({ has: page.getByRole('link', { name: 'Safety helmet' }) })
  await expect(helmetRow).toContainText("Supplier's code: SUP-1")
  const changes = page.getByRole('region', { name: 'Changes' })
  const changesToggle = changes.getByRole('button', { name: 'Changes', exact: true })
  await changesToggle.click()
  await expect(changes.getByRole('listitem').first()).toContainText('Item details changed')
  await expect(changes.getByRole('listitem').first()).toContainText('Darbo rūbai, UAB')
  // Left closed, as later steps find it.
  await changesToggle.click()
  await expect(changesToggle).toHaveAttribute('aria-expanded', 'false')
  await page.getByRole('button', { name: 'Close item' }).click()

  // The supplier counts its item; deleting it asks first, naming what it leaves, and the item then has none.
  await openTab('Suppliers')
  await expect(row.getByRole('cell', { name: '1', exact: true })).toBeVisible()
  let asked = ''
  page.once('dialog', (d) => {
    asked = d.message()
    void d.accept()
  })
  await row.getByRole('button', { name: 'More actions for Darbo rūbai, UAB' }).click()
  await page.getByRole('menuitem', { name: 'Delete supplier…' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Darbo rūbai, UAB deleted.' })).toBeVisible()
  expect(asked).toBe('Delete Darbo rūbai, UAB? One catalogue item names it and will have no supplier.')
  await expect(page.getByText('No suppliers yet.')).toBeVisible()
  await openTab('Item Catalogue')
  await expect(helmetRow).not.toContainText('SUP-1')
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  await expect(details).toContainText('No supplier')
  await page.getByRole('button', { name: 'Close item' }).click()
})

test('Create Order: add a new employee from Assigned to and apply the set', async () => {
  await openTab('Create Order')
  // An item set is one tap, once the employee is chosen.
  await expect(page.getByRole('button', { name: 'Apply Starter kit' })).toBeDisabled()
  await expect(reviewButton()).toBeDisabled()

  await page.getByRole('combobox', { name: 'Assigned to' }).click()
  await page.getByRole('button', { name: '+ Add New Employee' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('First name').fill('Ona')
  await dialog.getByLabel('Last name').fill('Kazlauskienė')
  await dialog.getByLabel('Height (cm)').fill('170')
  await dialog.getByRole('button', { name: 'Save and Select Employee' }).click()
  await expect(page.getByRole('combobox', { name: 'Assigned to' })).toHaveAttribute('placeholder', 'Ona Kazlauskienė')
  const summary = page.getByRole('complementary', { name: 'Order summary' })
  await expect(summary).toContainText('Ona Kazlauskienė')
  await expect(summary).toContainText('No earlier orders')

  await page.getByRole('button', { name: 'Apply Starter kit' }).click()
  // A set already on the order is marked, and applying it again asks first.
  await expect(page.getByRole('button', { name: 'Apply Starter kit (on this order)' })).toBeVisible()
  page.once('dialog', (d) => void d.dismiss())
  await page.getByRole('button', { name: 'Apply Starter kit (on this order)' }).click()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')

  // Clothing: 50 suggested from 170 cm, the M band. Shoes: never inferred, so missing.
  await expect(sizeOf('Work jacket')).toHaveText('M (48–50)')
  // Clothing sizes are picked by letter band; a pick stores the band's larger EU size.
  await sizeOf('Work jacket').click()
  await expect(page.getByRole('listbox').getByRole('option')).toHaveText([
    'S (44–46)',
    'M (48–50)',
    'L (52–54)',
    'XL (56–58)',
    '2XL (60–62)',
    '3XL (64–66)',
  ])
  await expect(page.getByRole('option', { name: 'M (48–50)' })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listbox')).toBeHidden()
  await expect(page.getByText('Suggested from height')).toBeVisible()
  await expect(sizeOf('Safety shoes')).toHaveText('Choose a size…')
  await expect(sizeOf('Safety shoes')).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByRole('alert').filter({ hasText: 'Choose a size.' })).toBeVisible()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')
  // §7: a missing size keeps the work and blocks the order.
  await expect(reviewButton()).toBeDisabled()
})

const sizeChanged = () => page.getByRole('dialog', { name: 'Different size selected. Save it to employee profile?' })
/** A line's size picker on Create Order: a Select, its list opened by a click. */
const sizeOf = (item: string) => page.getByRole('combobox', { name: `Size of ${item}` })
async function chooseSize(item: string, size: string) {
  await sizeOf(item).click()
  await page.getByRole('listbox').getByRole('option', { name: size, exact: true }).click()
}

test('missing size: choose it and Save it to the employee profile', async () => {
  await chooseSize('Safety shoes', '42')
  await expect(sizeChanged()).toBeVisible()
  await expect(sizeChanged()).toContainText('Ona Kazlauskienė has no saved shoe size.')
  await sizeChanged().getByRole('button', { name: 'Save', exact: true }).click()
  await expect(sizeChanged()).toBeHidden()
  await expect(sizeOf('Safety shoes')).toHaveText('42')
  await expect(reviewButton()).toBeEnabled()
})

test('a size other than the saved one asks again; Skip size update keeps it on this order only', async () => {
  // The question names the size Save kept.
  await chooseSize('Safety shoes', '43')
  await expect(sizeChanged()).toContainText('saved shoe size: 42')
  await sizeChanged().getByRole('button', { name: 'Skip size update' }).click()
  await expect(sizeChanged()).toBeHidden()
  await expect(sizeOf('Safety shoes')).toHaveText('43')
  // Back to the saved size, which Skip left as it was: nothing to ask.
  await chooseSize('Safety shoes', '42')
  await expect(sizeChanged()).toBeHidden()
})

test('missing catalogue price blocks Mark as Ordered', async () => {
  await addItem('helmet', /^Safety helmet/)
  // The helmet has neither a price nor a service period: each is named on its own line.
  await expect(page.getByRole('alert').filter({ hasText: 'Price is missing.' })).toHaveText(
    'Price is missing. An authorised user must specify the price in the Item Catalogue.',
  )
  await expect(page.getByRole('alert').filter({ hasText: 'Service period is missing.' })).toHaveText(
    'Service period is missing. An authorised user must specify the service period in the Item Catalogue.',
  )
  await expect(reviewButton()).toBeDisabled()
  await page.getByRole('button', { name: 'Remove Safety helmet' }).click()
  await expect(reviewButton()).toBeEnabled()
})

test('quantity below 1 or not an integer is rejected at the field', async () => {
  const qty = page.getByLabel('Quantity of Work jacket')
  for (const bad of ['0', '1.5']) {
    await qty.fill(bad)
    await expect(page.getByRole('alert').filter({ hasText: 'Quantity must be a whole number' })).toBeVisible()
    await expect(reviewButton()).toBeDisabled()
  }
  await qty.fill('1')
  await expect(reviewButton()).toBeEnabled()
  // ↑ and ↓ step the quantity from the keyboard.
  await qty.press('ArrowUp')
  await expect(qty).toHaveValue('2')
  await qty.press('ArrowDown')
  await qty.press('ArrowDown')
  await expect(qty).toHaveValue('1')
})

test('network error keeps the form and offers Retry', async () => {
  await page.route('**/api/v1/orders/resolve', (route) => route.abort('failed'))
  await addItem('nitrile', /^Protective gloves/)
  await expect(page.getByText('Action failed')).toBeVisible()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')
  await page.unroute('**/api/v1/orders/resolve')
  await page.getByRole('button', { name: 'Retry' }).click()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('11')
  await page.getByLabel('Quantity of Protective gloves').fill('10')
})

test('the draft survives a reload', async () => {
  await page.reload()
  await expect(sizeOf('Safety shoes')).toHaveText('42')
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')
})

test('the draft survives a closed tab, for the same user only', async ({ browser }) => {
  // A new tab is signed in already, and the draft stays on the device for this user.
  const tab = await page.context().newPage()
  await tab.goto('/')
  await expect(tab.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await tab.goto('/orders/new')
  await expect(tab.getByLabel('Quantity of Protective gloves')).toHaveValue('10')
  await tab.close()
  // Another browser (another device) starts empty.
  const other = await (await browser.newContext()).newPage()
  await other.goto(webURL + '/')
  await other.getByLabel('Email').fill(admin.email)
  await other.getByLabel(/^Password/).fill(admin.password)
  // On this device the Administrator has no phone at hand: one of the recovery codes signs in instead.
  await signInWith(other, admin.email, { recoveryCode: true })
  await expect(other).toHaveURL(/\/apps\/$/)
  await other.goto(webURL + '/orders/new')
  await expect(other.getByText('No items yet.')).toBeVisible()
  await other.context().close()
})

test('Mark as Ordered creates the ORDERED record after a review', async () => {
  // The review lists each line with its size and the total, and changes nothing until confirmed.
  await reviewButton().click()
  const review = page.getByRole('dialog', { name: 'Review order' })
  await expect(review).toContainText('Ona Kazlauskienė')
  await expect(review.getByRole('listitem').filter({ hasText: 'Safety shoes' })).toContainText('42')
  await expect(review).toContainText('€114.98') // 39.99 + 49.99 + 10 × 2.50
  // The supplier message is copied from here, with nothing added under the button.
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await review.getByRole('button', { name: 'Copy for WhatsApp' }).click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('Ona Kazlauskienė')
  await expect(review.getByText('Copied.')).toHaveCount(0)
  await expect(review.getByRole('link', { name: /^Open / })).toHaveCount(0)
  await page.context().clearPermissions()
  await expect(page.getByRole('complementary', { name: 'Order summary' }).getByRole('button', { name: 'Copy for WhatsApp' })).toHaveCount(0)
  // Nothing to choose about the confirmation link: every new order gets one.
  await expect(review.getByRole('checkbox')).toHaveCount(0)
  await review.getByRole('button', { name: 'Close' }).click()
  await expect(sizeOf('Safety shoes')).toHaveText('42')

  await markAsOrdered()
  const heading = page.getByText(/Order WE-\d{6} is ordered/)
  await expect(heading).toBeVisible()
  recordNumber = /WE-\d{6}/.exec((await heading.textContent()) ?? '')![0]
  // When it was ordered, as every date shows: in the organisation's time zone, written one way.
  await expect(page.getByText(/prepared by .* · \d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)).toBeVisible()
  await expect(page.getByText('€114.98')).toBeVisible()
  // The next step is the employee's confirmation: the link is ready to send.
  await expect(page.getByLabel('Confirmation link')).toHaveValue(/\/confirm\/[\w-]{40,}$/)
  await expect(page.getByRole('button', { name: 'Share link via WhatsApp' })).toBeVisible()
  // The supplier message was the review's: the ordered screen has no Copy for WhatsApp.
  await expect(page.getByRole('button', { name: 'Copy for WhatsApp' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Send confirmation link' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Print Record' })).toBeVisible()
  await page.getByRole('button', { name: 'Start a new order' }).click()
  await expect(reviewButton()).toBeDisabled()
})

test('Orders shows it ORDERED with the ORDERED actions', async () => {
  await openTab('Orders')
  // The sidebar's first link is New order, above Dashboard; the screen once called History has Create Order too, as Employees has Add New Employee.
  const sidebarLinks = page.getByRole('navigation', { name: 'Main' }).getByRole('link')
  await expect(sidebarLinks.first()).toHaveAccessibleName('New order')
  await expect(sidebarLinks.nth(1)).toHaveAccessibleName('Dashboard')
  await sidebarLinks.first().click()
  await expect(page).toHaveURL(/\/orders\/new$/)
  await expect(sidebarLinks.first()).toHaveAttribute('aria-current', 'page')
  await page.goBack()
  const create = page.getByRole('main').getByRole('link', { name: 'Create Order' })
  await create.click()
  await expect(page).toHaveURL(/\/orders\/new$/)
  await page.goBack()
  // The navigation counts the orders waiting for confirmation.
  const mainNav = page.getByRole('navigation', { name: 'Main' })
  await expect(mainNav.getByRole('link', { name: 'Orders (1 waiting for confirmation)' })).toBeVisible()
  // In the sidebar, Workwear closed shows the count Orders shows under it.
  const workwear = mainNav.getByRole('button', { name: /^Workwear/ })
  await expect(workwear).toHaveAccessibleName('Workwear')
  await workwear.click()
  await expect(workwear).toHaveAccessibleName('Workwear (1 waiting for confirmation)')
  await workwear.click()
  await expect(workwear).toHaveAccessibleName('Workwear')
  // The sidebar lists Employees below Company Assets (the bar and the rail keep it after Orders).
  const assets = await mainNav.getByText('Company Assets', { exact: true }).filter({ visible: true }).boundingBox()
  const employees = await mainNav.getByRole('link', { name: 'People', exact: true }).boundingBox()
  expect(employees!.y, 'People below Company Assets in the sidebar').toBeGreaterThan(assets!.y)
  // The status tabs count what is waiting and what was given.
  await expect(page.getByRole('button', { name: 'Ordered 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Given 0' })).toBeVisible()
  const row = page.getByRole('row', { name: new RegExp(recordNumber) })
  await expect(row).toContainText('Ordered')
  await expect(row).toContainText(/Today|Yesterday/) // when it was ordered, relative (run across midnight, yesterday)

  // The row opens the order at its own address, beside the list, with its items and ORDERED actions.
  const order = await openOrder(recordNumber)
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}$/)
  await expect(order.getByRole('cell', { name: 'Safety shoes S3 SRC', exact: true })).toBeVisible()
  // The employee's confirmation is on the order itself: electronic, at the counter, or on paper.
  for (const name of ['Create confirmation link', 'Print Order', 'Mark as Signed & Given']) {
    await expect(order.getByRole('button', { name, exact: true })).toBeVisible()
  }
  await expect(order.getByRole('button', { name: 'Hand over now' })).toHaveCount(HAND_OVER_NOW ? 1 : 0)
  // Ordered, not yet Given: no Confirmed fact, and the status badge says Ordered.
  await expect(order.locator('header').getByText('Ordered', { exact: true })).toBeVisible()
  await expect(order.getByRole('definition').filter({ hasText: 'Electronically' })).toHaveCount(0)
  await expect(order.getByRole('button', { name: 'Open Employee Confirmation' })).toHaveCount(0)
  await expect(order.getByRole('button', { name: 'View Order' })).toHaveCount(0)
  // The supplier message again, under ⋯ in every state: copied, with nothing added to the pane.
  await expect(order.getByRole('button', { name: 'Copy for WhatsApp' })).toHaveCount(0)
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await order.getByRole('button', { name: `More actions for ${recordNumber}` }).click()
  await page.getByRole('menuitem', { name: 'Copy for WhatsApp' }).click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain(`Workwear order ${recordNumber}`)
  await expect(order.getByText('Copied.')).toHaveCount(0)
  await expect(order.getByRole('link', { name: /^Open / })).toHaveCount(0)
  await page.context().clearPermissions()
})

test('Create confirmation link shows the link on the order', async () => {
  const order = page.getByRole('complementary', { name: 'Order' })
  // Mark as Ordered made a link already: the order says so, and a new one asks first, as it stops that one (S11).
  await expect(order.getByText(/^Made .+ · not opened yet$/)).toBeVisible()
  page.once('dialog', (d) => {
    expect(d.message()).toMatch(/^The link made .+ stops working/)
    void d.accept()
  })
  await order.getByRole('button', { name: 'Create confirmation link' }).click()
  const link = order.getByRole('textbox', { name: 'Confirmation link' })
  await expect(link).toHaveValue(/\/confirm\/[\w-]{40,}$/)
  confirmationURL = await link.inputValue()
  // Right below, under a Confirmation link disclosure that hides and shows that same link
  // (another would replace it), so Create confirmation link is gone.
  await expect(order.getByRole('button', { name: 'Create confirmation link' })).toHaveCount(0)
  const toggle = order.getByRole('button', { name: 'Confirmation link', exact: true })
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(link).toBeHidden()
  await toggle.click()
  await expect(link).toHaveValue(confirmationURL)
  // The fact now tells of the new link (S11).
  await expect(order.getByText(/^Made .+ · not opened yet$/)).toBeVisible()
  // Back later the link is not shown again; making another asks first, as the employee may have this one.
  await page.reload()
  await expect(order.getByText(/^Made .+ · not opened yet$/)).toBeVisible()
  page.once('dialog', (d) => {
    expect(d.message()).toMatch(/^The link made .+ stops working/)
    void d.dismiss()
  })
  await order.getByRole('button', { name: 'Create confirmation link' }).click()
  await expect(link).toHaveCount(0)
})

test('the employee confirms on the public page; a second confirmation is a no-op', async ({ browser }) => {
  // A fresh context: no staff session, as on the employee's phone.
  const ctx = await browser.newContext()
  const employee = await ctx.newPage()
  await employee.goto(confirmationURL)
  await expect(employee.getByRole('navigation')).toHaveCount(0)
  // First what is asked, in plain words, the items and the statement agreed to; the full record is one tap away.
  await expect(employee.getByRole('heading', { name: 'Ona, please confirm you received 3 items' })).toBeVisible()
  await expect(employee.getByText(/^Order WE-\d{6} · from /)).toBeVisible()
  const items = employee.getByRole('list', { name: 'Items' })
  await expect(items.getByRole('listitem')).toHaveCount(3)
  // Each line's quantity, unit price and amount, and the total, as on the record.
  await expect(items.getByRole('listitem').filter({ hasText: 'gloves' })).toContainText('10 × €2.50')
  await expect(items.getByRole('listitem').filter({ hasText: 'gloves' })).toContainText('€25.00')
  await expect(employee.getByText('Total', { exact: true })).toBeVisible()
  await expect(employee.getByText('€114.98', { exact: true })).toBeVisible()
  await expect(employee.getByText('What you confirm')).toBeVisible()
  // A new order carries the current wording (2026-09-v2).
  await expect(employee.getByText('I confirm receipt of the listed items in the stated sizes and quantities', { exact: false })).toBeVisible()
  await expect(employee.getByText('Items Given Record / Акт выдачи')).toHaveCount(0)
  await employee.getByRole('button', { name: 'View full record (EN / RU)' }).click()
  await expect(employee.getByText('Items Given Record / Акт выдачи')).toBeVisible()
  await expect(employee.getByText('Подтверждение получения')).toBeVisible()
  await expect(employee.getByText('Confirmation of receipt')).toBeVisible()

  // EN / RU changes the interface wording; the record stays bilingual.
  await employee.getByRole('button', { name: 'Русский' }).click()
  await expect(employee.getByRole('heading', { name: 'Ona, пожалуйста, подтвердите получение 3 предметов' })).toBeVisible()
  await expect(employee.getByText('Итого', { exact: true })).toBeVisible()
  await expect(employee.getByRole('button', { name: 'Подтвердить получение' })).toBeDisabled()
  await expect(employee.getByText('Items Given Record / Акт выдачи')).toBeVisible()
  await employee.getByRole('button', { name: 'English' }).click()

  const confirm = employee.getByRole('button', { name: 'Confirm receipt' })
  // The consent is pinned to the bottom of the screen: in reach with the whole record open.
  await expect(confirm).toBeInViewport()
  await expect(confirm).toBeDisabled()
  await employee.getByRole('checkbox').check()
  await confirm.click()
  await expect(employee.getByRole('heading', { name: 'Receipt confirmed' })).toBeVisible()
  await expect(employee.getByText(/WE-\d{6} is recorded as given on .+ at \d\d:\d\d\. You can close this page\./)).toBeVisible()

  await employee.reload()
  await expect(employee.getByRole('heading', { name: 'Receipt confirmed' })).toBeVisible()
  await expect(employee.getByRole('button', { name: 'Confirm receipt' })).toHaveCount(0)
  await employee.getByRole('button', { name: 'View record' }).click()
  await expect(employee.getByText(/Confirmed electronically by/)).toBeVisible()

  // §7: an unknown or revoked link asks for a new one.
  await employee.goto(confirmationURL.replace(/[\w-]+$/, 'not-a-valid-token'))
  await expect(employee.getByText('Please ask for a new confirmation link.', { exact: false })).toBeVisible()
  await ctx.close()
})

test('Orders shows it GIVEN with the GIVEN actions', async () => {
  // The order's address still opens it after a reload.
  await page.reload()
  let order = page.getByRole('complementary', { name: 'Order' })
  await expect(order).toContainText(recordNumber)
  await order.getByRole('button', { name: 'Close order' }).click()
  await page.getByRole('button', { name: /^Given/ }).click()
  const row = page.getByRole('row', { name: new RegExp(recordNumber) })
  await expect(row).toContainText('Given')
  // Orders has no Usage time column; the employee's Items given shows it.
  await expect(page.getByRole('columnheader', { name: 'Usage time' })).toHaveCount(0)
  order = await openOrder(recordNumber)
  await expect(order.getByRole('definition').filter({ hasText: 'Electronically' })).toBeVisible()
  for (const name of ['Create confirmation link', 'Hand over now', 'Mark as Signed & Given']) {
    await expect(order.getByRole('button', { name, exact: true })).toHaveCount(0)
  }
  // Given, done, a green badge at the top however it was confirmed; no button for it.
  await expect(order.locator('header').getByText('Given', { exact: true })).toBeVisible()
  await expect(order.getByRole('button', { name: 'Given', exact: true })).toHaveCount(0)
  await expect(order.getByRole('button', { name: 'View Order' })).toBeVisible()
  await expect(order.getByRole('button', { name: 'Print Order' })).toBeVisible()
  // Copy for WhatsApp is under ⋯ on a given order too; no WhatsApp button of its own.
  await expect(order.getByRole('button', { name: /WhatsApp/ })).toHaveCount(0)
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await order.getByRole('button', { name: `More actions for ${recordNumber}` }).click()
  await page.getByRole('menuitem', { name: 'Copy for WhatsApp' }).click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain(`Workwear order ${recordNumber}`)
  await page.context().clearPermissions()
  // Its Changes are closed at first and open to show its steps.
  const changes = order.getByRole('button', { name: 'Changes', exact: true })
  await expect(changes).toHaveAttribute('aria-expanded', 'false')
  await expect(order.getByText('Marked as ordered')).toHaveCount(0)
  await changes.click()
  await expect(changes).toHaveAttribute('aria-expanded', 'true')
  await expect(order.getByText('Marked as ordered')).toBeVisible()
  // What Changes are is behind the ⓘ beside the heading, as on every record, not under it.
  await expect(order.getByRole('button', { name: 'About Changes' })).toBeVisible()
  await expect(order.getByText('Who changed this record and when').filter({ visible: true })).toHaveCount(0)
})

test('Orders: the Date filter\'s periods; Custom range opens From and To over it, taking only real dates in the language\'s one form', async () => {
  const filters = page.getByRole('region', { name: 'Filters' })
  // A record number read out on the phone finds its order, however it is typed; anything else is refused on the field.
  const recordField = filters.getByRole('textbox', { name: 'Record number' })
  await recordField.fill(String(Number(recordNumber.slice(3))))
  await expect(page.getByRole('row').filter({ hasText: /WE-\d{6}/ })).toHaveCount(1)
  await expect(page.getByRole('row', { name: new RegExp(recordNumber) })).toBeVisible()
  await recordField.fill('abc')
  await expect(filters.getByText('Type a record number, such as WE-000004 or 4.')).toBeVisible()
  await recordField.fill('')
  await expect(filters.getByText('Type a record number, such as WE-000004 or 4.')).toHaveCount(0)
  const period = filters.getByRole('combobox', { name: 'Date' })
  const panel = page.getByRole('dialog', { name: 'Custom range' })
  const from = panel.getByRole('textbox', { name: 'From' })
  const to = panel.getByRole('textbox', { name: 'To' })
  const apply = panel.getByRole('button', { name: 'Apply' })
  const row = page.getByRole('row', { name: new RegExp(recordNumber) })
  const list = page.getByRole('listbox', { name: 'Date' })
  // The field opens its own list (no native select), over itself, the choice ticked and in focus.
  const pick = async (label: string) => {
    await period.click()
    await list.getByRole('option', { name: label, exact: true }).click()
  }
  const listed = async (labels: string[], chosen: string) => {
    await period.click()
    await expect(list.getByRole('option')).toHaveText(labels)
    await expect(list.getByRole('option', { selected: true })).toHaveText(chosen)
    await expect(list.getByRole('option', { selected: true })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(list).toHaveCount(0)
  }
  const custom = async () => {
    await pick('Custom range…')
    await expect(from).toBeFocused()
  }
  // The status tabs say what each counts, as SIM Cards' tabs do: a tooltip, and the same words as the tab's description.
  const orderedTab = page.getByRole('group', { name: 'Status' }).getByRole('button', { name: /^Ordered/ })
  await expect(orderedTab).toHaveAccessibleDescription(/has not confirmed receiving yet\..*more than 14 days is marked in red\./)
  await orderedTab.hover()
  await expect(page.locator('[data-slot=tooltip-content]')).toContainText('A wait of more than 14 days is marked in red.')
  await page.mouse.move(0, 0)
  await expect(page.locator('[data-slot=tooltip-content]')).toHaveCount(0)
  // All dates at first; the order, placed today, is in the last 7 days and this month, not the previous one.
  await expect(period).toHaveText('All dates')
  await listed(['All dates', 'Last 7 days', 'This month', 'Previous month', 'Custom range…'], 'All dates')
  for (const [choice, shown] of [['Last 7 days', 1], ['This month', 1], ['Previous month', 0]] as const) {
    await pick(choice)
    await expect(period).toHaveText(choice)
    await expect(row).toHaveCount(shown)
  }
  // By keyboard too: an arrow opens the list, the arrows move, Enter chooses.
  await period.focus()
  await page.keyboard.press('ArrowDown')
  await expect(list.getByRole('option', { name: 'Previous month' })).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('Enter')
  await expect(period).toHaveText('This month')
  await expect(period).toBeFocused()
  await pick('Previous month')
  // Custom range opens From and To over the select, in its place and as wide, as one control opened,
  // starting from the period shown; its head row closes it, and Cancel changes nothing.
  await custom()
  const [onSelect, onPanel] = [await period.boundingBox(), await panel.boundingBox()]
  expect(Math.round(onPanel!.x), 'the panel starts where the select does').toBe(Math.round(onSelect!.x))
  expect(Math.round(onPanel!.y)).toBe(Math.round(onSelect!.y))
  expect(Math.round(onPanel!.width), 'the panel is as wide as the select').toBe(Math.round(onSelect!.width))
  await panel.getByRole('button', { name: 'Custom range…' }).click()
  await expect(panel).toHaveCount(0)
  await expect(period).toBeFocused()
  await custom()
  const [prevFrom, prevTo] = [await from.inputValue(), await to.inputValue()]
  expect(prevFrom).toMatch(/^\d{4}-\d{2}-01$/)
  await panel.getByRole('button', { name: 'Cancel' }).click()
  await expect(panel).toHaveCount(0)
  await expect(period).toHaveText('Previous month')
  // Apply: the range becomes the select's choice, before Custom range…, and filters the list.
  await custom()
  await from.fill('2000-01-01')
  await apply.click()
  await expect(panel).toHaveCount(0)
  await expect(period).toHaveText(`2000-01-01 – ${prevTo}`)
  await listed(['All dates', 'Last 7 days', 'This month', 'Previous month', `2000-01-01 – ${prevTo}`, 'Custom range…'], `2000-01-01 – ${prevTo}`)
  await expect(row).toHaveCount(0)
  // Choosing it again opens the range applied; one day alone is a range too, and Enter applies.
  await custom()
  await expect(from).toHaveValue('2000-01-01')
  await to.fill('')
  await to.press('Enter')
  await expect(panel).toHaveCount(0)
  await expect(period).toHaveText('From 2000-01-01')
  await expect(row).toBeVisible()
  // Not a day: refused with the form to type, and Apply waits until it is put right; Escape leaves the filter.
  await custom()
  await expect(from).toHaveAttribute('placeholder', 'YYYY-MM-DD')
  await from.fill('2026.02.30')
  await from.blur()
  await expect(panel.getByRole('alert').filter({ hasText: /^Not a date\. Type it as \d{4}-\d{2}-\d{2}\.$/ })).toBeVisible()
  await expect(from).toHaveAttribute('aria-invalid', 'true')
  await expect(apply).toBeDisabled()
  // A date in another order, or eight digits, is read and written in English's form.
  await from.fill('01.01.2000')
  await from.blur()
  await expect(from).toHaveValue('2000-01-01')
  await expect(panel.getByText(/^Not a date/)).toHaveCount(0)
  await to.fill('19991231')
  await to.blur()
  await expect(to).toHaveValue('1999-12-31')
  await expect(panel.getByRole('alert').filter({ hasText: 'From must not be after To.' })).toBeVisible()
  await expect(apply).toBeDisabled()
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(period).toHaveText('From 2000-01-01')
  // Typed into an empty field, a date starts in the current year; another year can be typed over it.
  const year = new Date().getFullYear()
  await custom()
  await from.fill('')
  await from.pressSequentially('0101')
  await expect(from).toHaveValue(`${year}-01-01`)
  await to.pressSequentially('20991231')
  await expect(to).toHaveValue('2099-12-31')
  // Or picked from the calendar, in the language's month and weekday names; days past a limit are not offered,
  // and the calendar closes on its own, leaving the range open.
  const first = new Date(year, new Date().getMonth(), 1)
  const month = String(first.getMonth() + 1).padStart(2, '0')
  const firstName = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' }).format(first)
  await from.fill(`${year}-${month}-02`)
  await to.fill('')
  await panel.getByRole('button', { name: 'Choose from a calendar' }).nth(1).click()
  const calendar = page.locator('[data-slot=calendar]')
  await expect(calendar.locator('th').first()).toHaveText('Mo')
  await expect(calendar.getByRole('button', { name: new RegExp(`\\b${firstName}\\b`) })).toBeDisabled()
  await page.keyboard.press('Escape')
  await expect(calendar).toHaveCount(0)
  await expect(panel).toBeVisible()
  await from.fill('')
  await panel.getByRole('button', { name: 'Choose from a calendar' }).first().click()
  await calendar.getByRole('button', { name: new RegExp(`\\b${firstName}\\b`) }).click()
  await expect(calendar).toHaveCount(0)
  await expect(from).toHaveValue(`${year}-${month}-01`)
  await apply.click()
  await expect(period).toHaveText(`From ${year}-${month}-01`)
  // Clear filters returns to All dates.
  await filters.getByRole('button', { name: 'Clear filters' }).click()
  await expect(period).toHaveText('All dates')
  await expect(row).toBeVisible()
})

test('a later price change does not alter the stored record', async () => {
  await openTab('Item Catalogue')
  await page.getByRole('row', { name: /Safety shoes/ }).getByRole('button', { name: 'Edit' }).click()
  // Its picture was guessed from its name when it was added.
  await expect(page.getByRole('dialog').getByRole('radio', { name: 'Shoes' })).toBeChecked()
  // The purchase price is optional; the record never shows it.
  await page.getByRole('dialog').getByLabel('Purchase price (€)').fill('41.00')
  await page.getByRole('dialog').getByLabel('Price (€)', { exact: true }).fill('59.99')
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row', { name: /Safety shoes/ })).toContainText('€59.99')

  await openTab('Orders')
  // The list keeps its place across the record: the Given tab chosen here is still chosen on the way back.
  const statusTabs = page.getByRole('group', { name: 'Status', exact: true })
  await statusTabs.getByRole('button', { name: /^Given/ }).click()
  await expect(statusTabs.getByRole('button', { name: /^Given/ })).toHaveAttribute('aria-pressed', 'true')
  await (await openOrder(recordNumber)).getByRole('button', { name: 'View Order' }).click()
  await expect(page.getByText('Items Given Record / Акт выдачи')).toBeVisible()
  await expect(page.getByRole('cell', { name: '€49.99' }).first()).toBeVisible()
  await expect(page.getByText('€59.99')).toHaveCount(0)
  await expect(page.getByText('€41.00')).toHaveCount(0)
  await expect(page.getByText(/Confirmed electronically by/)).toBeVisible()
  // A printed document writes its dates one way in every language.
  await expect(page.getByText(/Confirmed electronically by/)).toContainText(/ on \d{4} \d{2} \d{2} \d{2}:\d{2}\.$/)
})

test('Print Record opens the print dialog; the record prints on one A4 page', async () => {
  await page.getByRole('button', { name: 'Print Record' }).click()
  await expect.poll(() => page.evaluate(() => (window as unknown as { __printed?: number }).__printed ?? 0)).toBeGreaterThan(0)
  // Printed from a desktop window: the hidden navigation must not leave the record in its narrow column.
  const pdf = (await page.pdf({ format: 'A4', preferCSSPageSize: true })).toString('latin1')
  expect(pdf.match(/\/Type\s*\/Page[^s]/g)?.length, 'pages printed').toBe(1)
  // On paper the name line is filled in from the record; the employee signs and dates it.
  await page.emulateMedia({ media: 'print' })
  const nameLine = page.getByText('Employee name and surname / Имя и фамилия работника').locator('..')
  await expect(nameLine).toContainText('Ona Kazlauskienė')
  await page.emulateMedia({ media: null })
  // Back to Orders, the list is as it was left before View Order: the Given tab still chosen.
  await page.getByRole('button', { name: 'Back', exact: true }).click()
  await expect(page.getByRole('group', { name: 'Status', exact: true }).getByRole('button', { name: /^Given/ })).toHaveAttribute('aria-pressed', 'true')
  // Opened afresh, from the navigation, it starts on All again.
  await openTab('Dashboard')
  await openTab('Orders')
  await expect(page.getByRole('group', { name: 'Status', exact: true }).getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')
})

test('paper confirmation: a second order signed on paper', async () => {
  await openTab('Create Order')
  await page.getByRole('combobox', { name: 'Assigned to' }).click()
  await page.getByRole('combobox', { name: 'Assigned to' }).fill('Kazlausk')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  // The shoe size saved earlier is now her default.
  await addItem('shoes', /^Safety shoes/)
  await expect(sizeOf('Safety shoes')).toHaveText('42')
  await expect(page.getByRole('complementary', { name: 'Order summary' })).toContainText(`Last order ${recordNumber}`)
  // It gets its confirmation link like every new order, though it is signed on paper below.
  await markAsOrdered()
  const heading = page.getByText(/Order WE-\d{6} is ordered/)
  paperRecord = /WE-\d{6}/.exec((await heading.textContent()) ?? '')![0]
  await expect(page.getByLabel('Confirmation link')).toHaveValue(/\/confirm\/[\w-]{40,}$/)
  await expect(page.getByRole('button', { name: 'Send confirmation link' })).toHaveCount(0)
  // The new order was placed at the new price.
  await expect(page.getByRole('cell', { name: '€59.99' }).first()).toBeVisible()

  await openTab('Orders')
  const order = await openOrder(paperRecord)
  page.once('dialog', (d) => void d.accept())
  await order.getByRole('button', { name: 'Mark as Signed & Given' }).click()
  // In the details: Changes, left open by an earlier step, say On paper too once they load.
  await expect(order.getByLabel('Order details').getByRole('definition').filter({ hasText: 'On paper' })).toBeVisible()
  await expect(order.locator('header').getByText('Given', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Ordered 0' })).toBeVisible()
})

test('Item page: price history and the orders that hold the item', async () => {
  await openTab('Item Catalogue')
  await page.getByRole('link', { name: 'Safety shoes' }).click()
  await expect(page.getByRole('heading', { name: 'Safety shoes' })).toBeVisible()
  // Price history is closed at first, its count beside the title; its heading opens it.
  const priceHistory = page.getByRole('button', { name: /^Price history/ })
  await expect(priceHistory).toHaveAttribute('aria-expanded', 'false')
  await expect(priceHistory).toHaveText(/^Price history\s*2$/)
  await openSection(/^Price history/)
  // The change made earlier, newest first, then the price it was added at.
  // The price is the figure on the right; a first purchase price follows the date.
  const steps = page.getByRole('list', { name: 'Price history' }).getByRole('listitem')
  await expect(steps).toHaveCount(2)
  await expect(steps.first()).toContainText('Prices changed')
  await expect(steps.first()).toContainText('purchase price €41.00')
  await expect(steps.first()).toContainText('€49.99 → €59.99')
  await expect(steps.first()).toContainText('+20%')
  await expect(steps.last()).toContainText('Added')
  await expect(steps.last()).toContainText('€49.99')
  // What Orders and Item Sets hold is behind the ⓘ beside each heading, not under it:
  // pointing at it opens it, and so does a click, which keeps it open until Escape.
  const tip = (text: string) => page.locator('[data-slot=popover-content]').filter({ hasText: text })
  await expect(page.getByText(/^Orders with this item/).filter({ visible: true })).toHaveCount(0)
  await expect(page.getByText(/^Sets that add this item/).filter({ visible: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'About Orders' }).hover()
  await expect(tip('Orders with this item, newest activity first')).toBeVisible()
  await page.mouse.move(0, 0)
  await expect(tip('Orders with this item')).toBeHidden()
  await page.getByRole('button', { name: 'About Item Sets' }).click()
  await expect(tip('Sets that add this item when applied in Create Order')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(tip('Sets that add this item')).toBeHidden()
  // Each order at the price it was placed at: the paper order at the new one. Orders opens from its heading, which counts them.
  await expect(page.getByRole('button', { name: /^Orders\s*\d+$/ })).toHaveText(/^Orders\s*2$/)
  await openSection(/^Orders\s*\d+$/)
  await expect(page.getByText('2 orders: 2 given, 0 on order.')).toBeVisible()
  // Two lines an order, ruled apart: the record, status and price; then who, when, the size and how many.
  const itemOrders = page.getByRole('list', { name: 'Orders' }).getByRole('listitem')
  await expect(itemOrders.filter({ hasText: paperRecord })).toContainText('€59.99')
  await expect(itemOrders.filter({ hasText: recordNumber })).toContainText('€49.99')
  await expect(itemOrders.filter({ hasText: recordNumber })).toContainText('Ona Kazlauskienė')
  await expect(itemOrders.filter({ hasText: recordNumber })).toContainText('Size 42')
  await expect(itemOrders.filter({ hasText: recordNumber })).toContainText('× 1')
  await page.getByRole('link', { name: `Receipt ${recordNumber}` }).click()
  await expect(page).toHaveURL(new RegExp(`/orders/[^/]+/record$`))
})

test('Audit log: who changed a price, when and where; the item\'s Changes say the same', async () => {
  // The item's own page lists its changes, newest first, once its closed Changes are opened.
  await openTab('Item Catalogue')
  await page.getByRole('link', { name: 'Safety shoes' }).click()
  const region = page.getByRole('region', { name: 'Changes' })
  const toggle = region.getByRole('button', { name: 'Changes', exact: true })
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await toggle.click()
  // What Changes are is behind the ⓘ beside the heading, not under it: pointing at it, or a click, opens it.
  await expect(region.getByText('Who changed this record and when').filter({ visible: true })).toHaveCount(0)
  const aboutChanges = page.locator('[data-slot=popover-content]').filter({ hasText: 'Who changed this record and when, newest first.' })
  await region.getByRole('button', { name: 'About Changes' }).hover()
  await expect(aboutChanges).toBeVisible()
  await page.mouse.move(0, 0)
  await expect(aboutChanges).toBeHidden()
  await region.getByRole('button', { name: 'About Changes' }).click()
  await expect(aboutChanges).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(aboutChanges).toBeHidden()
  const changes = region.getByRole('listitem')
  await expect(changes.first()).toContainText('Price changed')
  await expect(changes.first()).toContainText('€49.99 → €59.99')
  await expect(changes.first()).toContainText(admin.name)
  await expect(changes.last()).toContainText('Item added')

  // Administration's Audit log, filtered to price changes in the Item Catalogue.
  await openTab('Audit log')
  await expect(page.getByRole('heading', { name: 'Audit log', exact: true })).toBeVisible()
  // Every area is offered, Company Assets too, each narrowing Change to its own events.
  await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Company Assets' })
  await expect(page.getByRole('combobox', { name: 'Change' }).locator('option', { hasText: 'Asset added' })).toHaveCount(1)
  await expect(page.getByRole('combobox', { name: 'Change' }).locator('option', { hasText: 'Price changed' })).toHaveCount(0)
  await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Item Catalogue' })
  await page.getByRole('combobox', { name: 'Change' }).selectOption({ label: 'Price changed' })
  await expect(page).toHaveURL(/\/admin\/audit\?area=catalogue&event=catalogue\.price_changed$/)
  const row = page.getByRole('row', { name: /Price changed.*Safety shoes/ })
  await expect(row).toContainText(admin.name)
  await expect(row).toContainText('Workwear & Equipment')

  // It opens at its own address, with its request's reference and the fields it changed.
  await row.getByRole('link', { name: 'Price changed' }).click()
  await expect(page).toHaveURL(/\/admin\/audit\/[0-9a-f-]{36}\?area=catalogue/)
  const change = page.getByRole('article', { name: 'Change' })
  await expect(change.getByRole('heading', { name: 'Price changed' })).toBeVisible()
  await expect(change).toContainText('Workwear & Equipment')
  await expect(change).toContainText('Reference')
  await expect(change).toContainText('€49.99 → €59.99')
  await expect(change).toContainText('Purchase price')
  // A reload keeps the filters and the open change.
  await page.reload()
  await expect(page.getByRole('article', { name: 'Change' }).getByRole('heading', { name: 'Price changed' })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Area' })).toHaveValue('catalogue')

  // All of that item's changes: the list narrows to the record.
  await page.getByRole('article', { name: 'Change' }).getByRole('button', { name: 'All changes to this record' }).click()
  await expect(page.getByText('Record: Safety shoes')).toBeVisible()
  await expect(page.getByRole('row', { name: /Item added/ })).toBeVisible()
  await page.getByRole('button', { name: 'All records' }).click()
  await expect(page.getByText('Record: Safety shoes')).toHaveCount(0)

  // The seals: no day has ended since the test database was emptied, so none is sealed; Verify checks anyway.
  const seals = page.getByRole('region', { name: 'Seals' })
  await expect(seals).toContainText('No day is sealed yet.')
  await seals.getByRole('button', { name: 'Verify' }).click()
  await expect(seals).toContainText(/Checked \d{4}-\d{2}-\d{2}/)

  // Export: the filtered changes as a CSV file, and the export is itself on the log.
  await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Item Catalogue' })
  await page.getByRole('button', { name: 'Export' }).click()
  const sheet = page.getByRole('dialog', { name: 'Export the Audit log' })
  const downloading = page.waitForEvent('download')
  await sheet.getByRole('button', { name: 'Download' }).click()
  const file = await downloading
  expect(file.suggestedFilename()).toMatch(/^audit-log-\d{4}-\d{2}-\d{2}-\d{4}-\d{2}-\d{2}\.csv$/)
  const csv = await new Response(await file.createReadStream() as unknown as ReadableStream).text()
  expect(csv.split('\n')[0]).toBe('occurred_at,event,area,entity_type,entity_id,entity_label,entity_deleted,actor_id,actor_name,source,request_id,session_id,before,after,id')
  expect(csv).toContain('catalogue.price_changed')
  expect(csv).not.toContain('employee.created')
  await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Audit log' })
  await expect(page.getByRole('row', { name: /Audit log exported/ })).toContainText(admin.name)
})

test('Qualifications topology: an administrator edits a draft item by item, Check draft holds back a problem, Publish makes version 2, and the staff card offers it', async () => {
  // ADR 0011, WARE-80: one shared draft, changed item by item; published versions never change.
  await openTab('Qualifications topology')
  await expect(page.getByRole('heading', { name: 'Qualifications topology', level: 1 })).toBeVisible()
  await expect(page.getByLabel('Version')).toHaveValue('1')
  await page.getByRole('button', { name: 'Edit draft' }).click()
  await expect(page.getByText('Draft 2', { exact: true })).toBeVisible()
  await expect(page.getByText('Shared draft · 0 changes since version 1')).toBeVisible()
  // Items are chosen in the outline here; the canvas is drawn in the manager's step.
  await page.getByRole('group', { name: 'Show as' }).getByRole('button', { name: 'Outline', exact: true }).click()
  const outline = page.getByRole('region', { name: 'Outline' })
  const check = page.getByRole('region', { name: 'Check draft' })
  const changes = page.getByRole('region', { name: /^Changes in this draft/ })
  await expect(changes.getByRole('heading')).toHaveText('Changes in this draft (0)')

  // A new tag in Positions: its code follows the English label; it is chosen at once, marked New.
  await outline.getByRole('button', { name: 'Positions', exact: true }).click()
  await page.getByRole('region', { name: 'Positions', exact: true }).getByRole('button', { name: 'New tag…' }).click()
  const newTag = page.getByRole('dialog', { name: 'New tag in Positions' })
  await newTag.getByLabel('English label').fill('Scaffolder')
  await expect(newTag.getByLabel('Code')).toHaveValue('scaffolder')
  await newTag.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(newTag).toHaveCount(0)
  await expect(outline.getByRole('button', { name: 'Scaffolder', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(changes.getByRole('heading')).toHaveText('Changes in this draft (2)')
  await expect(changes.getByRole('listitem').filter({ hasText: 'Scaffolder' })).toContainText('Shows on the card and in the filters; nobody holds it yet.')
  // Positions lists it among its tags: a change of its own.
  await expect(changes.getByRole('listitem').filter({ hasText: 'Positions' })).toContainText(/Links changed\s*Positions\s*tags/)

  // A published tag changed: its description, saved in the draft as Edited.
  await outline.getByRole('button', { name: 'Pipefitter', exact: true }).click()
  const pipefitter = page.getByRole('region', { name: 'Pipefitter', exact: true })
  await pipefitter.getByLabel('Description in English').fill('Fits and joins pipes from the drawings.')
  await pipefitter.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(changes.getByRole('heading')).toHaveText('Changes in this draft (3)')
  await expect(changes.getByRole('listitem').filter({ hasText: 'Pipefitter' })).toContainText(/Edited\s*Pipefitter\s*description/)
  await expect(page.getByText('Shared draft · 3 changes since version 1')).toBeVisible()

  // An empty top-level group is a problem Check draft names, and Publish… refuses until it is fixed.
  await page.getByRole('button', { name: 'New top-level group…' }).click()
  const newGroup = page.getByRole('dialog', { name: 'New group' })
  await expect(newGroup).toContainText('Top level, always on the card')
  await newGroup.getByLabel('English label').fill('Certificates')
  await newGroup.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(newGroup).toHaveCount(0)
  await expect(check.getByRole('alert')).toHaveText('Check draft finds 1 problem: fix it before publishing.')
  await expect(check).toContainText('The group has neither tags nor groups.')
  await page.getByRole('button', { name: 'Publish…' }).click()
  let publish = page.getByRole('dialog', { name: 'Publish draft 2 as version 2?' })
  await expect(publish.getByRole('alert')).toHaveText('Check draft finds problems: fix them first.')
  await expect(publish.getByRole('button', { name: 'Publish version 2' })).toBeDisabled()
  await publish.getByRole('button', { name: 'Cancel' }).click()
  await expect(publish).toHaveCount(0)
  // New in this draft, so nobody holds it: Delete…, after asking.
  let asked = ''
  page.once('dialog', (d) => {
    asked = d.message()
    void d.accept()
  })
  await page.getByRole('region', { name: 'Certificates', exact: true }).getByRole('button', { name: 'Delete…' }).click()
  await expect.poll(() => asked).toBe('Delete Certificates? It is new in this draft, so nobody holds it.')
  await expect(outline.getByRole('button', { name: 'Certificates', exact: true })).toHaveCount(0)
  await expect(check).toContainText('Check draft finds nothing: the draft can be published.')

  // Publish…: each change and what it does to people, then version 2.
  await page.getByRole('button', { name: 'Publish…' }).click()
  publish = page.getByRole('dialog', { name: 'Publish draft 2 as version 2?' })
  await expect(publish.getByRole('listitem')).toHaveCount(3)
  await expect(publish).toContainText('No person’s card breaks a rule of this draft.')
  await publish.getByRole('button', { name: 'Publish version 2' }).click()
  await expect(publish).toHaveCount(0)
  await expect(page.getByRole('status').filter({ hasText: 'Version 2 published.' })).toBeVisible()
  await page.getByRole('button', { name: 'Back to Versions' }).click()
  await expect(page.getByLabel('Version')).toHaveValue('2')
  const shown = page.getByRole('region', { name: 'Outline' })
  await expect(shown.getByText('Scaffolder', { exact: true })).toBeVisible()
  await expect(shown.getByText('Fits and joins pipes from the drawings.')).toBeVisible()
  // Version 1 stays readable as it was.
  await page.getByLabel('Version').selectOption('1')
  await expect(page).toHaveURL(/\/admin\/qualifications\/1$/)
  await expect(shown.getByText('Pipefitter', { exact: true })).toBeVisible()
  await expect(shown.getByText('Scaffolder', { exact: true })).toHaveCount(0)
  await expect(shown.getByText('Fits and joins pipes from the drawings.')).toHaveCount(0)
  // Back to the canvas, which the view is kept as on this device: later steps measure the screen as a laptop opens it.
  await page.getByRole('group', { name: 'Show as' }).getByRole('button', { name: 'Canvas', exact: true }).click()
  await expect(page.getByRole('region', { name: 'Topology canvas' }).getByRole('button', { name: 'Pipefitter', exact: true })).toBeVisible()

  // The staff app's Edit Qualifications… builds the card from version 2 at once.
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
  await page.getByRole('button', { name: 'Open page' }).click()
  await page.getByRole('tablist', { name: 'Parts of the record' }).getByRole('tab', { name: /^Qualifications/ }).click()
  await page.getByRole('button', { name: 'Edit Qualifications…' }).click()
  const card = page.getByRole('form', { name: 'Edit Qualifications' })
  await card.getByRole('combobox', { name: 'Add a tag to Positions' }).click()
  await expect(card.getByRole('option', { name: /^Scaffolder/ })).toBeVisible()
  await card.getByRole('button', { name: 'Cancel' }).click()
  await expect(card).toHaveCount(0)
})

test('Edit Qualifications: one box to type tags in, as the picker does; two records stay apart; the card saves and filters; a version published while it is open is shown, not saved', async () => {
  // From People, as a manager reaches it; the topology is version 2 (the step before).
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
  await page.getByRole('button', { name: 'Open page' }).click()
  await page.getByRole('tablist', { name: 'Parts of the record' }).getByRole('tab', { name: /^Qualifications/ }).click()
  await page.getByRole('button', { name: 'Edit Qualifications…' }).click()
  // Edit turns the tab into the picker, in place.
  const card = page.getByRole('form', { name: 'Edit Qualifications' })
  const box = card.getByRole('combobox')
  const choose = async (typed: string) => {
    await box.fill(typed)
    await box.press('Enter')
  }
  const cardNamed = (name: string) => card.getByRole('listitem', { name, exact: true })
  const list = (name: string) => card.getByRole('group', { name: 'Lists' }).getByRole('button', { name, exact: true })

  // The list opens in view, under the fold too, and Save stays in reach, on a phone and on a desktop.
  const desktop = page.viewportSize() ?? { width: 1280, height: 720 }
  for (const size of [{ width: 375, height: 812 }, desktop]) {
    await page.setViewportSize(size)
    await box.click()
    const listed = card.getByRole('listbox', { name: 'Add a tag to Positions' }).getByRole('option')
    await expect(listed.first()).toBeInViewport()
    await expect(card.getByRole('button', { name: 'Save' })).toBeInViewport()
    // In view means clear of the sticky Save and Cancel too, not under them.
    const third = await listed.nth(2).boundingBox()
    const save = await card.getByRole('button', { name: 'Save' }).boundingBox()
    expect(third && save ? third.y + third.height <= save.y : false, `the list clear of Save at ${size.width}px`).toBe(true)
    await box.press('Escape')
    await expect(card).toBeVisible()
  }

  // Two positions: the first is Main; each card offers only its own tags; ↑ makes Steel Fitter Main.
  await choose('pipefitter')
  await expect(box).toHaveAccessibleName('Add a tag to Pipefitter')
  await box.fill('work')
  await expect(card.getByText('No tag matches “work”.')).toBeVisible()
  await box.press('Escape')
  await choose('1st')
  await list('Positions').click()
  await choose('steel')
  await choose('constr')
  await choose('2nd')
  // Enter chose; it never saved the card.
  await expect(card).toBeVisible()
  await expect(cardNamed('Pipefitter (Main)')).toContainText('1st')
  await card.getByRole('button', { name: 'Move Steel Fitter up' }).click()
  await expect(cardNamed('Steel Fitter (Main)')).toContainText('Construction')
  await expect(cardNamed('Pipefitter (Additional)')).toBeVisible()
  // A drag on a desktop does the same: Pipefitter dropped on Steel Fitter is Main; ↑ puts Steel Fitter back.
  await box.press('Escape')
  await cardNamed('Pipefitter (Additional)').locator('[data-drag-handle]').dragTo(cardNamed('Steel Fitter (Main)'))
  await expect(cardNamed('Pipefitter (Main)')).toBeVisible()
  await card.getByRole('button', { name: 'Move Steel Fitter up' }).click()
  await expect(cardNamed('Steel Fitter (Main)')).toBeVisible()

  // Two Welding Capability records, each started by its Process; changing one's Process keeps its Scope and leaves the other.
  await list('Welding Capability').click()
  await choose('tig')
  await expect(card.getByText('Required · TIG › Scope')).toBeVisible()
  await choose('pipe')
  await list('Welding Capability').click()
  await choose('mma')
  await choose('plate')
  await card.getByRole('button', { name: 'TIG', exact: true }).click()
  await choose('mig')
  await expect(cardNamed('MIG/MAG')).toContainText('Pipe')
  await expect(cardNamed('MMA')).toContainText('Plate')
  // Undo last edit steps back to TIG; choosing again makes it MIG/MAG.
  await card.getByRole('button', { name: 'Undo last edit' }).click()
  await expect(cardNamed('TIG')).toContainText('Pipe')
  await choose('mig')
  await card.getByRole('button', { name: 'Save' }).click()
  await expect(card).toHaveCount(0)
  await expect(page.getByText('Ona Kazlauskienė’s qualifications saved.')).toBeVisible()

  // Read again: the right person, Main first, the right records.
  await page.reload()
  const lines = page.getByRole('region', { name: 'Qualifications' })
  await expect(lines).toContainText('Steel Fitter · Main — Construction · Level 2nd')
  await expect(lines).toContainText('Pipefitter · Additional — Level 1st')
  await expect(lines).toContainText('Welding Capability — MIG/MAG · Pipe')
  await expect(lines).toContainText('Welding Capability — MMA · Plate')

  // Cancel keeps nothing.
  await page.getByRole('button', { name: 'Edit Qualifications…' }).click()
  await list('Other Skills').click()
  await choose('hydraulics')
  await card.getByRole('button', { name: 'Cancel' }).click()
  await page.reload()
  await expect(lines).not.toContainText('Hydraulics')

  // The People list: the compact line, and the filter matching Welding Capability inside one record.
  await openTab('People')
  // The table's row and its stacked form both carry it; one is shown.
  await expect(page.getByText('Steel Fitter · Main — Construction · Level 2nd').filter({ visible: true }).first()).toBeVisible()
  // The filter (WARE-90) opens on B - qualification, the picker: each card a condition, joined by OR or AND.
  const ona = page.getByRole('link', { name: 'Ona Kazlauskienė' })
  const filter = page.getByRole('dialog', { name: 'Filter by qualifications' })
  const openFilter = () => page.getByRole('button', { name: /^Qualifications/ }).click()
  const done = () => filter.getByRole('button', { name: 'Done' }).click()
  // Each tab's box by its name: the tab left may still be on the page for a moment.
  const pickerBox = filter.getByRole('combobox', { name: /^Add a tag to / })
  const tagBox = filter.getByRole('combobox', { name: 'Tags', exact: true })
  const addIn = async (box: typeof pickerBox, typed: string) => {
    await box.fill(typed)
    await box.press('Enter')
  }
  const add = (typed: string) => addIn(pickerBox, typed)
  await openFilter()
  await expect(filter.getByRole('tab', { name: 'B - qualification' })).toHaveAttribute('aria-selected', 'true')
  // One welding record with MIG/MAG and Plate: none of hers holds both.
  await filter.getByRole('group', { name: 'Lists' }).getByRole('button', { name: 'Welding Capability', exact: true }).click()
  await add('mig')
  await add('plate')
  await done()
  await expect(ona).toHaveCount(0)
  // MIG/MAG with Pipe: one record of hers.
  await openFilter()
  await filter.getByRole('button', { name: 'Remove Plate from MIG/MAG › Scope' }).click()
  await add('pipe')
  await done()
  await expect(ona).toBeVisible()
  // A Welder card too: OR still shows her; AND does not, as she is no Welder.
  await openFilter()
  await filter.getByRole('group', { name: 'Lists' }).getByRole('button', { name: 'Positions', exact: true }).click()
  await add('welder')
  await filter.getByRole('group', { name: 'Combine the cards' }).getByRole('button', { name: 'AND' }).click()
  await done()
  await expect(ona).toHaveCount(0)
  await openFilter()
  await filter.getByRole('group', { name: 'Combine the cards' }).getByRole('button', { name: 'OR' }).click()
  await done()
  await expect(ona).toBeVisible()
  await openFilter()
  await filter.getByRole('button', { name: 'Clear' }).click()

  // A - Tag field: one box of tag chips, today's rules; Old shows the same choice.
  await filter.getByRole('tab', { name: 'A - Tag field' }).click()
  await addIn(tagBox, 'construction')
  await expect(filter.getByRole('button', { name: 'Remove Construction' })).toBeVisible()
  await filter.getByRole('tab', { name: 'Old' }).click()
  await expect(filter.getByRole('region', { name: 'Positions' }).getByRole('button', { name: 'Construction', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await done()
  await expect(ona).toBeVisible()
  await openFilter()
  await filter.getByRole('button', { name: 'Clear' }).click()
  await filter.getByRole('tab', { name: 'B - qualification' }).click()
  await done()

  // A version published while the card is open: Stainless, just chosen, is retired there.
  await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
  await page.getByRole('button', { name: 'Open page' }).click()
  await page.getByRole('tablist', { name: 'Parts of the record' }).getByRole('tab', { name: /^Qualifications/ }).click()
  await page.getByRole('button', { name: 'Edit Qualifications…' }).click()
  await list('Other Skills').click()
  await choose('hydraulics')
  await card.getByRole('button', { name: 'MIG/MAG', exact: true }).click()
  await choose('stainless')
  const api = (method: string, path: string, body?: unknown) =>
    page.evaluate(
      async ([m, p, b]) => {
        const res = await fetch(p, { method: m, headers: { 'X-Requested-With': 'fetch', 'Content-Type': 'application/json' }, body: b === undefined ? null : JSON.stringify(b) })
        if (!res.ok) throw new Error(`${m} ${p}: ${res.status} ${await res.text()}`)
        return res.status === 204 ? null : ((await res.json()) as { updated_at: string; body: { tags: { code: string }[] } })
      },
      [method, path, body] as const,
    )
  const draft = await api('POST', '/api/v1/qualifications/topology/draft')
  const stainless = draft?.body.tags.find((x) => x.code === 'stainless')
  const edited = await api('PUT', '/api/v1/qualifications/topology/draft/tags/stainless', { ...stainless, retired: true })
  await api('POST', '/api/v1/qualifications/topology/draft/publish', { seen: edited?.updated_at })
  await card.getByRole('button', { name: 'Save' }).click()
  await expect(card.getByRole('status').filter({ hasText: 'The qualifications topology changed to version 3 while you were editing.' })).toBeVisible()
  await expect(card.getByRole('alert').filter({ hasText: 'Stainless: Retired: it can no longer be chosen.' })).toBeVisible()
  // Only the stale choice is taken away; the unrelated edit stays and saves.
  await card.getByRole('button', { name: 'Remove Stainless from MIG/MAG › Material' }).click()
  await expect(cardNamed('Other Skills')).toContainText('Hydraulics')
  await card.getByRole('button', { name: 'Save' }).click()
  await expect(card).toHaveCount(0)
  await expect(lines).toContainText('Other Skills — Hydraulics')
  await expect(lines).toContainText('Welding Capability — MIG/MAG · Pipe')
  await expect(lines).not.toContainText('Stainless')

  // Taking every card away saves an empty card: her People row is as later steps measure it.
  await page.getByRole('button', { name: 'Edit Qualifications…' }).click()
  await card.getByRole('button', { name: 'Remove Steel Fitter (Main)' }).click()
  await card.getByRole('button', { name: 'Remove Pipefitter (Main)' }).click()
  await card.getByRole('button', { name: 'Remove MIG/MAG' }).click()
  await card.getByRole('button', { name: 'Remove MMA' }).click()
  await card.getByRole('button', { name: 'Remove Other Skills' }).click()
  await card.getByRole('button', { name: 'Save' }).click()
  await expect(card).toHaveCount(0)
  await expect(lines).toContainText('No qualifications recorded.')
})

test('Security: a failed attempt and a sign-in elsewhere are recorded; an administrator signs that device out and reviews access', async ({ browser }) => {
  // The administrator signs in on a phone too, getting the password wrong first.
  const phone = await (
    await browser.newContext({
      userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1',
    })
  ).newPage()
  await phone.goto(webURL + '/')
  await phone.getByLabel('Email').fill(admin.email)
  await phone.getByLabel(/^Password/).fill('not-the-password')
  await signInWith(phone, admin.email)
  await expect(phone.getByRole('alert')).toBeVisible()
  await phone.getByLabel(/^Password/).fill(admin.password)
  await signInWith(phone, admin.email)
  await throughLauncher(phone)
  await expect(phone.getByRole('navigation', { name: 'Main' })).toBeVisible()

  // Sign-ins, newest first, with the device and why an attempt failed.
  await openTab('Security')
  await expect(page.getByRole('heading', { name: 'Security', exact: true })).toBeVisible()
  const failed = page.getByRole('row', { name: /Sign-in failed/ }).first()
  await expect(failed).toContainText('Wrong password')
  await expect(failed).toContainText(admin.name)
  await expect(failed).toContainText('Safari on iPhone')
  await page.getByRole('combobox', { name: 'Event' }).selectOption({ label: 'Sign-in failed' })
  await expect(page).toHaveURL(/\/admin\/security\?kind=sign_in_failed$/)
  await expect(page.getByRole('row', { name: /Signed in/ })).toHaveCount(0)

  // Every signed-in device; this one is marked and has no Sign out of its own here.
  await page.getByRole('navigation', { name: 'Security sections' }).getByRole('link', { name: 'Signed-in devices' }).click()
  await expect(page).toHaveURL(/\/admin\/security\/devices$/)
  await expect(page.getByRole('row', { name: /This device/ }).getByRole('button')).toHaveCount(0)
  await page.getByRole('button', { name: `Sign out ${admin.name} on Safari on iPhone` }).click()
  await expect(page.getByText(`${admin.name} was signed out on that device.`)).toBeVisible()
  await expect(page.getByRole('button', { name: `Sign out ${admin.name} on Safari on iPhone` })).toHaveCount(0)
  // The phone is signed out at its next request.
  await phone.reload()
  await expect(phone.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await phone.context().close()

  // The sign-in list says how it ended and where from; no "by", as the administrator ended their own.
  await page.getByRole('navigation', { name: 'Security sections' }).getByRole('link', { name: 'Sign-ins' }).click()
  const ended = page.getByRole('row', { name: /Sign-in ended/ }).first()
  await expect(ended).toContainText('Signed out on Security')
  await expect(ended).toContainText('Administration')
  await expect(ended).not.toContainText(`by ${admin.name}`)

  // The access review: every user, their roles and last sign-in; marked as reviewed, which the Audit log records.
  await page.getByRole('navigation', { name: 'Security sections' }).getByRole('link', { name: 'Access review' }).click()
  await expect(page.getByText('Access has not been reviewed yet.')).toBeVisible()
  const me = page.getByRole('row', { name: new RegExp(admin.email) })
  await expect(me).toContainText('Administrator')
  await expect(me).toContainText('Today')
  await page.getByRole('button', { name: 'Mark as reviewed' }).click()
  await expect(page.getByText('Marked as reviewed. It is on the Audit log.')).toBeVisible()
  await expect(page.getByText(`by ${admin.name}`)).toBeVisible()
  await page.getByRole('link', { name: /^today/i }).click()
  await expect(page).toHaveURL(/\/admin\/audit\/[0-9a-f-]{36}\?area=security$/)
  const change = page.getByRole('article', { name: 'Change' })
  await expect(change.getByRole('heading', { name: 'Access reviewed' })).toBeVisible()
  await expect(change).toContainText('Administrators')
})

test('Overview and System: what needs attention, an error the app reports, and the API and database', async () => {
  // Administration opens on the Overview: no backups is critical, and links to where it is put right.
  await page.goto('/admin/')
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  const attention = page.getByRole('region', { name: 'Needs attention' })
  await expect(attention.getByRole('listitem').first()).toContainText('Backups are not running')
  await expect(page.getByRole('list', { name: 'Key figures' })).toContainText('Active users')
  // A figure opens the rows it counts: Active users opens Users.
  await page.getByRole('list', { name: 'Key figures' }).getByRole('button', { name: /^Active users/ }).click()
  await expect(page).toHaveURL(/\/admin\/users$/)
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  // The API connects as the least-privilege role, as in production: no warning about owner rights.
  await expect(page.getByText('The API connects as the database owner')).toHaveCount(0)

  // An error in the page is reported to System's error list, with the page's path.
  await page.evaluate(() => {
    setTimeout(() => {
      throw new Error('e2e: a deliberate error')
    })
  })
  await openTab('System')
  await expect(page.getByRole('heading', { name: 'System', exact: true })).toBeVisible()
  await expect(page.getByText('Ready', { exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Largest tables' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Slowest routes' })).toBeVisible()
  await page.getByRole('navigation', { name: 'System sections' }).getByRole('link', { name: 'Errors' }).click()
  await expect(page).toHaveURL(/\/admin\/system\/errors$/)
  await page.getByRole('link', { name: 'Error: e2e: a deliberate error' }).click()
  await expect(page).toHaveURL(/\/admin\/system\/errors\/[0-9a-f-]{36}$/)
  const pane = page.getByRole('article', { name: 'Error' })
  await expect(pane).toContainText('In the browser')
  await expect(pane).toContainText('/admin/')
  await expect(pane).toContainText(admin.name)
  await expect(pane).toContainText('Reference')

  // The Overview now has a new kind of error to look at.
  await openTab('Overview')
  const newErrors = page.getByRole('listitem').filter({ hasText: 'New errors' })
  await expect(newErrors).toContainText('A new kind of error in the last day.')
  await newErrors.getByRole('link', { name: 'Open Errors' }).click()
  await expect(page).toHaveURL(/\/admin\/system\/errors$/)
})

test('Usage: who is active, the link the employee opened and confirmed, and the data quality sampled', async () => {
  await openTab('Usage')
  await expect(page.getByRole('heading', { name: 'Usage', exact: true })).toBeVisible()
  const figures = page.getByRole('list', { name: 'Key figures' })
  await expect(figures.getByRole('listitem').filter({ hasText: 'Active today' })).not.toContainText(/^Active today0/)
  // The employee opened the confirmation link and confirmed: the funnel follows it.
  const funnel = page.getByRole('region', { name: 'Confirmation links, last 90 days' })
  await expect(funnel).toContainText(/Sent\s*\d/)
  await expect(funnel.getByRole('listitem').filter({ hasText: 'Opened' })).toContainText(/\d+% of sent/)
  await expect(funnel.getByRole('listitem').filter({ hasText: 'Confirmed' })).not.toContainText(/^Confirmed0/)
  // The browsers in use, and the data's quality sampled when the API started.
  await expect(page.getByRole('region', { name: 'Devices, last 30 days' })).toContainText('Computer')
  await expect(page.getByRole('region', { name: 'Data quality, last 90 days' })).toContainText('Employees without sizes')
  // Opening the link is on the order's Changes too.
  await page.goto('/admin/audit?event=order.confirmation_link_opened')
  await expect(page.getByRole('row', { name: /Confirmation link opened/ }).first()).toContainText('Confirmation link')
})

test('Dashboard: the figures follow the orders', async () => {
  await openTab('Dashboard')
  await page.getByRole('button', { name: 'Refresh' }).click()
  const figures = page.getByRole('list', { name: 'Key figures' })
  // Both orders are given: €114.98 + €59.99, 13 items (1 + 1 + 10, then 1).
  await expect(figures.getByRole('listitem').filter({ hasText: 'Awaiting confirmation' })).toContainText('Every order is confirmed.')
  await expect(figures.getByRole('listitem').filter({ hasText: /^Given in/ })).toContainText('€174.97')
  await expect(figures.getByRole('listitem').filter({ hasText: /^Given in/ })).toContainText('13 items in 2 orders')
  await expect(page.getByRole('table', { name: 'Value ordered and given per month' })).toContainText('€174.97 in 2 orders')
  await expect(page.getByText('Electronic 1 (50%)')).toBeVisible()
  await expect(page.getByRole('region', { name: 'Most given items' }).getByRole('listitem').filter({ hasText: 'Protective gloves' })).toContainText('10 · €25.00')
  // Needs you: the unpriced helmet stops ordering, with the way to fix it.
  const needs = page.getByRole('list', { name: 'Needs you' })
  await expect(needs.getByRole('listitem').filter({ hasText: '1 item without a price or service period' })).toBeVisible()
  // Safety helmet has no price, which Mark as Ordered refuses; the row leads to the catalogue.
  const catalogue = page.getByRole('link', { name: /Catalogue items/ })
  await expect(catalogue).toContainText('1 without a price or service period')
  await catalogue.click()
  await expect(page.getByRole('heading', { name: 'Item Catalogue' })).toBeVisible()
  // The Manager Dashboard is the managers' alone: an administrator gets their own.
  await page.goto('/manager')
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
  // With one dashboard, no Dashboards ▾ to switch between them.
  await expect(page.getByRole('button', { name: 'Dashboards' })).toHaveCount(0)
  // So is the Employee Dashboard.
  await page.goto('/my-orders')
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Dashboards' })).toHaveCount(0)
})

test('Replacements due: the whole list at its own address, under the Dashboard tab', async () => {
  await page.goto('/replacements')
  await expect(page.getByRole('heading', { name: 'Replacements due' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Dashboard' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('group', { name: 'Show' }).getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')
  // The way back is an arrow at the start of the header's row.
  await page.getByRole('main').getByRole('button', { name: 'Back to Dashboard' }).click()
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
})

test('hand-over: the employee confirms on this device, recorded in person', async () => {
  test.skip(!HAND_OVER_NOW, 'Hand over now is hidden for now')
  await openTab('Create Order')
  await page.getByRole('combobox', { name: 'Assigned to' }).click()
  await page.getByRole('combobox', { name: 'Assigned to' }).fill('Kazlausk')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  await addItem('nitrile', /^Protective gloves/)
  await markAsOrdered()
  const heading = page.getByText(/Order WE-\d{6} is ordered/)
  const handed = /WE-\d{6}/.exec((await heading.textContent()) ?? '')![0]
  await page.getByRole('button', { name: 'Start a new order' }).click()

  await openTab('Orders')
  const order = await openOrder(handed)
  await order.getByRole('button', { name: 'Hand over now' }).click()
  // The device is turned to the employee: the same summary, record and consent as their own link.
  const screen = page.getByRole('dialog', { name: 'Hand-over / Выдача' })
  await expect(screen.getByRole('heading', { name: 'Ona, please confirm you received 1 item' })).toBeVisible()
  await expect(screen.getByRole('group', { name: 'Language / Язык' })).toBeVisible()
  const confirm = screen.getByRole('button', { name: 'Confirm receipt' })
  await expect(confirm).toBeInViewport()
  await expect(confirm).toBeDisabled()
  await screen.getByRole('checkbox').check()
  await confirm.click()
  await expect(screen.getByRole('heading', { name: 'Receipt confirmed' })).toBeVisible()
  await expect(screen.getByText(/Please hand the device back\./)).toBeVisible()
  await screen.getByRole('button', { name: 'Done' }).click()

  await expect(order.getByRole('definition').filter({ hasText: 'In person, on a staff device' })).toBeVisible()
  await order.getByRole('button', { name: 'View Order' }).click()
  await expect(page.getByText(/Confirmed in person on a staff device by Ona Kazlauskienė/)).toBeVisible()
})

test('columns sort: Orders on the server across pages, other lists in place', async () => {
  await openTab('Orders')
  const records = async () => (await page.getByRole('row').filter({ hasText: /WE-\d{6}/ }).allTextContents()).map((t) => /WE-\d{6}/.exec(t)![0])
  const byRecord = page.getByRole('columnheader', { name: 'Record' })
  await expect(page.getByRole('columnheader', { name: 'Date' })).toHaveAttribute('aria-sort', 'descending')
  await byRecord.getByRole('button').click()
  await expect(byRecord).toHaveAttribute('aria-sort', 'ascending')
  await expect.poll(async () => (await records())[0]).toBe(recordNumber)
  const ascending = await records()
  expect(ascending).toEqual([...ascending].sort())
  await byRecord.getByRole('button').click()
  await expect(byRecord).toHaveAttribute('aria-sort', 'descending')
  await expect.poll(records).toEqual([...ascending].reverse())

  // Item Catalogue has a natural order (display order) that a third click returns to.
  await openTab('Item Catalogue')
  const names = async () => (await page.locator('tbody tr td:first-child').allTextContents()).map((t) => t.trim())
  const byItem = page.getByRole('columnheader', { name: 'Item' })
  await expect(byItem).toHaveAttribute('aria-sort', 'none')
  const displayOrder = await names()
  expect(displayOrder).toEqual(['Safety shoes', 'Work jacket', 'Protective gloves', 'Safety helmet'])
  await byItem.getByRole('button').click()
  await expect(byItem).toHaveAttribute('aria-sort', 'ascending')
  expect(await names()).toEqual(['Protective gloves', 'Safety helmet', 'Safety shoes', 'Work jacket'])
  await byItem.getByRole('button').click()
  expect(await names()).toEqual(['Work jacket', 'Safety shoes', 'Safety helmet', 'Protective gloves'])
  await byItem.getByRole('button').click()
  await expect(byItem).toHaveAttribute('aria-sort', 'none')
  expect(await names()).toEqual(displayOrder)
  // Sorted by size group, a heading starts each group.
  await page.getByRole('columnheader', { name: 'Size group' }).getByRole('button').click()
  for (const group of ['Clothing', 'No size', 'Shoes']) await expect(page.getByRole('row', { name: group, exact: true })).toBeVisible()
})

test('People: the Missing sizes tile\'s address opens the list filtered', async () => {
  // An old /employees address (a bookmark, a link sent before WARE-83) still opens People.
  await page.goto('/employees?missing=1')
  await expect(page.getByRole('button', { name: /^Missing a size/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('Every employee has the sizes Create Order needs.')).toBeVisible()
  // Each tab says what it lists, as SIM Cards' tabs do: a tooltip, and the same words as the tab's description.
  const missingTab = page.getByRole('button', { name: /^Missing a size/ })
  await expect(missingTab).toHaveAccessibleDescription(/^Employees Create Order would ask a size for: no shoe size, or no clothing size and no height/)
  await missingTab.hover()
  await expect(page.locator('[data-slot=tooltip-content]')).toContainText('Add the sizes with Edit Sizes')
  await page.mouse.move(0, 0)
  await expect(page.getByRole('button', { name: /^Employed/ })).toHaveAccessibleDescription(/^People employed by one of the companies now/)
  await page.getByRole('button', { name: /^Missing a size/ }).click()
  await expect(page.getByRole('row', { name: /Ona Kazlauskienė/ })).toBeVisible()
})

test('People: less frequent and destructive actions are under ⋯', async () => {
  await openTab('People')
  const row = page.getByRole('row', { name: /Ona Kazlauskienė/ })
  await expect(row.getByRole('button', { name: 'Delete' })).toHaveCount(0)
  // Her sizes are on her page, not in the list: no size columns, no Edit Sizes on the row (WARE-84).
  for (const column of [/^Height/, /^Clothing/, /^Shoes/]) await expect(page.getByRole('columnheader', { name: column })).toHaveCount(0)
  await expect(row.getByRole('button', { name: 'Edit Sizes' })).toHaveCount(0)
  await row.getByRole('button', { name: 'More actions for Ona Kazlauskienė' }).click()
  // The row's ⋯ reads her page's actions (employeeActions): New order first, Delete employee… last.
  await expect(page.getByRole('menuitem').first()).toHaveText('New order')
  await expect(page.getByRole('menuitem').last()).toHaveText('Delete employee…')
  // A menu item acts; it does not also open the row's employee.
  await page.getByRole('menuitem', { name: 'Edit details' }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page).toHaveURL(/\/people$/)
  // A note shows under her name in the list, two lines at most, and in full in a tooltip on hover (WARE-86).
  await page.getByRole('dialog').getByLabel('Notes').fill('Prefers Russian. Collects on Fridays.')
  // Her preferred language, from those the app speaks, each named in itself.
  const language = page.getByRole('dialog').getByLabel('Preferred language')
  await expect(language.locator('option')).toHaveText(['Not set', 'English', 'Lietuvių', 'Русский'])
  await language.selectOption('ru')
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('dialog')).toBeHidden()
  // Saved from the list, she opens beside it, so the change shows (WARE-56).
  await expect(page).toHaveURL(/\/people\/[^/]+$/)
  await expect(page.getByRole('complementary', { name: 'Employee' })).toContainText('Ona Kazlauskienė')
  const note = row.getByText('Prefers Russian. Collects on Fridays.').filter({ visible: true })
  await expect(note).toBeVisible()
  await expect(note).toHaveCSS('-webkit-line-clamp', '2')
  await note.hover()
  await expect(page.locator('[data-slot=tooltip-content]')).toContainText('Prefers Russian. Collects on Fridays.')
  await page.mouse.move(0, 0)
  await expect(page.locator('[data-slot=tooltip-content]')).toHaveCount(0)
})

test('People: Export starts select mode; the ticked employees, with the columns chosen, as an Excel file', async () => {
  await openTab('People')
  const row = page.getByRole('row', { name: /Ona Kazlauskienė/ })
  // Browsing: no checkboxes; a row opens its employee as ever.
  await expect(page.getByRole('checkbox', { name: 'Select Ona Kazlauskienė' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  const bar = page.getByRole('region', { name: 'Export People' })
  await expect(bar).toContainText('0 selected')
  await expect(bar.getByRole('button', { name: 'Export…' })).toBeDisabled()
  // In select mode a click on the row ticks it; it does not open the employee. Cell 2: after the checkbox and the name.
  await row.getByRole('cell').nth(2).click()
  await expect(page).toHaveURL(/\/people$/)
  await expect(row.getByRole('checkbox', { name: 'Select Ona Kazlauskienė' })).toBeChecked()
  await expect(bar).toContainText('1 selected')
  await bar.getByRole('button', { name: 'Export 1…' }).click()
  const sheet = page.getByRole('dialog', { name: 'Export People' })
  // The rows were picked on the list: said, not asked again.
  await expect(sheet.getByText('1 selected', { exact: true })).toBeVisible()
  await expect(sheet.getByRole('radio', { name: /^(Selected|All shown)/ })).toHaveCount(0)
  // How: Excel first, with CSV, beside the two ways to share (WARE-51).
  await expect(sheet.getByRole('radio', { name: 'Excel (.xlsx)' })).toBeChecked()
  await expect(sheet.getByRole('radio', { name: /^Copy as Text/ })).toBeVisible()
  await expect(sheet.getByRole('radio', { name: /^Share Link/ })).toBeVisible()
  // The screen's columns start ticked; the rest can be added.
  await expect(sheet.getByRole('checkbox', { name: 'Code' })).toBeChecked()
  await expect(sheet.getByRole('checkbox', { name: 'Notes' })).not.toBeChecked()
  await sheet.getByRole('checkbox', { name: 'Notes' }).check()
  await sheet.getByRole('checkbox', { name: 'Preferred language' }).check()
  const downloading = page.waitForEvent('download')
  await sheet.getByRole('button', { name: 'Export (1)' }).click()
  const file = await downloading
  expect(file.suggestedFilename()).toMatch(/^People \d{4}-\d{2}-\d{2}\.xlsx$/)
  const bytes = new Uint8Array(await new Response((await file.createReadStream()) as unknown as ReadableStream).arrayBuffer())
  const sheetXml = unzipStored(bytes).get('xl/worksheets/sheet1.xml') ?? ''
  const cells = [...sheetXml.matchAll(/<t xml:space="preserve">([^<]*)<\/t>/g)].map((m) => m[1])
  // The header row in the columns' order, then her row: numbers are <v> cells, text inline strings.
  expect(cells.slice(0, 9)).toEqual(['Name', 'Status', 'Company', 'Code', 'Height (cm)', 'Clothing size', 'Shoe size', 'Preferred language', 'Notes'])
  expect(cells).toContain('Ona Kazlauskienė')
  // Her status and the company she is employed by, the default one Add New Employee chose.
  expect(cells).toContain('Employee')
  expect(cells).toContain('UAB Gavort')
  expect(cells).toContain('Русский')
  expect(cells).toContain('Prefers Russian. Collects on Fridays.')
  // A finished export ends select mode: the checkboxes go, and a row opens again.
  await expect(sheet).toBeHidden()
  await expect(bar).toBeHidden()
  await expect(page.getByRole('checkbox', { name: 'Select Ona Kazlauskienė' })).toHaveCount(0)
  // Escape leaves select mode too.
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  await expect(bar).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(bar).toBeHidden()
})

test('People: Share copies a few as text, or makes a link anyone opens until it is revoked on Shared Links', async ({ browser }) => {
  await openTab('People')
  const bar = page.getByRole('region', { name: 'Export People' })
  const sheet = page.getByRole('dialog', { name: 'Export People' })
  const pick = async () => {
    await page.getByRole('button', { name: 'Export', exact: true }).click()
    await page.getByRole('row', { name: /Ona Kazlauskienė/ }).getByRole('cell').nth(2).click()
    await bar.getByRole('button', { name: 'Export 1…' }).click()
  }

  // Copy as Text: readable blocks, the first column a heading, the others "Label: value". Where the
  // browser will not copy, the same text is there to copy by hand; either way it is shown.
  await pick()
  await sheet.getByRole('radio', { name: /^Copy as Text/ }).check()
  await sheet.getByRole('button', { name: 'Copy Text (1)' }).click()
  const copied = page.getByRole('dialog', { name: 'Copy as Text' })
  const text = await copied.getByRole('textbox', { name: 'Copy as Text' }).inputValue()
  expect(text).toMatch(/^People \(1\)\n\nOna Kazlauskienė\nStatus: Employee\nCompany: UAB Gavort\n/)
  // Her height and shoe size; no clothing size yet, so no such line.
  expect(text).toContain('Height (cm): 170\nShoe size: 42\n')
  expect(text).not.toContain('Clothing size')
  await copied.getByRole('button', { name: 'Done' }).click()
  await expect(bar).toBeHidden()

  // Share Link: named, open for 30 days; the link is shown once.
  await pick()
  await sheet.getByRole('radio', { name: /^Share Link/ }).check()
  await expect(sheet.getByRole('textbox', { name: 'Name' })).toHaveAttribute('placeholder', 'Ona Kazlauskienė')
  await sheet.getByRole('textbox', { name: 'Name' }).fill('Sizes for the supplier')
  await sheet.getByRole('button', { name: '30 days' }).click()
  await sheet.getByRole('button', { name: 'Create Link (1)' }).click()
  const made = page.getByRole('dialog', { name: 'Link created' })
  const url = await made.getByRole('textbox', { name: 'Share Link' }).inputValue()
  expect(url).toMatch(/\/shared\/[\w-]{43}$/)
  await made.getByRole('button', { name: 'Done' }).click()

  // Anyone with the link, signed in or not, sees what was chosen, as it was.
  const ctx = await browser.newContext()
  const visitor = await ctx.newPage()
  await visitor.goto(url)
  await expect(visitor.getByRole('heading', { name: 'Sizes for the supplier' })).toBeVisible()
  await expect(visitor.getByText(/Employees · 1 person · Shared by /)).toBeVisible()
  await expect(visitor.getByText('Ona Kazlauskienė')).toBeVisible()
  await expect(visitor.getByText('Height (cm)')).toBeVisible()
  await expect(visitor.getByText('170', { exact: true })).toBeVisible()
  await expect(visitor.getByText('Prefers Russian. Collects on Fridays.')).toHaveCount(0)

  // Shared Links (Employees' ⋯): the user's open links; Revoke asks first, then the link stops opening.
  await page.getByRole('button', { name: 'More actions for People' }).click()
  await page.getByRole('menuitem', { name: 'Shared Links' }).click()
  await expect(page.getByRole('heading', { name: 'Shared Links', level: 1 })).toBeVisible()
  const row = page.getByRole('row', { name: /Sizes for the supplier/ })
  await expect(row).toContainText('Employees')
  page.once('dialog', (d) => {
    expect(d.message()).toContain('Revoke the link “Sizes for the supplier”?')
    void d.accept()
  })
  await row.getByRole('button', { name: 'Revoke Sizes for the supplier' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Link “Sizes for the supplier” revoked.' })).toBeVisible()
  await expect(row).toHaveCount(0)
  await visitor.reload()
  await expect(visitor.getByText('This link is no longer available')).toBeVisible()
  await ctx.close()
})

test('People: a row opens the employee at its own address, with the items given and their receipts', async () => {
  await openTab('People')
  // Anywhere on the row opens it, not only the name: here the cell after it.
  await page.getByRole('row', { name: /Ona Kazlauskienė/ }).getByRole('cell').nth(1).click()
  await expect(page).toHaveURL(/\/people\/[0-9a-f-]{36}$/)
  const employeeURL = page.url()
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'People' })).toHaveAttribute('aria-current', 'page')
  // Her facts at the top; her Changes further down name the field too.
  await expect(page.locator('dl').filter({ hasText: 'Preferred language' }).first()).toContainText('Русский')
  // Her Changes are closed at first and open to list what was recorded.
  const herChanges = page.getByRole('region', { name: 'Changes' })
  const toggle = herChanges.getByRole('button', { name: 'Changes', exact: true })
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(herChanges.getByRole('listitem')).toHaveCount(0)
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(herChanges.getByRole('listitem').first()).toBeVisible()
  // What Changes are is behind the ⓘ beside the heading: a click opens it.
  await expect(herChanges.getByText('Who changed this record and when').filter({ visible: true })).toHaveCount(0)
  await herChanges.getByRole('button', { name: 'About Changes' }).click()
  await expect(page.locator('[data-slot=popover-content]').filter({ hasText: 'Who changed this record and when, newest first.' })).toBeVisible()
  await page.keyboard.press('Escape')
  // The page holds her actions under Actions ▾, by area, with a search box (WARE-66): Delete is under Record.
  await page.getByRole('button', { name: 'Actions', exact: true }).click()
  const actionList = page.getByRole('listbox', { name: 'Actions' })
  await expect(page.getByRole('combobox', { name: 'Search actions' })).toBeFocused()
  await expect(actionList.getByRole('group', { name: 'Record' }).getByRole('option', { name: 'Delete employee…' })).toBeVisible()
  await expect(actionList.getByRole('group', { name: 'Workwear' }).getByRole('option', { name: 'Edit Sizes' })).toBeVisible()
  // Typing narrows it, as ⌘K does; Escape closes it and gives the focus back.
  await page.keyboard.type('merge')
  await expect(actionList.getByRole('option')).toHaveText(['Merge with…'])
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'Actions', exact: true })).toBeFocused()
  // Sizes has its own Edit, which turns the values into their fields in place; Escape or Save gives focus back to it.
  const sizesCard = page.getByRole('region', { name: 'Sizes' })
  const editSizes = sizesCard.getByRole('button', { name: 'Edit Sizes', exact: true })
  await expect(editSizes).toHaveText('Edit')
  await editSizes.click()
  const sizesForm = sizesCard.getByRole('form', { name: 'Edit Sizes: Ona Kazlauskienė' })
  await expect(sizesForm.getByLabel('Height (cm)')).toBeFocused()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(editSizes).toHaveCount(0)
  await sizesForm.getByLabel('Height (cm)').fill('50')
  await sizesForm.getByRole('button', { name: 'Save' }).click()
  await expect(sizesForm.getByRole('alert')).toHaveText('Height must be 100–250 cm.')
  await page.keyboard.press('Escape')
  await expect(sizesForm).toHaveCount(0)
  await expect(editSizes).toBeFocused()
  await editSizes.click()
  await sizesForm.getByRole('button', { name: 'Save' }).click()
  await expect(sizesForm).toHaveCount(0)
  await expect(editSizes).toBeFocused()
  // Her preferred language has its own Edit in the same card, saved with her details.
  const editLanguage = page.getByRole('button', { name: 'Edit preferred language' })
  const languageForm = page.getByRole('form', { name: 'Edit preferred language' })
  const languageFact = page.locator('dl').filter({ hasText: 'Preferred language' }).first()
  for (const [value, shown] of [['lt', 'Lietuvių'], ['ru', 'Русский']] as const) {
    await editLanguage.click()
    await expect(languageForm.getByLabel('Preferred language')).toBeFocused()
    await languageForm.getByLabel('Preferred language').selectOption(value)
    await languageForm.getByRole('button', { name: 'Save' }).click()
    await expect(languageForm).toHaveCount(0)
    await expect(languageFact).toContainText(shown)
    await expect(editLanguage).toBeFocused()
  }

  // Both her orders are GIVEN; the first was bought before the price change and still shows €49.99 on its receipt.
  // Items given is closed at first, its heading saying how many lines it holds; it opens to show them.
  const given = page.getByRole('region', { name: /^Items given/ })
  const givenToggle = given.getByRole('button', { name: /^Items given/ })
  await expect(givenToggle).toHaveAttribute('aria-expanded', 'false')
  await expect(givenToggle).toHaveText(/^Items given\s*\d+$/)
  // What it is is behind the ⓘ beside the title, not a line of its own.
  await expect(given.getByRole('button', { name: 'About Items given' })).toHaveAccessibleDescription(/^As recorded on each receipt/)
  await expect(givenToggle).toHaveAccessibleDescription(/^As recorded on each receipt/)
  await expect(given.getByRole('row')).toHaveCount(0)
  await givenToggle.click()
  await expect(givenToggle).toHaveAttribute('aria-expanded', 'true')
  await expect(given.getByRole('row', { name: /Safety shoes/ })).toHaveCount(2)
  // Usage time counts from the day given: this run's, so none yet.
  await expect(given.getByRole('row', { name: /Safety shoes/ }).filter({ hasText: '0.0 months' }).first()).toBeVisible()
  await expect(given.getByText('As recorded on each receipt')).toBeHidden()
  // Each item's latest line shows when it is due for replacement; an older one is replaced.
  await expect(given.getByRole('row', { name: /Safety shoes/ }).filter({ hasText: 'Replaced' })).toHaveCount(1)
  await expect(given.getByRole('row', { name: /Safety shoes/ }).filter({ hasText: /Due \d{4}-\d{2}-\d{2}/ })).toHaveCount(1)
  await expect(page.getByRole('region', { name: /^Ordered, not yet given/ })).toHaveCount(0)
  await given.getByRole('link', { name: `Receipt ${recordNumber}` }).first().click()
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}\/record$/)
  await expect(page.getByText('Items Given Record / Акт выдачи')).toBeVisible()
  await expect(page.getByRole('cell', { name: '€49.99' }).first()).toBeVisible()

  // Back returns to the employee, and the address works on its own (a bookmark or a shared link).
  await page.getByRole('button', { name: 'Back' }).click()
  await expect(page).toHaveURL(employeeURL)
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toBeVisible()
  // Items given stays open as she left it, on this device, for this user.
  await expect(page.getByRole('button', { name: /^Items given/ })).toHaveAttribute('aria-expanded', 'true')
  // Beside the list (S17): the list is still there, its row marked; Close leaves the list alone.
  await expect(page.getByRole('heading', { name: 'People', level: 1 })).toBeVisible()
  await expect(page.getByRole('row', { name: /Ona Kazlauskienė/ })).toHaveAttribute('aria-current', 'true')
  await page.getByRole('button', { name: 'Close employee' }).click()
  await expect(page).toHaveURL(/\/people$/)
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toHaveCount(0)
})

test('People: a possible duplicate is caught on Add and merged', async () => {
  await openTab('People')
  // The same words in another order and without accents: Add New Employee warns first.
  await page.getByRole('button', { name: 'Add New Employee' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add New Employee' })
  await dialog.getByLabel('First name').fill('Kazlauskiene')
  await dialog.getByLabel('Last name').fill('ONA')
  const warning = dialog.getByRole('status').filter({ hasText: 'This person may already be an employee' })
  await expect(warning).toContainText('Ona Kazlauskienė')
  await expect(warning).toContainText('Same name')
  await expect(dialog.getByRole('button', { name: 'Add as New Employee' })).toBeVisible()
  // Use This Employee opens the one already here.
  await warning.getByRole('button', { name: 'Use This Employee' }).click()
  await expect(dialog).toBeHidden()
  await expect(page).toHaveURL(/\/people\/[0-9a-f-]{36}$/)
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toBeVisible()

  // Added anyway, the Employees screen offers the pair to whoever may merge them.
  await openTab('People')
  await page.getByRole('button', { name: 'Add New Employee' }).click()
  await dialog.getByLabel('First name').fill('ONA')
  await dialog.getByLabel('Last name').fill('KAZLAUSKIENE')
  // As a candidate: two records employed now are not merged (one employment is ended first).
  await dialog.getByRole('button', { name: 'Candidate', exact: true }).click()
  await dialog.getByRole('button', { name: 'Add as New Employee' }).click()
  await expect(dialog).toBeHidden()
  const notice = page.getByRole('status').filter({ hasText: 'may be the same person' })
  await expect(notice).toContainText('Ona Kazlauskienė and ONA KAZLAUSKIENE may be the same person.')

  // Review: the older record kept, each row's value chosen, what moves listed, then ask first.
  await notice.getByRole('button', { name: 'Review' }).click()
  const merge = page.getByRole('dialog', { name: 'Merge Employees' })
  await expect(merge.getByRole('radiogroup', { name: 'Keep record' }).getByRole('radio', { name: 'Ona Kazlauskienė' })).toBeChecked()
  await expect(merge.getByRole('radiogroup', { name: 'Height' }).getByRole('radio', { name: '170 cm' })).toBeChecked()
  await expect(merge).toContainText('Moves to Ona Kazlauskienė')
  await expect(merge).toContainText('Receipts and signed forms keep the name they were signed with.')
  let question = ''
  page.once('dialog', (d) => {
    question = d.message()
    void d.accept()
  })
  await merge.getByRole('button', { name: 'Merge Employees' }).click()
  await expect(merge).toBeHidden()
  expect(question).toBe('Merge ONA KAZLAUSKIENE into Ona Kazlauskienė? This cannot be undone.')
  await expect(page.getByText('ONA KAZLAUSKIENE merged into Ona Kazlauskienė.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toBeVisible()
  // One record left, and no pair to offer.
  await expect(page.getByRole('row', { name: /Kazlausk/i })).toHaveCount(1)
  await expect(notice).toHaveCount(0)

  // Edit details on the employee open beside the list (a tool in its action bar) saves her, not the list's own (closed) form.
  await page.getByRole('complementary', { name: 'Employee' }).getByRole('button', { name: 'Edit details' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit Employee' })
  await edit.getByLabel('Notes').fill('Prefers Russian. Collects on Fridays. One record since November.')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  await expect(page.getByRole('complementary', { name: 'Employee' }).getByRole('definition').filter({ hasText: 'One record since November.' })).toBeVisible()
  // Her note as it was, for the later steps.
  await page.getByRole('complementary', { name: 'Employee' }).getByRole('button', { name: 'Edit details' }).click()
  await edit.getByLabel('Notes').fill('Prefers Russian. Collects on Fridays.')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
})

test('People: a candidate is employed, moved to another company, employed by a second one and their employments ended; the tabs follow', async () => {
  await openTab('People')
  const tabs = page.getByRole('group', { name: 'Show' })
  // The list opens on All, everyone (WARE-72; People was its name before WARE-83); the statuses follow it, Employed
  // first (Employees before WARE-85), then Migris.
  await expect(tabs.getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')
  for (const [i, name] of [/^All/, /^Employed/, /^Candidates/, /^Former/, /^Migris/].entries()) await expect(tabs.getByRole('button').nth(i)).toHaveText(name)

  // Add New Employee chooses the default company first; a candidate needs none.
  await page.getByRole('button', { name: 'Add New Employee' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add New Employee' })
  await expect(dialog.getByLabel('Company').locator('option:checked')).toHaveText('UAB Gavort')
  await dialog.getByRole('button', { name: 'Candidate', exact: true }).click()
  await expect(dialog.getByLabel('Company')).toHaveCount(0)
  await dialog.getByLabel('First name').fill('Lukas')
  await dialog.getByLabel('Last name').fill('Kandidatas')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  const row = page.getByRole('row', { name: /Lukas Kandidatas/ })
  // All lists him with the others, saying he is a candidate; Employees does not.
  await expect(row).toContainText('Candidate')
  await tabs.getByRole('button', { name: /^Employed/ }).click()
  await expect(row).toHaveCount(0)
  await tabs.getByRole('button', { name: /^Candidates/ }).click()
  await row.getByRole('link', { name: 'Lukas Kandidatas' }).click()
  const pane = page.getByRole('complementary', { name: 'Employee' })
  const employment = pane.getByRole('region', { name: 'Employment' })
  await expect(employment).toContainText('Not employed yet: a candidate')

  // Migris (WARE-70): a candidate's grey tag until submitted.
  const tag = pane.getByRole('button', { name: /^Migris/ })
  await expect(tag).toHaveText('Migris')
  await tag.click()
  await expect(page.locator('[data-slot=popover-content]').filter({ hasText: 'Not submitted to Migris.' })).toBeVisible()
  await page.keyboard.press('Escape')
  await pane.getByRole('button', { name: 'Actions', exact: true }).click()
  await expect(page.getByRole('option', { name: 'Update Migris…' })).toHaveCount(0)
  await page.getByRole('option', { name: 'Submit for Migris…' }).click()
  const submitMigris = page.getByRole('dialog', { name: 'Submit for Migris: Lukas Kandidatas' })
  // Today, in the organisation's time zone, as the field offers it; the days around it.
  const today = await submitMigris.getByLabel('Submitted to Migris').inputValue()
  const dayFrom = (days: number) => new Date(Date.parse(`${today}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10)
  await submitMigris.getByRole('button', { name: 'Submit', exact: true }).click()
  await expect(submitMigris).toBeHidden()
  // Waiting (Dormantas, WARE-73): the weeks since submitting, green under 4.
  await expect(tag).toHaveText('Migris 0 wk')
  await expect(tag).toHaveClass(/text-success/)

  // Submitted 5 weeks ago (typed): red, and past the indicative decision (+28 days), 1 week late.
  await pane.getByRole('button', { name: 'Actions', exact: true }).click()
  await page.getByRole('option', { name: 'Submit for Migris…' }).click()
  await submitMigris.getByLabel('Submitted to Migris').fill(dayFrom(-35))
  await submitMigris.getByRole('button', { name: 'Submit', exact: true }).click()
  await expect(submitMigris).toBeHidden()
  await expect(tag).toHaveText('Migris 5 wk')
  await expect(tag).toHaveClass(/text-destructive/)
  await tag.click()
  const waitingHelp = page.locator('[data-slot=popover-content]').filter({ hasText: 'Waiting' })
  await expect(waitingHelp).toContainText('Late')
  await expect(waitingHelp).toContainText('1 wk')
  await page.keyboard.press('Escape')

  // The Employees list shows the same tag in the row, and pointing at it tells the rest.
  const rowTag = row.locator('[data-slot=badge]').filter({ hasText: /^Migris/ })
  await expect(rowTag).toHaveText('Migris 5 wk')
  await expect(rowTag).toHaveAttribute('data-tone', 'red')
  await rowTag.hover()
  await expect(page.locator('[data-slot=tooltip-content]').filter({ hasText: 'Late' })).toContainText('Submitted to Migris')

  // Employ at the other company, from today.
  await employment.getByRole('button', { name: 'Employ…' }).click()
  const employ = page.getByRole('dialog', { name: 'Employ Lukas Kandidatas' })
  await employ.getByLabel('Company').selectOption({ label: 'UAB Statyba' })
  await employ.getByRole('button', { name: 'Employ', exact: true }).click()
  await expect(employ).toBeHidden()
  await expect(employment).toContainText('Employed by')
  await expect(employment).toContainText('UAB Statyba')
  // Employed, Lukas keeps his tag: anyone may be submitted (WARE-72).
  await expect(tag).toHaveText('Migris 5 wk')

  // The Migris tab lists him while he waits; Ona, not submitted, is not on it.
  await tabs.getByRole('button', { name: /^Migris/ }).click()
  await expect(row).toBeVisible()
  await expect(page.getByRole('row', { name: /Ona Kazlauskienė/ })).toHaveCount(0)

  // Update Migris…: Approved fills the answer's day with today and asks for the permit's last day (WARE-73).
  // A permit ending within 60 days keeps him on the tab, the tag saying when it ends.
  await pane.getByRole('button', { name: 'Actions', exact: true }).click()
  await page.getByRole('option', { name: 'Update Migris…' }).click()
  const updateMigris = page.getByRole('dialog', { name: 'Update Migris: Lukas Kandidatas' })
  await expect(updateMigris.getByLabel('Status')).toHaveValue('waiting')
  await expect(updateMigris.getByLabel('Valid until')).toHaveCount(0)
  await updateMigris.getByLabel('Status').selectOption({ label: 'Approved' })
  await expect(updateMigris.getByLabel('Migris answered')).toHaveValue(today)
  await updateMigris.getByLabel('Valid until').fill(dayFrom(30))
  await updateMigris.getByLabel('Notes').fill('Permit until next month')
  await updateMigris.getByRole('button', { name: 'Save' }).click()
  await expect(updateMigris).toBeHidden()
  await expect(tag).toHaveText(/^Migris: ends /)
  await expect(tag).toHaveClass(/text-warning/)
  await expect(row).toBeVisible()

  // A permit valid beyond 60 days: the tag goes, and he leaves the tab.
  await pane.getByRole('button', { name: 'Actions', exact: true }).click()
  await page.getByRole('option', { name: 'Update Migris…' }).click()
  await expect(updateMigris.getByLabel('Valid until')).toHaveValue(dayFrom(30))
  await updateMigris.getByLabel('Valid until').fill(dayFrom(400))
  await updateMigris.getByRole('button', { name: 'Save' }).click()
  await expect(updateMigris).toBeHidden()
  await expect(tag).toHaveCount(0)
  await expect(row).toHaveCount(0)
  await expect(page.getByText('No one is waiting for Migris, and no permit is ending.')).toBeVisible()
  await tabs.getByRole('button', { name: /^Employed/ }).click()

  // Move to Another Company: the current employment ends the day the next starts.
  await employment.getByRole('button', { name: 'Move to Another Company…' }).click()
  const move = page.getByRole('dialog', { name: 'Move Lukas Kandidatas to Another Company' })
  await expect(move.getByLabel('Company').locator('option')).not.toContainText(['UAB Statyba'])
  await move.getByLabel('Company').selectOption({ label: 'UAB Gavort' })
  await move.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(move).toBeHidden()
  // The company by its internal code, its name on pointing at it and after it for a screen reader (WARE-87):
  // in the Employment section, the header and the list; UAB Statyba has no code, so its name.
  const employedBy = employment.getByRole('list', { name: 'Employed by' })
  const earlier = employment.getByRole('list', { name: 'Earlier' })
  await expect(employedBy.getByRole('listitem')).toHaveCount(1)
  await expect(employedBy.getByTitle('UAB Gavort', { exact: true })).toHaveText('GV, UAB Gavort')
  await expect(earlier.getByRole('listitem')).toContainText(['UAB Statyba'])
  await expect(pane.getByTitle('UAB Gavort', { exact: true })).toHaveCount(2)
  await expect(row.getByTitle('UAB Gavort', { exact: true }).filter({ visible: true })).toHaveText('GV, UAB Gavort')

  // Employed by two companies at once (WARE-88): Employ… is an employee's too, offering the companies not employing him.
  await employment.getByRole('button', { name: 'Employ…' }).click()
  await expect(employ.getByLabel('Company').locator('option')).not.toContainText(['UAB Gavort'])
  await employ.getByLabel('Company').selectOption({ label: 'UAB Statyba' })
  await employ.getByRole('button', { name: 'Employ', exact: true }).click()
  await expect(employ).toBeHidden()
  // Both under Employed by, in the header and in the list; the earlier period at UAB Statyba stays under Earlier.
  await expect(employedBy.getByRole('listitem')).toHaveCount(2)
  await expect(employedBy).toContainText('UAB Statyba')
  await expect(employedBy.getByTitle('UAB Gavort', { exact: true })).toHaveText('GV, UAB Gavort')
  await expect(earlier.getByRole('listitem')).toHaveCount(1)
  await expect(pane.getByTitle('UAB Gavort', { exact: true })).toHaveCount(2)
  await expect(row).toContainText('UAB Statyba')
  await expect(row.getByTitle('UAB Gavort', { exact: true }).filter({ visible: true })).toHaveText('GV, UAB Gavort')

  // End Employment… asks which one ends; he stays an employee of the other.
  await employment.getByRole('button', { name: 'End Employment…' }).click()
  const end = page.getByRole('dialog', { name: 'End Employment: Lukas Kandidatas' })
  await expect(end).toContainText('Employed by several companies: choose the one they leave.')
  await end.getByLabel('Company').selectOption({ label: 'UAB Statyba' })
  await expect(end).toContainText('At UAB Statyba. They stay employed by UAB Gavort')
  await end.getByRole('button', { name: 'End Employment', exact: true }).click()
  await expect(end).toBeHidden()
  await expect(page.getByText('Lukas Kandidatas’s employment at UAB Statyba ended.')).toBeVisible()
  await expect(employedBy.getByRole('listitem')).toHaveCount(1)
  await expect(employedBy.getByTitle('UAB Gavort', { exact: true })).toHaveText('GV, UAB Gavort')
  await expect(earlier.getByRole('listitem')).toHaveCount(2)
  await expect(pane.getByText('Former employee', { exact: true })).toHaveCount(0)
  await expect(row).toBeVisible()
  await expect(row).not.toContainText('UAB Statyba')

  // End Employment of the last one, asking no more which: a former employee, the badge says so.
  await employment.getByRole('button', { name: 'End Employment…' }).click()
  await expect(end.getByLabel('Company')).toHaveCount(0)
  await expect(end).toContainText('At UAB Gavort. They become a former employee')
  await end.getByRole('button', { name: 'End Employment', exact: true }).click()
  await expect(end).toBeHidden()
  await expect(employment).toContainText('Not employed now: a former employee.')
  await expect(pane.getByText('Former employee', { exact: true })).toBeVisible()
  await tabs.getByRole('button', { name: /^Former/ }).click()
  await expect(row).toBeVisible()
  await tabs.getByRole('button', { name: /^Employed/ }).click()
  await expect(row).toHaveCount(0)
  // An employee not submitted has no Migris tag.
  await expect(page.getByRole('row', { name: /Ona Kazlauskienė/ })).toBeVisible()
  await expect(page.getByRole('row', { name: /Ona Kazlauskienė/ }).locator('[data-slot=badge]').filter({ hasText: /^Migris/ })).toHaveCount(0)
})

test('People: ticks are kept and counted when a search or tab hides them, so people found one at a time add up (WARE-63)', async () => {
  await openTab('People')
  const tabs = page.getByRole('group', { name: 'Show' })
  const search = page.getByRole('searchbox', { name: 'Search employees' })
  const bar = page.getByRole('region', { name: 'Export People' })
  const ona = page.getByRole('row', { name: /Ona Kazlauskienė/ })
  const lukas = page.getByRole('row', { name: /Lukas Kandidatas/ })
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  await ona.getByRole('cell').nth(2).click()
  await expect(bar).toContainText('1 selected')
  // A search that hides her keeps her ticked and counted.
  await search.fill('Lukas')
  await expect(ona).toHaveCount(0)
  await expect(bar).toContainText('1 selected')
  // Another tab finds the next one, and the count grows.
  await tabs.getByRole('button', { name: /^Former/ }).click()
  await lukas.getByRole('cell').nth(2).click()
  await expect(bar).toContainText('2 selected')
  // Back on Employees with no search, she is still ticked; Export takes both.
  await search.fill('')
  await tabs.getByRole('button', { name: /^Employed/ }).click()
  await expect(ona.getByRole('checkbox', { name: 'Select Ona Kazlauskienė' })).toBeChecked()
  await expect(bar).toContainText('2 selected')
  await bar.getByRole('button', { name: 'Export 2…' }).click()
  const sheet = page.getByRole('dialog', { name: 'Export People' })
  await expect(sheet.getByText('2 selected', { exact: true })).toBeVisible()
  await sheet.getByRole('button', { name: 'Cancel' }).click()
  await expect(sheet).toBeHidden()
  // Cancel clears every tick, the hidden ones too.
  await bar.getByRole('button', { name: 'Cancel' }).click()
  await expect(bar).toBeHidden()
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  await expect(bar).toContainText('0 selected')
  await page.keyboard.press('Escape')
  await expect(bar).toBeHidden()
})

test('a reorder link starts the order with the item at the quantity given; the stepper changes it', async () => {
  // A dashboard's Reorder carries the employee, the item and the quantity given last time in the address.
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
  const employeeId = /\/people\/([0-9a-f-]{36})$/.exec(page.url())![1]
  await openTab('Item Catalogue')
  await page.getByRole('link', { name: 'Protective gloves' }).click()
  const itemId = /\/catalogue\/([0-9a-f-]{36})$/.exec(page.url())![1]

  await page.goto(`/orders/new?employee=${employeeId}&item=${itemId}:10`)
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')
  await expect(page.getByRole('combobox', { name: 'Assigned to' })).toHaveAttribute('placeholder', /Ona Kazlauskienė/)
  // The address drops the reorder, so a reload keeps the draft without adding the items again.
  await expect(page).toHaveURL(/\/orders\/new$/)
  await page.reload()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')

  await page.getByRole('button', { name: 'One more Protective gloves' }).click()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('11')
  await page.getByRole('button', { name: 'One fewer Protective gloves' }).click()
  await expect(page.getByLabel('Quantity of Protective gloves')).toHaveValue('10')

  page.once('dialog', (d) => void d.accept())
  await clearOrder()
  await expect(page.getByText('No items yet.')).toBeVisible()
})

test('Orders beside an open order: one line a row; J and K move through it, Escape closes it', async () => {
  await openTab('Orders')
  const detail = await openOrder(recordNumber)
  await expect(detail.getByRole('heading', { name: recordNumber })).toBeVisible()
  // Beside the order the list keeps its short columns, one line a row, rather than stacking.
  await expect(page.getByRole('columnheader', { name: 'Record' })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: 'Usage time' })).toHaveCount(0)
  expect((await page.getByRole('row', { name: new RegExp(recordNumber) }).boundingBox())!.height, 'an Orders row beside an order').toBeLessThan(48)
  await expect(detail.getByText('next or previous order')).toBeVisible()
  const opened = page.url()
  await page.keyboard.press('k')
  await expect(page).not.toHaveURL(opened)
  await expect(page.getByRole('row', { name: new RegExp(recordNumber) })).not.toHaveAttribute('aria-current', 'true')
  await page.keyboard.press('j')
  await expect(page).toHaveURL(opened)
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/\/orders$/)
  await expect(page.getByRole('columnheader', { name: 'Usage time' })).toHaveCount(0)
  // WARE-25: the order just closed stays marked in the list, no longer the open one.
  const closedRow = page.getByRole('row', { name: new RegExp(recordNumber) })
  await expect(closedRow).toHaveAttribute('data-state', 'selected')
  await expect(closedRow).not.toHaveAttribute('aria-current', 'true')

  // WARE-42: a tab that leaves the open (given) order out of the list closes it, its row mark
  // with it, and nothing opens in its place; a tab that still lists it keeps it open and marked.
  const tabs = page.locator('[data-slot=filter-bar]')
  const row = page.getByRole('row', { name: new RegExp(recordNumber) })
  await openOrder(recordNumber)
  await tabs.getByRole('button', { name: /^Given/ }).click()
  await expect(row).toHaveAttribute('aria-current', 'true')
  await expect(detail.getByRole('heading', { name: recordNumber })).toBeVisible()
  await tabs.getByRole('button', { name: /^Ordered/ }).click()
  await expect(page).toHaveURL(/\/orders$/)
  await expect(detail).toHaveCount(0)
  await tabs.getByRole('button', { name: /^All/ }).click()
  await expect(row).toBeVisible()
  await expect(page.locator('[data-slot=table-row][aria-current=true]')).toHaveCount(0)
  await expect(detail).toHaveCount(0)
  // The user opens the next one.
  await openOrder(recordNumber)
  await expect(detail.getByRole('heading', { name: recordNumber })).toBeVisible()
  await page.keyboard.press('Escape')
})

test('desktop power layer: relative dates, a record previewed on hover, Compact rows kept per user', async () => {
  await openTab('Orders')
  const row = page.getByRole('row', { name: new RegExp(recordNumber) })
  // This run's orders are from today (or, run across midnight, yesterday); the exact time is on hover.
  const when = row.locator('time:visible')
  await expect(when).toHaveText(/^(Today|Yesterday) \d{2}:\d{2}$/)
  await expect(when).toHaveAttribute('title', /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)

  // Hovering the record number shows the order without leaving the list.
  await row.getByRole('link', { name: recordNumber, exact: true }).hover()
  const preview = page.locator('[data-slot=record-preview]')
  await expect(preview).toContainText(recordNumber)
  await expect(preview).toContainText(/Total\s*€/)
  await page.getByRole('heading', { name: 'Orders', exact: true }).hover()
  await expect(preview).toBeHidden()

  const height = async () => (await row.boundingBox())!.height
  const comfortable = await height()
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByRole('dialog', { name: 'Search or jump to' }).getByRole('combobox').fill('compact')
  await page.getByRole('option', { name: 'Compact table rows' }).click()
  await expect.poll(height, { message: 'a compact Orders row' }).toBeLessThanOrEqual(33)
  expect(comfortable).toBeGreaterThan(33)
  // Saved for this user on this device: a reload keeps it; Account switches it back.
  await page.reload()
  await expect.poll(height).toBeLessThanOrEqual(33)
  await page.goto('/account')
  const rows = page.getByRole('group', { name: 'Table rows' })
  await expect(rows.getByRole('button', { name: 'Compact' })).toHaveAttribute('aria-pressed', 'true')
  await rows.getByRole('button', { name: 'Comfortable' }).click()
  await expect(rows.getByRole('button', { name: 'Comfortable' })).toHaveAttribute('aria-pressed', 'true')
  await openTab('Orders')
  await expect.poll(height).toBeGreaterThan(33)
})

test('desktop sidebar: Collapse sidebar in the page header leaves its icons alone, names as tooltips, kept per user and in Administration; Expand sidebar brings it back', async () => {
  // WARE-75. The test's window is 1280px wide, xl: the sidebar.
  const nav = page.getByRole('navigation', { name: 'Main' })
  // The navigation's own aside, not a list's detail pane.
  const width = async () => (await nav.locator('xpath=ancestor::aside').boundingBox())!.width
  await openTab('Orders')
  expect(await width()).toBe(240)
  await expect(nav.getByRole('button', { name: 'Workwear', exact: true })).toBeVisible()
  // The switch starts the page header, before the screen's title.
  const header = page.locator('[data-slot=page-header]')
  await expect(header.getByRole('button').first()).toHaveAccessibleName('Collapse sidebar')
  await header.getByRole('button', { name: 'Collapse sidebar' }).click()
  // 4rem of icons, its sections as links (Orders with its own link again), the Workwear group gone; no words
  // under the icons, as the tablet's rail has: an icon's name is a tooltip beside it.
  await expect.poll(width).toBe(64)
  await expect(nav.getByRole('button', { name: 'Workwear', exact: true })).toBeHidden()
  const orders = nav.getByRole('link', { name: 'Orders' })
  await expect(orders).toBeVisible()
  await expect(orders.locator('span[aria-hidden]', { hasText: 'Orders' })).toBeHidden()
  await orders.hover()
  await expect(page.locator('[data-slot=tooltip-content]', { hasText: 'Orders' })).toBeVisible()
  // The foot's items too, in the same tooltip.
  await page.getByRole('button', { name: 'Sign out' }).filter({ visible: true }).hover()
  await expect(page.locator('[data-slot=tooltip-content]', { hasText: 'Sign out' })).toBeVisible()
  // Saved for this user on this device: a reload keeps it, and Administration (one origin) has it too.
  await page.reload()
  await expect.poll(width).toBe(64)
  await openTab('Users')
  await expect.poll(width).toBe(64)
  await nav.getByRole('link', { name: 'Audit log' }).hover()
  await expect(page.locator('[data-slot=tooltip-content]', { hasText: 'Audit log' })).toBeVisible()
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  await expect.poll(width).toBe(240)
  await openTab('Orders')
  await expect.poll(width).toBe(240)
  await expect(page.getByRole('button', { name: 'Collapse sidebar' })).toBeVisible()
  // A tablet's rail has no switch, and its words under the icons, whatever is saved.
  const before = page.viewportSize()!
  await page.setViewportSize({ width: 1024, height: 768 })
  await expect(page.getByRole('button', { name: /(Collapse|Expand) sidebar/ })).toBeHidden()
  await page.setViewportSize(before)
})

test('Company Assets: Add SIM, Change Status saved at once, a duplicate names the card', async () => {
  // The section opens on its SIM Cards screen.
  await openTab('Company Assets')
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  await expect(page.getByRole('heading', { name: 'SIM Cards', exact: true })).toBeVisible()
  await expect(page.getByText(/No SIMs yet/)).toBeVisible()
  // One card, in the Office and Not Activated, with the next number suggested (§4).
  await page.getByRole('button', { name: 'Add SIM' }).click()
  const form = page.getByRole('dialog')
  await expect(form.getByLabel('Inventory No.')).toHaveValue('SIM-000001')
  await form.getByLabel('SIM No.').fill('0089370011')
  // The providers listed on Settings, the default one chosen.
  await expect(form.getByLabel('Provider')).toHaveValue('Telia')
  await expect(form.getByLabel('Provider').getByRole('option')).toHaveText(['Choose a provider', 'Bitė', 'Telia'])
  // And the default Non-return Value set there; this card goes without one, which Give SIM then asks for.
  await expect(form.getByLabel('Non-return Value')).toHaveValue('25.00')
  await form.getByLabel('Non-return Value').fill('')
  // The default plan too, which this card changes.
  await expect(form.getByLabel('Plan')).toHaveValue('Biz 5 GB')
  // A plan as long as real ones run: the register wraps it rather than scrolling sideways (phone and tablet: …).
  await form.getByLabel('Plan').fill('Verslo planas: neriboti pokalbiai ir SMS, 50 GB duomenų, tarptinklinis ryšys ES')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('SIM-000001 added.')).toBeVisible()
  // The card just added opens beside the register (WARE-56); Escape closes it, and the register has its columns back.
  await expect(page).toHaveURL(/\/assets\/sim-cards\/[0-9a-f-]{36}$/)
  await expect(page.getByRole('complementary', { name: 'SIM', exact: true })).toContainText('SIM-000001')
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  const card = page.getByRole('row', { name: /SIM-000001/ })
  await expect(card).toContainText('0089370011')
  // Prepare Activation Email: the template edited on Mail Templates, to the provider's e-mail on Settings.
  await card.getByRole('button', { name: 'More actions for SIM-000001' }).click()
  await page.getByRole('menuitem', { name: 'Prepare Activation Email' }).click()
  const activation = page.getByRole('dialog')
  await expect(activation.getByLabel('To', { exact: true })).toHaveValue('verslas@telia.lt')
  await expect(activation.getByLabel('Cc', { exact: true })).toHaveValue(admin.email)
  await expect(activation.getByLabel('Subject', { exact: true })).toHaveValue('Please activate 0089370011')
  // Send Email opens the user's mail app with it all filled in; nothing is sent from the app.
  const send = activation.getByRole('link', { name: 'Send Email' })
  await expect(send).toHaveAttribute('href', /^mailto:verslas@telia\.lt\?cc=e2e-admin%40example\.com&subject=Please%20activate%200089370011&body=Hello%2C%0D%0A/)
  await activation.getByRole('button', { name: 'Close' }).last().click()
  await expect(activation).toBeHidden()
  // The register copies nothing: the numbers are copied on the card.
  await expect(card.getByRole('button', { name: /^Copy/ })).toHaveCount(0)
  // A SIM is known by its numbers: the phone number (none yet) over the SIM No. first, then who holds it or where
  // it is (Office, Unknown) in one Employee column, with no Location column.
  // (No column selects cards while browsing: Change Status… and Export start select mode, WARE-45.)
  await expect(page.getByRole('checkbox', { name: 'Select every SIM on this page' })).toHaveCount(0)
  await expect(page.getByRole('columnheader').nth(0)).toHaveText(/^Phone \/ SIM/)
  await expect(page.getByRole('columnheader').nth(1)).toHaveText(/^Employee/)
  await expect(page.getByRole('columnheader', { name: 'Location', exact: true })).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: /Inventory No\./ })).toHaveCount(0)
  await expect(card.getByRole('link', { name: 'No phone number yet 0089370011' })).toBeVisible()
  await expect(card.getByText('Not Activated', { exact: true })).toBeVisible()
  // Its Not Activated badge says what to do (a tooltip in the register's row); it can be given all the same.
  await expect(card.getByText('Not Activated', { exact: true })).toHaveAccessibleDescription(
    'This card is not activated. Email your provider, then change its status to Active.',
  )
  await expect(card).toContainText('Office')
  // No tiles here: the tabs count instead.
  await expect(page.getByRole('list', { name: 'Key figures' })).toHaveCount(0)
  await expect(page.getByRole('group', { name: 'Status', exact: true }).getByRole('button', { name: /^In Office\s*1/ })).toBeVisible()
  // A Not Activated card can be given before its provider activates it: the row offers Give SIM.
  await expect(card.getByRole('button', { name: 'Give SIM' })).toBeVisible()
  // Change Status under ⋯: the three statuses on this screen, saved at once with no confirmation (§5).
  await card.getByRole('button', { name: 'More actions for SIM-000001' }).click()
  await expect(page.getByText(/Email your provider to activate this SIM/)).toBeVisible()
  await page.getByRole('menuitemradio', { name: 'Active' }).click()
  await expect(page.getByText('SIM-000001: status changed to Active.')).toBeVisible()
  await expect(card.getByText('Active', { exact: true })).toBeVisible()
  await expect(card).toContainText('Office')
  // Several at once (a batch the provider confirmed): Change Status… starts select mode, whose checkboxes are there
  // only then; a click on a row ticks it and does not open the card.
  await expect(card.getByRole('checkbox')).toHaveCount(0)
  await page.getByRole('button', { name: 'Change Status…' }).click()
  const chosen = page.getByRole('region', { name: 'Change Status' })
  await card.getByRole('checkbox', { name: 'Select SIM-000001' }).click()
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  await expect(chosen).toContainText('1 selected')
  await chosen.getByRole('button', { name: 'Change Status of the selected SIMs' }).click()
  await page.getByRole('menuitem', { name: 'Blocked' }).click()
  await expect(page.getByText('1 SIM: status changed to Blocked.')).toBeVisible()
  // Done, the mode ends: the bar and the checkboxes go.
  await expect(chosen).toHaveCount(0)
  await expect(card.getByText('Blocked', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Change Status…' }).click()
  await page.getByRole('checkbox', { name: 'Select every SIM on this page' }).check()
  await chosen.getByRole('button', { name: 'Change Status of the selected SIMs' }).click()
  await page.getByRole('menuitem', { name: 'Active' }).click()
  await expect(page.getByText('1 SIM: status changed to Active.')).toBeVisible()
  await expect(card.getByText('Active', { exact: true })).toBeVisible()
  // The same card again, its number typed with a space: refused, and the form opens the one registered.
  await page.getByRole('button', { name: 'Add SIM' }).click()
  await form.getByLabel('SIM No.').fill('0089 370011')
  await form.getByLabel('Provider').selectOption('Bitė')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByText('This SIM number is already registered.')).toBeVisible()
  await form.getByRole('button', { name: 'Open the existing SIM' }).click()
  await expect(page.getByLabel('Search SIMs')).toHaveValue('SIM-000001')
  await expect(page.getByRole('row', { name: /SIM-000001/ })).toBeVisible()
  // Each tab counts what choosing it would list, under the search: the one card, in the Office.
  const tabs = page.getByRole('group', { name: 'Status', exact: true })
  await expect(tabs.getByRole('button')).toHaveText(['All1', 'In Office1', 'With Employees0'])
  // One tab at a time; a tab sets Location.
  await tabs.getByRole('button', { name: /^With Employees/ }).click()
  await expect(tabs.getByRole('button', { name: /^With Employees/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(tabs.getByRole('button', { name: /^In Office/ })).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByRole('combobox', { name: 'Location' })).toHaveText(/With Employee/)
  await expect(page.getByText('No SIMs match these filters.')).toBeVisible()
  await page.getByRole('button', { name: 'Clear filters' }).first().click()
  await expect(page.getByRole('row', { name: /SIM-000001/ })).toBeVisible()
})

test('Company Assets: give a SIM against its printed form, mark it not returned, then register its return', async () => {
  await openTab('Company Assets')
  await page.getByRole('link', { name: /0089370011/ }).click()
  // The card opens beside the register, as an order beside Orders, at an address of its own; its row stays marked.
  const pane = page.getByRole('complementary', { name: 'SIM', exact: true })
  await expect(page).toHaveURL(/\/assets\/sim-cards\/[0-9a-f-]{36}$/)
  // Its numbers lead, large: with no phone number yet, the SIM No. is the heading; the inventory number follows.
  await expect(pane.getByRole('heading', { name: '0089370011' })).toBeVisible()
  await expect(pane.getByText('Inventory No. SIM-000001')).toBeVisible()
  await expect(page.getByRole('row', { name: /0089370011/ })).toHaveAttribute('aria-current', 'true')
  await expect(page.getByRole('heading', { name: 'SIM Cards', exact: true })).toBeVisible()
  // The card's Changes are closed at first; open them (they stay open on its page).
  const openChanges = async () => {
    const toggle = pane.getByRole('region', { name: 'Changes' }).getByRole('button', { name: 'Changes', exact: true })
    if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click()
  }
  await expect(pane.getByRole('region', { name: 'Changes' }).getByRole('button', { name: 'Changes', exact: true })).toHaveAttribute('aria-expanded', 'false')
  await expect(pane.getByRole('region', { name: 'Changes' }).getByRole('button', { name: 'About Changes' })).toBeVisible()
  // So are its Assignments, with their count; giving opens them, so the new one shows.
  await expect(pane.getByRole('button', { name: /^Assignments/ })).toHaveAttribute('aria-expanded', 'false')
  await expect(pane.getByRole('button', { name: /^Assignments/ })).toHaveText(/^Assignments\s*0$/)
  await expect(pane.getByText('No one')).toBeVisible()
  // Edit adds the phone number (a card without one could be given all the same).
  await pane.getByRole('button', { name: 'More actions for SIM-000001' }).click()
  // Not given yet: no form to print again, in ⋯ or as a tool.
  await expect(page.getByRole('menuitem', { name: 'Print Form' })).toHaveCount(0)
  await expect(pane.getByRole('button', { name: 'Print Form', exact: true })).toHaveCount(0)
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  const edit = page.getByRole('dialog')
  await edit.getByLabel('Phone No.').fill('+370 612 40118')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('SIM-000001 saved.')).toBeVisible()
  // The phone number (now the heading) over the SIM No., one copy button for both (the register has none).
  // Each after its small label, which shows without hover (a phone has none).
  await expect(pane.getByRole('heading', { name: 'Phone No. +370 612 40118' })).toBeVisible()
  await expect(pane.getByRole('heading', { name: 'Phone No. +370 612 40118' }).getByText('Phone No.', { exact: true })).toBeVisible()
  // The SIM No. was the heading until the phone number came; now a line under it.
  await expect(pane.getByText('SIM No. 0089370011').getByText('SIM No.', { exact: true })).toBeVisible()
  await expect(pane.getByRole('button', { name: /^Copy/ })).toHaveCount(1)
  await expect(pane.getByRole('button', { name: 'Copy the numbers of SIM-000001' })).toBeVisible()

  // Give SIM: three steps, what is left always beside the button (§6).
  await pane.getByRole('button', { name: 'Give SIM' }).click()
  const give = page.getByRole('dialog')
  await expect(give.getByText('Choose the employee.')).toBeVisible()
  await give.getByRole('combobox', { name: 'Employee' }).fill('Ona')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  await expect(give.getByText('Fill in the non-return value: the form needs it.')).toBeVisible()
  await give.getByLabel('Non-return Value').fill('25.00')
  await expect(give.getByText('Print the form, then have it signed.')).toBeVisible()
  await expect(give.getByRole('region', { name: 'Print the form and have it signed' })).toHaveAttribute('aria-current', 'step')
  await expect(give.getByLabel('The employee has signed the printed form')).toBeDisabled()
  // Print Form prints the form the API would store from this page, with no tab
  // of its own: on paper the form alone, the sheet hidden. Printing is not giving (§8).
  const printed = () => page.evaluate(() => (window as unknown as { __printed?: number }).__printed ?? 0)
  const before = await printed()
  await give.getByRole('button', { name: 'Print Form' }).click()
  await expect.poll(printed).toBe(before + 1)
  await page.emulateMedia({ media: 'print' })
  const paper = page.locator('#print-in-place')
  await expect(paper.getByRole('heading', { name: /SIM Assignment Form/ })).toBeVisible()
  await expect(paper.getByText('Ona Kazlauskienė')).toBeVisible()
  await expect(paper.getByText('€25.00')).toBeVisible()
  await expect(give).toBeHidden()
  await page.emulateMedia({ media: 'screen' })
  await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
  await expect(paper).toHaveCount(0)
  await expect(give.getByRole('button', { name: 'Print again' })).toBeVisible()
  // Download PDF: the same form as a file, from the API.
  const [pdf] = await Promise.all([page.waitForEvent('download'), give.getByRole('button', { name: 'Download PDF' }).click()])
  expect(pdf.suggestedFilename()).toMatch(/^assignment-form-SIM-000001-\d{4}-\d{2}-\d{2}\.pdf$/)
  // Safari may reload the page while the print tab is in front: Give SIM again
  // brings back the details and the printed mark, so the paper can be ticked.
  await page.reload()
  await pane.getByRole('button', { name: 'Give SIM' }).click()
  // Printed, the details fold to one line.
  await expect(give.getByText(/Ona Kazlauskienė · .* · €25\.00/)).toBeVisible()
  await expect(give.getByText('Printed. Once the employee has signed it, tick below.')).toBeVisible()
  await expect(give.getByText('Ask the employee to sign the printed form before handing over the SIM.')).toBeVisible()
  await give.getByLabel('The employee has signed the printed form').check()
  await expect(give.getByText('Ready: give the SIM.')).toBeVisible()
  // A change to the form after printing takes the tick away and asks for a reprint.
  await give.getByRole('button', { name: 'Change' }).click()
  const today = await give.getByLabel('Given Date').inputValue()
  const yesterday = new Date(Date.parse(`${today}T12:00:00Z`) - 86_400_000).toISOString().slice(0, 10)
  await give.getByLabel('Given Date').fill(yesterday)
  await expect(give.getByText(/The form changed after printing/)).toBeVisible()
  await expect(give.getByLabel('The employee has signed the printed form')).not.toBeChecked()
  await give.getByLabel('Given Date').fill(today)
  await give.getByLabel('The employee has signed the printed form').check()
  await give.getByRole('button', { name: 'Give SIM' }).click()
  await expect(page.getByText('SIM given to Ona Kazlauskienė.')).toBeVisible()
  // Printing changed nothing but is the user's activity: in the card's Changes.
  await openChanges()
  await expect(pane.getByRole('region', { name: 'Changes' }).getByText('Form printed').first()).toBeVisible()
  // One action changed the holder, the location, the form and the history (§7).
  await expect(pane.getByRole('link', { name: 'Ona Kazlauskienė' }).first()).toBeVisible()
  await expect(pane.getByText('With Employee')).toBeVisible()
  // In the list beside it, the Employee column names the holder, linked to their page.
  await expect(page.getByRole('row', { name: /0089370011/ }).getByRole('link', { name: 'Ona Kazlauskienė' })).toBeVisible()
  const assignments = pane.getByRole('region', { name: 'Assignments' })
  await expect(assignments.getByText('Paper form signed')).toBeVisible()
  await expect(assignments.getByRole('button', { name: 'Print form again' })).toBeVisible()
  await expect(assignments.getByRole('button', { name: 'Download PDF' })).toBeVisible()
  await expect(pane.getByRole('button', { name: 'Give SIM' })).toHaveCount(0)
  // Held, the signed form prints again from its tool as often as asked, without opening Assignments.
  for (let i = 0; i < 2; i++) {
    const was = await printed()
    await pane.getByRole('button', { name: 'Print Form', exact: true }).click()
    await expect.poll(printed).toBe(was + 1)
    await expect(page.locator('#print-in-place').getByText('Ona Kazlauskienė')).toBeAttached()
    await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
    await expect(page.locator('#print-in-place')).toHaveCount(0)
  }

  // Upload Signed Form (§9): Signed Copy Missing until a scan is in. A file that is
  // not what its name says is refused; the copy downloads as it was sent.
  await expect(assignments.getByText('Signed Copy Missing')).toBeVisible()
  const picker = assignments.getByLabel('Upload Signed Form')
  await picker.setInputFiles({ name: 'form.pdf', mimeType: 'application/pdf', buffer: Buffer.from('<html>not a scan</html>') })
  await expect(assignments.getByRole('alert')).toHaveText('Choose a PDF, JPEG or PNG file.')
  const scan = Buffer.from('%PDF-1.4\n1 0 obj << >> endobj\n%%EOF\n')
  await picker.setInputFiles({ name: 'Ona signed form.pdf', mimeType: 'application/pdf', buffer: scan })
  await expect(page.getByText('Signed copy of SIM-000001 uploaded.')).toBeVisible()
  await expect(assignments.getByText('Signed Copy Uploaded')).toBeVisible()
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    assignments.getByRole('button', { name: 'Download Ona signed form.pdf' }).click(),
  ])
  expect(download.suggestedFilename()).toBe('Ona signed form.pdf')
  expect((await readFile(await download.path())).equals(scan)).toBe(true)

  // Mark as Not Returned, and the blocking email offered next (§13, §14).
  await pane.getByRole('button', { name: 'More actions for SIM-000001' }).click()
  await page.getByRole('menuitem', { name: 'Mark as Not Returned' }).click()
  const mark = page.getByRole('dialog')
  await mark.getByLabel('Whereabouts unknown').check()
  await mark.getByLabel('Comment').fill('Left without notice')
  await mark.getByRole('button', { name: 'Mark as Not Returned' }).click()
  const email = page.getByRole('dialog')
  await expect(email.getByText('SIM-000001 marked as not returned. Next: ask the provider to block the card.')).toBeVisible()
  // From its mail template: to the provider's e-mail, with the company's name, both on Settings.
  await expect(email.getByLabel('To', { exact: true })).toHaveValue('verslas@telia.lt')
  await expect(email.getByLabel('Subject', { exact: true })).toHaveValue('SIM blocking request - +370 612 40118')
  await expect(email.getByLabel('Message', { exact: true })).toHaveValue(/SIM number: 0089370011\nCompany: UAB Gavort/)
  // No Cc in the default text; Send Email has the rest.
  await expect(email.getByLabel('Cc', { exact: true })).toHaveCount(0)
  await expect(email.getByRole('link', { name: 'Send Email' })).toHaveAttribute('href', /^mailto:verslas@telia\.lt\?subject=SIM%20blocking%20request%20-%20%2B370%20612%2040118&body=/)
  await email.getByRole('button', { name: 'Close' }).last().click()
  // Unknown, the last holder kept; still Active: preparing the email changes nothing.
  await expect(pane.getByText('Unknown', { exact: true }).first()).toBeVisible()
  await expect(pane.getByText('Not Returned').first()).toBeVisible()
  await expect(pane.getByText('Active', { exact: true }).first()).toBeVisible()
  // In the list: the Employee column says Unknown, with the Not Returned mark; the card keeps the last holder.
  await openTab('Company Assets')
  const heldRow = page.getByRole('row', { name: /SIM-000001/ })
  await expect(heldRow.getByRole('link', { name: 'Ona Kazlauskienė' })).toHaveCount(0)
  await expect(heldRow.getByRole('cell').filter({ hasText: /^Unknown/ })).toHaveText(/^Unknown\s*Not Returned$/)
  await heldRow.getByRole('link', { name: /0089370011/ }).click()

  // Return: back in the office, the status and the mark kept (§11). One word; its tooltip says what it does.
  await page.mouse.move(0, 0)
  await pane.getByRole('button', { name: 'Return', exact: true }).hover()
  await expect(page.locator('[data-slot=tooltip-content]')).toContainText('Register that the SIM card is physically back in the office.')
  await page.mouse.move(0, 0)
  await pane.getByRole('button', { name: 'Return', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Register Return to Office' }).click()
  await expect(page.getByText('SIM-000001 is back in the office.')).toBeVisible()
  await expect(pane.getByText('No one')).toBeVisible()
  await expect(assignments.getByText(/· Returned /)).toBeVisible()
  await expect(assignments.getByText('Not Returned', { exact: true })).toBeVisible()
  await expect(pane.getByRole('button', { name: 'Give SIM' })).toBeVisible()
  // Its Changes tell the story.
  await openChanges()
  for (const change of ['Given to an employee', 'Signed copy uploaded', 'Marked as Not Returned', 'Returned to the office']) {
    await expect(pane.getByText(change, { exact: true }).first()).toBeVisible()
  }
  // Escape closes it; the register stays as it was.
  await page.keyboard.press('Escape')
  await expect(pane).toHaveCount(0)
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  await expect(page.getByRole('row', { name: /0089370011/ })).not.toHaveAttribute('aria-current', 'true')
})

test('Company Assets on the employee page, in ⌘K and on the Dashboard; a holder is not deleted', async () => {
  // Given SIM on her page: the card she held, returned (§18).
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė', exact: true }).click()
  const givenSim = page.getByRole('region', { name: /^Given SIM/ })
  // Closed at first, with its count, what it is behind its ⓘ, and Give SIM beside it.
  const givenSimToggle = givenSim.getByRole('button', { name: /^Given SIM/ })
  await expect(givenSimToggle).toHaveAttribute('aria-expanded', 'false')
  await expect(givenSimToggle).toHaveText(/^Given SIM\s*1$/)
  await expect(givenSim.getByRole('button', { name: 'About Given SIM' })).toHaveAccessibleDescription('The SIMs this employee holds, then those held before.')
  await expect(givenSim.getByRole('link', { name: 'SIM-000001' })).toHaveCount(0)
  await givenSimToggle.click()
  await expect(givenSim.getByRole('link', { name: 'SIM-000001' })).toBeVisible()
  await expect(givenSim).toContainText('Returned')
  // Give SIM from her page: she is already chosen; the cards in the office are listed with their status (§6).
  await givenSim.getByRole('button', { name: 'Give SIM' }).click()
  const give = page.getByRole('dialog')
  await expect(give.getByRole('combobox', { name: 'Employee' })).toHaveAttribute('placeholder', 'Ona Kazlauskienė')
  await expect(give.getByText('Choose a SIM.')).toBeVisible()
  const card = give.getByRole('radio', { name: /SIM-000001/ })
  await expect(card).toContainText('Active')
  await card.click()
  await expect(card).toHaveAttribute('aria-checked', 'true')
  await give.getByRole('button', { name: 'Print Form' }).click()
  await expect(page.locator('#print-in-place').getByText('Ona Kazlauskienė')).toBeAttached()
  await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
  await give.getByLabel('The employee has signed the printed form').check()
  await give.getByRole('button', { name: 'Give SIM' }).click()
  await expect(page.getByText('SIM given to Ona Kazlauskienė.')).toBeVisible()
  await expect(givenSim).toContainText('Not returned yet')
  // Leaving never returns a card: while she holds one she is not deleted, and the app says which (§2).
  await page.getByRole('button', { name: 'Actions', exact: true }).click()
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('option', { name: 'Delete employee…' }).click()
  await expect(page.getByText(/This employee still holds SIM-000001/)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Ona Kazlauskienė' })).toBeVisible()

  // ⌘K finds the card by its phone number, typed with a space.
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  await palette.getByRole('combobox').fill('612 40')
  const found = palette.getByRole('option', { name: /^SIM-000001 · \+370 612 40118/ })
  await expect(found).toContainText('Ona Kazlauskienė')
  await found.click()
  await expect(page).toHaveURL(/\/assets\/[0-9a-f-]{36}$/)
  // Back in the office, for the steps after this one.
  await page.getByRole('main').getByRole('button', { name: 'Return', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Register Return to Office' }).click()
  await expect(page.getByText('SIM-000001 is back in the office.')).toBeVisible()

  // The Dashboard's Company Assets card opens the register on the figure's tab: In Office and With Employees
  // are SIM Cards' tabs too, each setting Location to Office or With Employee.
  await openTab('Dashboard')
  const assetsCard = page.getByRole('region', { name: 'Company Assets' })
  await expect(assetsCard.getByRole('link', { name: /Total SIMs\s*1/ })).toBeVisible()
  await assetsCard.getByRole('link', { name: /In Office\s*1/ }).click()
  await expect(page).toHaveURL(/\/assets\/sim-cards\?show=in-office$/)
  await expect(page.getByRole('combobox', { name: 'Location' })).toHaveText(/Office/)
  await expect(page.getByRole('group', { name: 'Status', exact: true }).getByRole('button', { pressed: true })).toHaveText([/^In Office/])
  await openTab('Dashboard')
  await assetsCard.getByRole('link', { name: /With Employees\s*0/ }).click()
  await expect(page).toHaveURL(/\/assets\/sim-cards\?show=with-employees$/)
  await expect(page.getByRole('combobox', { name: 'Location' })).toHaveText(/With Employee/)
  await expect(page.getByRole('group', { name: 'Status', exact: true }).getByRole('button', { pressed: true })).toHaveText([/^With Employees/])
  // SIM Cards has no Not Returned filter: that figure opens the whole register.
  await openTab('Dashboard')
  await assetsCard.getByRole('link', { name: /Not Returned\s*0/ }).click()
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  await expect(page.getByRole('combobox', { name: 'Location' })).toHaveText(/Any location/)
})

test('Document Vault: a certificate uploaded on the employee page, found by her name typed without accents, its Changes recorded', async () => {
  // Documents on her page: Upload Document… links the certificate to her (ADR 0008).
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė', exact: true }).click()
  const documents = page.getByRole('region', { name: /^Documents/ })
  await documents.getByRole('button', { name: 'Upload Document…' }).click()
  const sheet = page.getByRole('dialog', { name: 'Upload Document' })
  await expect(sheet.getByText('Employee: Ona Kazlauskienė')).toBeVisible()
  // A web page is not a PDF: refused before anything is kept.
  const file = sheet.getByLabel('Choose File…')
  await file.setInputFiles({ name: 'cert.html', mimeType: 'text/html', buffer: Buffer.from('<html></html>') })
  await expect(sheet.getByText('Choose a PDF, JPEG or PNG file.')).toBeVisible()
  await file.setInputFiles({ name: 'Darbas_aukštyje.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n') })
  // Named after its file until the user names it.
  await expect(sheet.getByLabel('Title')).toHaveValue('Darbas aukštyje')
  await sheet.getByLabel('Title').fill('Darbas aukštyje')
  await sheet.getByRole('button', { name: 'Upload', exact: true }).click()
  await expect(page.getByText('Uploaded Darbas aukštyje.')).toBeVisible()
  await expect(documents.getByRole('link', { name: 'Darbas aukštyje' })).toBeVisible()

  // Document Vault finds it by her surname without its accents, and opens it beside the list.
  await openTab('Document Vault')
  await page.getByRole('searchbox').fill('kazlausk')
  await page.getByRole('link', { name: 'Darbas aukštyje' }).click()
  const pane = page.getByRole('complementary', { name: 'Document' })
  await expect(pane.getByRole('heading', { name: 'Darbas aukštyje' })).toBeVisible()
  await expect(pane.getByRole('link', { name: 'Ona Kazlauskienė' })).toBeVisible()
  await expect(pane.getByRole('button', { name: 'Download Darbas_aukštyje.pdf' })).toBeVisible()
  // Its text waits for the worker, which e2e does not run (outbox-service.md).
  await expect(pane.getByText('Waiting to be read')).toBeVisible()
  // Edit… renames it; its Changes say so.
  await pane.getByRole('button', { name: 'Edit…' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit Document' })
  await edit.getByLabel('Title').fill('Darbas aukštyje 2026')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(pane.getByRole('heading', { name: 'Darbas aukštyje 2026' })).toBeVisible()
  await pane.getByRole('button', { name: /^Changes/ }).click()
  await expect(pane.getByText('Document changed')).toBeVisible()
  await expect(pane.getByText('Document uploaded')).toBeVisible()

  // ⌘K finds it too, under Documents, and opens it in the vault.
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  await palette.getByRole('combobox').fill('kazlausk')
  const found = palette.getByRole('option', { name: /^Darbas aukštyje 2026/ })
  await expect(found).toBeVisible()
  await expect(palette.getByText('Documents', { exact: true })).toBeVisible()
  await found.click()
  await expect(page).toHaveURL(/\/vault\/[0-9a-f-]{36}$/)
})

test('Company Assets: a SIM card held since the import prints a form built now, dated 2026 08 03', async () => {
  // The go-live import gives a held card with no form (spec "Import SIM cards").
  execFileSync('go', ['run', './cmd/api', '-import-sims', '-', '-commit'], {
    cwd: repoRoot,
    env: apiEnv(),
    input: 'sim_no,phone_no,provider,employee_name,connection_status\n8937000000000000099,37060000099,Bitė,Ona Kazlauskienė,Active\n',
    stdio: ['pipe', 'ignore', 'inherit'],
  })
  // The previous step left SIM Cards open: load it again for the imported card.
  await openTab('Company Assets')
  await page.reload()
  await page.getByRole('row', { name: /\+370 600 00099/ }).click()
  const card = page.getByRole('article').filter({ hasText: '+370 600 00099' })
  const more = card.getByRole('button', { name: /^More actions for SIM-/ })
  // The import leaves the Non-return Value empty, and the form needs it: Print Form (a tool) says so.
  const printForm = card.getByRole('button', { name: 'Print Form', exact: true })
  await printForm.click()
  await expect(card.getByText('Fill in the Non-return Value with Edit: the form needs it.')).toBeVisible()
  await more.click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  const edit = page.getByRole('dialog')
  await edit.getByLabel('Non-return Value').fill('30.00')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  // Then it prints, as often as asked: the holder, the value and the fixed date; nothing is stored.
  const printed = () => page.evaluate(() => (window as unknown as { __printed?: number }).__printed ?? 0)
  for (let i = 0; i < 2; i++) {
    const was = await printed()
    await printForm.click()
    await expect.poll(printed).toBe(was + 1)
    const paper = page.locator('#print-in-place')
    await expect(paper.getByText('Ona Kazlauskienė')).toBeAttached()
    await expect(paper.getByText('€30.00')).toBeAttached()
    await expect(paper.getByText('2026 08 03').first()).toBeAttached()
    await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
    await expect(paper).toHaveCount(0)
  }
  await openSection(/^Assignments/)
  const assignments = card.getByRole('region', { name: 'Assignments' })
  await expect(assignments.getByText('Imported from the SIM card list: held before the app, no assignment form.')).toBeVisible()
  await expect(assignments.getByText('Paper form signed')).toHaveCount(0)
  // Back in the office, so the steps after this one see only their own holdings.
  await card.getByRole('button', { name: 'Return', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Register Return to Office' }).click()
  await expect(page.getByText(/is back in the office\./)).toBeVisible()
})

test('Equipment & Furniture is for the Equipment Assignments role alone, an administrator included', async () => {
  // Without it: Company Assets lists no screens, no figures on the Dashboard, and its addresses show the SIM cards.
  await openTab('Company Assets')
  await expect(page.getByRole('heading', { name: 'SIM Cards', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Equipment', exact: true })).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'SIM Cards' })).toHaveCount(0)
  await page.goto('/assets/equipment')
  await expect(page.getByRole('button', { name: 'Add SIM' })).toBeVisible()
  await openTab('Dashboard')
  const assetsCard = page.getByRole('region', { name: 'Company Assets' })
  await expect(assetsCard.getByRole('link', { name: /Total SIMs/ })).toBeVisible()
  await expect(assetsCard.getByRole('link', { name: /Total items/ })).toHaveCount(0)
  // Administrator does not have it, and cannot: it is the built-in role's.
  await openTab('Roles & permissions')
  await page.getByRole('row', { name: /^Administrator/ }).getByRole('button', { name: 'View Administrator' }).click()
  let dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('checkbox', { name: /^See Equipment & Furniture/ })).not.toBeChecked()
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await expect(page.getByRole('row', { name: /^Equipment Assignments/ })).toContainText('See Equipment & Furniture')
  // The administrator gives it to themselves on Users; the sign-in's next renewal carries it.
  await openTab('Users')
  await page.getByRole('button', { name: `Edit ${admin.name}` }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('checkbox', { name: /^Equipment Assignments/ }).check()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row', { name: new RegExp(admin.name) })).toContainText('Equipment Assignments')
  await openTab('Company Assets')
  await page.reload()
  // The sidebar (and the rail) lists the section's two screens under it, the current one marked.
  const nav = page.getByRole('navigation', { name: 'Main' })
  await expect(nav.getByRole('link', { name: 'SIM Cards' })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Equipment', exact: true })).toBeVisible()
  // In the sidebar the section itself shows or hides them, and stays marked as current while hidden.
  const assets = nav.getByRole('button', { name: 'Company Assets', exact: true })
  await expect(assets).toHaveAttribute('aria-current', 'true')
  await expect(assets).toHaveAttribute('aria-expanded', 'true')
  await assets.click()
  await expect(assets).toHaveAttribute('aria-expanded', 'false')
  await expect(nav.getByRole('link', { name: 'Equipment', exact: true })).toBeHidden()
  await assets.click()
  await expect(nav.getByRole('link', { name: 'Equipment', exact: true })).toBeVisible()

  // Collapsed (WARE-75), Company Assets is an icon that still opens SIM Cards; pointing at it shows its screens beside it.
  await page.locator('[data-slot=page-header]').getByRole('button', { name: 'Collapse sidebar' }).click()
  const flyout = page.locator('[data-slot=nav-flyout]')
  await nav.getByRole('link', { name: 'Company Assets' }).hover()
  await expect(flyout).toContainText('Company Assets')
  await expect(flyout.getByRole('link', { name: 'SIM Cards' })).toHaveAttribute('aria-current', 'page')
  await flyout.getByRole('link', { name: 'Equipment', exact: true }).click()
  await expect(page).toHaveURL(/\/assets\/equipment$/)
  // The keyboard reaches the screens under it, shown while one has focus.
  const equipment = nav.getByRole('link', { name: 'Equipment', exact: true })
  await equipment.focus()
  await expect(equipment).toBeVisible()
  await page.locator('[data-slot=page-header]').getByRole('button', { name: 'Expand sidebar' }).click()
  await expect(assets).toBeVisible()
})

test('Equipment & Furniture: one record per item, numbered by category; a computer is given against its form, a desk without one', async () => {
  await openTab('Equipment')
  await expect(page).toHaveURL(/\/assets\/equipment$/)
  await expect(page.getByRole('heading', { name: 'Equipment', exact: true })).toBeVisible()
  await expect(page.getByText(/No equipment or furniture yet/)).toBeVisible()
  // Add Asset: the category suggests its number (§15, §16).
  const addAsset = async (name: string, category: string, number: string, value?: string) => {
    await page.getByRole('button', { name: 'Add Asset' }).click()
    const form = page.getByRole('dialog')
    await form.getByLabel('Name').fill(name)
    await form.getByLabel('Category').selectOption({ label: category })
    await expect(form.getByLabel('Inventory No.')).toHaveValue(number)
    if (value) await form.getByLabel('Non-return Value').fill(value)
    await form.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByText(`${number} added.`)).toBeVisible()
    // The item just added opens beside the register (WARE-56); Escape closes it.
    await expect(page.getByRole('complementary', { name: 'Item', exact: true }).getByRole('heading', { name: number })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(/\/assets\/equipment$/)
  }
  await addAsset('Laptop', 'Computer', 'PC-000001', '900.00')
  await addAsset('Desk', 'Furniture', 'FUR-000001')
  await page.getByRole('main').getByRole('combobox', { name: 'Category', exact: true }).click()
  await page.getByRole('option', { name: 'Furniture', exact: true }).click()
  await expect(page.getByRole('row', { name: /FUR-000001/ })).toBeVisible()
  await expect(page.getByRole('row', { name: /PC-000001/ })).toHaveCount(0)
  // No tiles here either: four tabs count what each would list, the category kept.
  await expect(page.getByRole('list', { name: 'Key figures' })).toHaveCount(0)
  const equipmentTabs = page.getByRole('group', { name: 'Location and return' }).getByRole('button')
  await expect(equipmentTabs).toHaveText(['All1', 'In Office1', 'With Employees0', 'Not Returned0'])
  await page.getByRole('main').getByRole('combobox', { name: 'Category', exact: true }).click()
  await page.getByRole('option', { name: 'All categories', exact: true }).click()
  await expect(equipmentTabs).toHaveText(['All2', 'In Office2', 'With Employees0', 'Not Returned0'])
  await equipmentTabs.filter({ hasText: /^With Employees/ }).click()
  await expect(equipmentTabs.filter({ hasText: /^With Employees/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('No items match these filters.')).toBeVisible()
  await equipmentTabs.filter({ hasText: /^All/ }).click()
  // A row opens its item beside the register, as a SIM beside SIM Cards: the list keeps its filters; Escape closes it.
  await page.getByRole('link', { name: 'PC-000001', exact: true }).click()
  await expect(page).toHaveURL(/\/assets\/equipment\/[0-9a-f-]{36}$/)
  const itemPane = page.getByRole('complementary', { name: 'Item', exact: true })
  await expect(itemPane.getByRole('heading', { name: 'PC-000001' })).toBeVisible()
  await expect(itemPane.getByText('Laptop · Computer')).toBeVisible()
  await expect(page.getByRole('row', { name: /PC-000001/ })).toHaveAttribute('aria-current', 'true')
  await expect(page.getByRole('columnheader', { name: 'Serial No.' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(itemPane).toHaveCount(0)
  await expect(page).toHaveURL(/\/assets\/equipment$/)
  await page.getByRole('main').getByRole('combobox', { name: 'Category', exact: true }).click()
  await page.getByRole('option', { name: 'Furniture', exact: true }).click()

  // A desk is given without a signed form (open decision 6).
  await page.getByRole('row', { name: /FUR-000001/ }).getByRole('button', { name: 'Give Asset' }).click()
  const giveDesk = page.getByRole('dialog')
  await giveDesk.getByRole('combobox', { name: 'Employee' }).fill('Ona')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  await expect(giveDesk.getByText('Furniture and other items are given without a signed form.')).toBeVisible()
  await expect(giveDesk.getByRole('link', { name: 'Print Form' })).toHaveCount(0)
  // A plan is a SIM's: never asked for an item.
  await expect(giveDesk.getByLabel('Plan')).toHaveCount(0)
  await giveDesk.getByRole('button', { name: 'Give Asset' }).click()
  await expect(page.getByText('Asset given to Ona Kazlauskienė.')).toBeVisible()

  // The laptop from her page: chosen among the items in the office, given against its printed form.
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė', exact: true }).click()
  const equipment = page.getByRole('region', { name: /^Equipment/ })
  await openSection(/^Equipment/)
  await expect(equipment.getByRole('link', { name: 'FUR-000001' })).toBeVisible()
  await equipment.getByRole('button', { name: 'Give Asset' }).click()
  const give = page.getByRole('dialog')
  await expect(give.getByRole('radio', { name: /FUR-000001/ })).toHaveCount(0)
  await give.getByRole('radio', { name: /PC-000001/ }).click()
  await expect(give.getByText('Print the form, then have it signed.')).toBeVisible()
  await give.getByRole('button', { name: 'Print Form' }).click()
  const paper = page.locator('#print-in-place')
  // Shown on paper only: on screen it is in the page but hidden.
  await expect(paper.getByText(/Equipment Assignment Form/)).toBeAttached()
  await expect(paper.getByText('€900.00')).toBeAttached()
  await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
  await give.getByLabel('The employee has signed the printed form').check()
  await give.getByRole('button', { name: 'Give Asset' }).click()
  await expect(page.getByText('Asset given to Ona Kazlauskienė.')).toBeVisible()
  await expect(equipment.getByRole('link', { name: 'PC-000001' })).toBeVisible()
  // Given on a form, its signed copy not uploaded yet.
  await expect(equipment).toContainText('Signed Copy Missing')
  // Kept apart from her SIMs on the same page (§18).
  await openSection(/^Given SIM/)
  await expect(page.getByRole('region', { name: /^Given SIM/ }).getByRole('link', { name: 'SIM-000001' }).first()).toBeVisible()
  await expect(page.getByRole('region', { name: /^Given SIM/ }).getByRole('link', { name: 'PC-000001' })).toHaveCount(0)

  // The desk comes back: Return on its page; no connection status anywhere.
  await equipment.getByRole('link', { name: 'FUR-000001' }).click()
  const main = page.getByRole('main')
  await expect(main.getByText('Connection')).toHaveCount(0)
  await main.getByRole('button', { name: 'Return', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Register Return to Office' }).click()
  await expect(page.getByText('FUR-000001 is back in the office.')).toBeVisible()
  await expect(main.getByRole('button', { name: 'Give Asset' })).toBeVisible()

  // ⌘K finds an item by its number, named as an item, among Company Assets.
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  await palette.getByRole('combobox').fill('PC-000001')
  const found = palette.getByRole('option', { name: /^PC-000001 · Laptop/ })
  await expect(found).toContainText('Ona Kazlauskienė')
  await found.click()
  // From the desk's page to the laptop's: the page shows the laptop, not the desk.
  await expect(main.getByRole('heading', { name: 'PC-000001' })).toBeVisible()
  await expect(page.getByText('FUR-000001 is back in the office.')).toHaveCount(0)
})

test('⌘K finds an order by its record number, however it is typed', async () => {
  await openTab('People')
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  // "WE-000001" typed as "we1": lower case, no dash, no leading zeros.
  const typed = recordNumber.toLowerCase().replace('-', '').replace(/we0+/, 'we')
  await palette.getByRole('combobox').fill(typed)
  const option = palette.getByRole('option', { name: new RegExp(`^${recordNumber} · Ona Kazlauskienė`) })
  await expect(option).toBeVisible()
  await expect(option).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}$/)
  await expect(page.getByRole('complementary', { name: 'Order' })).toContainText(recordNumber)
})

test('⌘K finds an employee and starts an order for them; G then H and ? work from the keyboard', async () => {
  await openTab('People')
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  await palette.getByRole('combobox').fill('Kazlausk')
  await expect(palette.getByRole('option', { name: 'New order for Ona Kazlauskienė' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/orders\/new$/)
  await expect(page.getByRole('combobox', { name: 'Assigned to' })).toHaveAttribute('placeholder', /Ona Kazlauskienė/)

  await page.getByRole('heading', { name: 'Create Order' }).click()
  await page.keyboard.press('g')
  await page.keyboard.press('h')
  await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible()
  await page.keyboard.press('?')
  await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeHidden()

  // Leave Create Order empty for the steps after.
  await openTab('Create Order')
  await clearOrder()
  await expect(page.getByRole('combobox', { name: 'Assigned to' })).toHaveAttribute('placeholder', 'Search employees…')
})

test('phone and tablet: no screen scrolls sideways', async () => {
  // Every screen at seven widths, each once its data is in: some hundred screen loads, more than the
  // default 30 seconds on a slow CI runner.
  test.setTimeout(120_000)
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  // The phone bar puts New order in the middle, raised: Home, Orders, New order, Employees, More.
  const phoneNav = page.getByRole('navigation', { name: 'Main' })
  const newOrder = phoneNav.getByRole('link', { name: /^Create Order/ })
  await expect(newOrder).toHaveText(/New order/)
  const middle = await newOrder.boundingBox()
  expect(Math.abs(middle!.x + middle!.width / 2 - 375 / 2), 'New order is in the middle of the bar').toBeLessThan(2)
  const history = await phoneNav.getByRole('link', { name: /^Orders/ }).boundingBox()
  expect(history!.x).toBeLessThan(middle!.x)
  // Neither the page nor any table (which scrolls inside its own box) runs sideways.
  const fits = () =>
    page.evaluate(
      () =>
        document.documentElement.scrollWidth <= window.innerWidth &&
        [...document.querySelectorAll('[data-slot=table-container]')].every((t) => t.scrollWidth <= t.clientWidth),
    )

  // How many rows SIM Cards' tabs take.
  const tabRows = async () =>
    new Set(await page.getByRole('group', { name: 'Status', exact: true }).getByRole('button').evaluateAll((bs) => bs.map((b) => b.getBoundingClientRect().top))).size

  // Each screen is measured once its data is in: a table measured while loading always fits.
  for (const [tab, content] of [
    ['Dashboard', 'Spending by month'],
    ['Orders', recordNumber],
    ['People', 'Ona Kazlauskienė'],
    ['Item Catalogue', 'Protective gloves'],
    ['Item Sets', 'Starter kit'],
    // A phone's SIM row leads with the phone number.
    ['Company Assets', '+370 612 40118'],
    ['Users', admin.email],
    ['Roles & permissions', 'Built-in'],
    ['Audit log', admin.name],
    ['Overview', 'Needs attention'],
    ['Security', admin.name],
    ['System', 'Largest tables'],
    ['Usage', 'Active people per day'],
    ['Settings', 'Invite link'],
    ['Manage apps', 'Scan SIMs'],
    ['Qualifications topology', 'Pipefitter'],
  ] as const) {
    // The same Main navigation, now a bottom tab bar.
    await openTab(tab)
    // Company Assets opens on its first screen.
    await expect(page.getByRole('heading', { name: tab === 'Company Assets' ? 'SIM Cards' : tab, exact: true })).toBeVisible()
    // In the screen itself: the navigation's foot names the signed-in user too.
    await expect(page.getByRole('main').getByText(content).filter({ visible: true }).first()).toBeVisible()
    expect(await fits(), `${tab} scrolls sideways`).toBe(true)
    if (tab === 'Company Assets') expect(await tabRows(), "SIM Cards' tabs on a phone").toBe(1)
    // The bar is one row of tabs, however many sections the app shows.
    const bar = await page.getByRole('navigation', { name: 'Main' }).boundingBox()
    expect(bar!.height, `${tab}: the tab bar is more than one row`).toBeLessThan(100)
  }
  // The screen's header is one row that stays at the top however far the screen scrolls, over the bar with the
  // app's name, its primary in reach. The screen is lengthened so that it scrolls whatever the data (the
  // header sticks within the screen's own element, as long as its list).
  const header = page.locator('[data-slot=page-header]')
  // (Padding would not do: sticking ends at the element's content, so a tall spacer goes in it.)
  const scrolledFar = () =>
    page.evaluate(() => {
      const spacer = document.createElement('div')
      spacer.id = 'e2e-spacer'
      spacer.style.height = '200vh'
      document.querySelector('[data-slot=page-header]')!.parentElement!.append(spacer)
      window.scrollTo(0, 800)
    })
  const unscrolled = () =>
    page.evaluate(() => {
      document.getElementById('e2e-spacer')?.remove()
      window.scrollTo(0, 0)
    })
  await openTab('People')
  await scrolledFar()
  await expect(header).toHaveAttribute('data-stuck', '')
  expect((await header.boundingBox())!.y, 'the header at the top of a phone').toBe(0)
  expect((await header.boundingBox())!.height, 'the header is one row').toBe(56)
  await expect(page.getByRole('button', { name: 'Add New Employee' })).toBeInViewport()
  await unscrolled()
  await expect(header).not.toHaveAttribute('data-stuck')
  // What does not fit a phone moves under the screen's ⋯: SIM Cards' Preview PDF. Orders has no Create Order,
  // which the tab bar's New order is.
  await openTab('Company Assets')
  await expect(page.getByRole('main').getByRole('button', { name: 'Preview PDF' })).toBeHidden()
  await page.getByRole('button', { name: 'More actions for SIM Cards' }).click()
  await expect(page.getByRole('menuitem', { name: 'Preview PDF' })).toBeVisible()
  await page.keyboard.press('Escape')
  await openTab('Orders')
  await expect(page.getByRole('main').getByRole('link', { name: 'Create Order' })).toBeHidden()

  // More lists Company Assets' two screens under it, the current one marked; a tap opens one and closes the panel.
  await openTab('Equipment')
  await expect(page).toHaveURL(/\/assets\/equipment$/)
  await phoneNav.getByRole('button', { name: 'More' }).click()
  await expect(phoneNav.getByRole('link', { name: 'Equipment', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(phoneNav.getByRole('link', { name: 'Company Assets' })).toHaveAttribute('aria-current', 'true')
  await phoneNav.getByRole('link', { name: 'SIM Cards' }).click()
  await expect(page).toHaveURL(/\/assets\/sim-cards$/)
  await expect(page.getByRole('heading', { name: 'SIM Cards', exact: true })).toBeVisible()
  await expect(phoneNav.getByRole('link', { name: 'SIM Cards' })).toBeHidden()
  // The screen has no switcher of its own: More is the way between the two.
  await expect(page.getByRole('navigation', { name: 'Company Assets' })).toHaveCount(0)
  // The dashboard on a phone: compact figure tiles, one fact beside each figure, then Needs you.
  await openTab('Dashboard')
  const figures = page.getByRole('list', { name: 'Key figures' })
  await expect(figures.getByRole('listitem').first()).toBeVisible()
  expect((await figures.boundingBox())!.height, 'the key figures on a phone').toBeLessThan(200)
  await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible()
  expect((await page.getByRole('button', { name: 'Refresh' }).boundingBox())!.width, 'Refresh is an icon on a phone').toBeLessThanOrEqual(44)
  const needsYou = page.getByRole('region', { name: /^Needs you/ })
  expect((await needsYou.boundingBox())!.y, 'Needs you starts in the first screen').toBeLessThan(420)

  // Orders on a phone: one list of two-line rows under month headings, Sort ▾ above them where
  // the table's heads would be, one button that says the order.
  await openTab('Orders')
  await expect(page.getByRole('row', { name: /^[a-z]+ \d{4}$/i }).first()).toBeVisible()
  const historyRow = page.getByRole('row', { name: new RegExp(recordNumber) })
  expect((await historyRow.boundingBox())!.height, 'an Orders row on a phone').toBeLessThan(80)
  const sortBy = page.getByRole('button', { name: /^Sort by:/ })
  await expect(sortBy).toHaveAccessibleName('Sort by: Date, newest first')
  await expect(sortBy).toHaveText('Date, newest first')
  expect((await sortBy.boundingBox())!.height, 'Sort ▾ is one button high').toBeLessThanOrEqual(44)
  // The employee search stays in view, without its heading; Filters folds away the rest.
  const filters = page.getByRole('region', { name: 'Filters' })
  await expect(filters.getByRole('combobox', { name: 'Employee' })).toBeVisible()
  await expect(filters.locator('p').getByText('Employee', { exact: true })).toBeHidden()
  await expect(filters.getByRole('combobox', { name: 'Date' })).toBeHidden()
  await page.getByRole('button', { name: /^Filters/ }).click()
  await expect(filters.getByRole('combobox', { name: 'Date' })).toBeVisible()
  // Without a heading in view, as the employee search: its choice says what it is, and Date stays its name
  // (a label for screen readers only, taking no room).
  expect((await page.locator('#history-period-label').boundingBox())!.width, 'the Date label above the field').toBeLessThanOrEqual(1)
  // Sort ▾'s menu: the columns, the current one ticked, then the two directions in the column's words.
  await sortBy.click()
  const sortMenu = page.getByRole('menu')
  await expect(sortMenu.getByRole('menuitemradio', { name: 'Date', exact: true })).toHaveAttribute('aria-checked', 'true')
  await sortMenu.getByRole('menuitemradio', { name: 'oldest first' }).click()
  await expect(sortBy).toHaveText('Date, oldest first')
  await sortBy.click()
  await page.getByRole('menu').getByRole('menuitemradio', { name: 'Employee', exact: true }).click()
  await expect(sortBy).toHaveText('Employee, A–Z')
  await sortBy.click()
  await page.getByRole('menu').getByRole('menuitemradio', { name: 'Date', exact: true }).click()
  await expect(sortBy).toHaveText('Date, newest first')
  // No time zone note on Orders.
  await expect(page.getByText(/Dates and times are shown in/)).toHaveCount(0)
  await page.getByRole('button', { name: /^Filters/ }).click()
  // Records lists on a phone: short rows that open the record, whose page holds the actions.
  await openTab('People')
  const onaRow = page.getByRole('row', { name: /Ona Kazlauskienė/ })
  // Name, then code and sizes, then her note on a third line (a row without a note is two).
  await expect(onaRow.getByText('Prefers Russian. Collects on Fridays.').filter({ visible: true })).toBeVisible()
  expect((await onaRow.boundingBox())!.height, 'a People row with a note on a phone').toBeLessThan(96)
  await expect(onaRow.getByRole('button')).toHaveCount(0)
  await openTab('Item Catalogue')
  const helmetRow = page.getByRole('row', { name: /Safety helmet/ })
  await expect(helmetRow).toContainText('Incomplete')
  await expect(helmetRow.getByRole('button')).toHaveCount(0)
  // On the item's own page a tap on Incomplete opens its issues, as touch screens have no hover.
  await page.getByRole('link', { name: 'Safety helmet' }).click()
  await page.getByRole('button', { name: 'Incomplete (2)', exact: true }).click()
  const helmetIssues = page.locator('[data-slot=popover-content]').filter({ hasText: 'Incomplete (2)' })
  await expect(helmetIssues.getByText('Service period is missing.', { exact: false })).toBeVisible()
  expect(await fits(), 'the open issues scroll the item page sideways').toBe(true)
  await page.keyboard.press('Escape')
  // A tap on the ⓘ beside Orders opens what the section holds.
  await page.getByRole('button', { name: 'About Orders' }).click()
  await expect(page.locator('[data-slot=popover-content]').filter({ hasText: 'Orders with this item' })).toBeVisible()
  expect(await fits(), 'the open ⓘ scrolls the item page sideways').toBe(true)
  await page.keyboard.press('Escape')
  // So does a tap on the ⓘ beside Changes.
  await page.getByRole('button', { name: 'About Changes' }).click()
  await expect(page.locator('[data-slot=popover-content]').filter({ hasText: 'Who changed this record and when' })).toBeVisible()
  await page.keyboard.press('Escape')
  await openTab('Item Catalogue')
  expect((await page.getByRole('row', { name: /Safety shoes/ }).boundingBox())!.height, 'a Catalogue row on a phone').toBeLessThan(80)
  await openTab('People')
  await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
  await openSection(/^Items given/)
  await expect(page.getByRole('link', { name: `Receipt ${recordNumber}` }).first()).toBeVisible()
  expect(await fits(), 'the employee page scrolls sideways').toBe(true)
  await openTab('Item Catalogue')
  await page.getByRole('link', { name: 'Safety shoes' }).click()
  await expect(page.getByRole('heading', { name: 'Safety shoes' })).toBeVisible()
  expect(await fits(), 'the item page scrolls sideways').toBe(true)
  await page.goto('/replacements')
  await expect(page.getByRole('heading', { name: 'Replacements due' })).toBeVisible()
  expect(await fits(), 'Replacements due scrolls sideways').toBe(true)

  // The order's actions stay in reach however long the order is.
  await openTab('Create Order')
  await page.getByRole('combobox', { name: 'Assigned to' }).click()
  await page.getByRole('combobox', { name: 'Assigned to' }).fill('Kazlausk')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  await page.getByRole('button', { name: 'Apply Starter kit' }).click()
  await expect(sizeOf('Safety shoes')).toHaveText('42')
  await expect(reviewButton()).toBeInViewport()
  expect(await fits()).toBe(true)
  // Away from Create Order, the button says a draft is waiting, with its line count, and reopens it.
  await openTab('Orders')
  await expect(newOrder).toHaveAccessibleName(/^Create Order \(draft, \d+ lines?\)$/)
  await expect(newOrder).toHaveText(/Draft/)
  await newOrder.click()
  await expect(sizeOf('Safety shoes')).toHaveText('42')
  // Left ORDERED, so Orders has a row waiting for confirmation.
  await markAsOrdered()
  await page.getByRole('button', { name: 'Start a new order' }).click()

  // On a phone an order opens instead of the list, with the way back to it.
  await openTab('Orders')
  await openOrder(recordNumber)
  await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeHidden()
  expect(await fits(), 'an order scrolls sideways').toBe(true)
  await page.getByRole('button', { name: 'View Order' }).click()
  await expect(page.getByText('Items Given Record / Акт выдачи')).toBeVisible()
  expect(await fits(), 'the record scrolls sideways').toBe(true)

  // Tablet, laptop and wide desktop widths, beside the rail or sidebar: a table either fits
  // side by side or stacks, never scrolls. 920px left Orders 8rem too narrow. The screen
  // has no width cap, so 1920px checks a table that has the whole width to itself.
  for (const width of [768, 920, 1100, desktop.width, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    for (const [tab, content] of [
      ['Dashboard', 'Spending by month'],
      ['Create Order', 'Assigned to'],
      ['Orders', recordNumber],
      ['People', 'Ona Kazlauskienė'],
      ['Item Catalogue', 'Protective gloves'],
      // Eight columns beside the rail or sidebar: the headers wrap, the comment waits for 2xl.
      ['Company Assets', '+370 612 40118'],
      ['Users', admin.email],
      ['Roles & permissions', 'Built-in'],
      ['Audit log', admin.name],
      ['Overview', 'Needs attention'],
      ['Security', admin.name],
      ['System', 'Largest tables'],
      ['Usage', 'Active people per day'],
      ['Settings', 'Invite link'],
      ['Manage apps', 'Scan SIMs'],
      ['Qualifications topology', 'Pipefitter'],
    ] as const) {
      await openTab(tab)
      await expect(page.getByRole('main').getByText(content).filter({ visible: true }).first()).toBeVisible()
      expect(await fits(), `${tab} scrolls sideways at ${width}px`).toBe(true)
    }
    await openTab('People')
    await page.getByRole('link', { name: 'Ona Kazlauskienė' }).click()
    await openSection(/^Items given/)
    await expect(page.getByRole('link', { name: `Receipt ${recordNumber}` }).first()).toBeVisible()
    expect(await fits(), `the employee page scrolls sideways at ${width}px`).toBe(true)
    await openTab('Item Catalogue')
    await page.getByRole('link', { name: 'Safety shoes' }).click()
    await expect(page.getByRole('heading', { name: 'Safety shoes' })).toBeVisible()
    expect(await fits(), `the item page scrolls sideways at ${width}px`).toBe(true)
    // A SIM open beside the register (from 1024px; on its own below): the register drops to its short columns.
    await openTab('Company Assets')
    // SIM Cards' tabs are a row of their own; the search and filters below them one line where it fits, as at 1920px with no SIM open.
    if (width === 1920) {
      const filterBar = page.getByRole('region', { name: 'Filters' })
      const middles = await filterBar.evaluate((r) =>
        [...r.children].map((c) => c.getBoundingClientRect()).filter((b) => b.width > 4 && b.height > 4).map((b) => b.top + b.height / 2),
      )
      expect(middles.length, 'search, Location, Provider, Documents').toBe(4)
      expect(Math.max(...middles) - Math.min(...middles), "SIM Cards' search and filters on one line at 1920px").toBeLessThan(4)
      const tabsBox = (await page.getByRole('group', { name: 'Status', exact: true }).boundingBox())!
      expect(tabsBox.y + tabsBox.height, "SIM Cards' tabs above the search and filters").toBeLessThanOrEqual((await filterBar.boundingBox())!.y)
    }
    await page.getByRole('main').getByRole('link', { name: /612 40118/ }).click()
    await expect(page.getByRole('complementary', { name: 'SIM', exact: true }).getByRole('heading', { name: '+370 612 40118' })).toBeVisible()
    expect(await fits(), `a SIM beside the register scrolls sideways at ${width}px`).toBe(true)
    // SIM Cards' tabs stay one row beside the open card (from 1024px; below it the card takes the screen).
    if (width >= 1024) expect(await tabRows(), `SIM Cards' tabs beside a SIM at ${width}px`).toBe(1)
    // The rail (and the sidebar) lists Company Assets' two screens itself; the register has no switcher of its own.
    const mainNav = page.getByRole('navigation', { name: 'Main' })
    await expect(mainNav.getByRole('link', { name: 'SIM Cards' })).toHaveAttribute('aria-current', 'page')
    await expect(mainNav.getByRole('link', { name: 'Equipment', exact: true })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Company Assets' })).toHaveCount(0)
  }

  await page.setViewportSize(desktop)
  // On a desktop Preview PDF is a button and the screen has no ⋯, which would be empty.
  await openTab('SIM Cards')
  await expect(page.getByRole('main').getByRole('button', { name: 'Preview PDF' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'More actions for SIM Cards' })).toBeHidden()
  // Scrolled, the header and the table's column heads stay in view; / brings the search back below the header.
  await openTab('People')
  await scrolledFar()
  await expect(header).toHaveAttribute('data-stuck', '')
  expect((await header.boundingBox())!.y).toBe(0)
  await page.getByRole('heading', { name: 'People', level: 1 }).click()
  await page.keyboard.press('/')
  const search = page.getByRole('searchbox', { name: /Search/ })
  await expect(search).toBeFocused()
  const headerBox = (await header.boundingBox())!
  expect((await search.boundingBox())!.y, 'the search below the stuck header').toBeGreaterThanOrEqual(headerBox.y + headerBox.height)
  await unscrolled()
  // The Audit log's filters stick too, in one row under the header, and its column heads under them (Option C).
  await openTab('Audit log')
  const auditFilters = page.getByRole('region', { name: 'Filters' })
  await expect(auditFilters).not.toHaveAttribute('data-stuck')
  await page.evaluate(() => window.scrollTo(0, document.querySelector('thead')!.getBoundingClientRect().top + window.scrollY + 300))
  await expect(auditFilters).toHaveAttribute('data-stuck', '')
  const filtersBox = (await auditFilters.boundingBox())!
  expect(filtersBox.y, 'the filters under the stuck header').toBe((await header.boundingBox())!.height)
  expect(filtersBox.height, 'the filters are one row').toBeLessThan(110)
  expect((await page.locator('thead').boundingBox())!.y, 'the column heads under the filters').toBeCloseTo(filtersBox.y + filtersBox.height, 0)
  await unscrolled()
})

test('record actions: the record row is one line, its title level with the screen title, in every language', async () => {
  // Every record kind at three widths in three languages (docs/ux/record-actions.md, Option B).
  test.setTimeout(180_000)
  const before = page.viewportSize()!
  const language = async (name: 'English' | 'Lietuvių' | 'Русский', lang: string) => {
    await page.goto('/account')
    await page.getByRole('group', { name: /^(Language|Kalba|Язык)$/ }).getByRole('button', { name }).click()
    await expect(page.locator('html')).toHaveAttribute('lang', lang)
  }
  // The record row, its title and its action bar, measured in the page.
  const measure = () =>
    page.evaluate(() => {
      const row = document.querySelector('[data-slot=record-row]')!.getBoundingClientRect()
      const title = document.querySelector('[data-slot=record-row] :is(h1, h2)')!.getBoundingClientRect()
      const bar = document.querySelector('[data-slot=action-bar]')!.getBoundingClientRect()
      const screen = document.querySelector('[data-slot=page-header]')?.getBoundingClientRect()
      return { row: row.height, rowBottom: row.bottom, title: title.height, bar: bar.height, screenBottom: screen?.bottom ?? null }
    })
  // How each record opens from its list: the list's address, then the row's link.
  const records: [string, string, RegExp | string][] = [
    ['an order', '/orders', recordNumber],
    ['an employee', '/people', 'Ona Kazlauskienė'],
    ['an item', '/catalogue', 'Safety shoes'],
    ['a SIM card', '/assets/sim-cards', /^\+370 612 40118/],
  ]
  for (const [name, lang] of [['English', 'en'], ['Lietuvių', 'lt'], ['Русский', 'ru']] as const) {
    await language(name, lang)
    for (const width of [375, 1024, 1280]) {
      await page.setViewportSize({ width, height: 800 })
      for (const [what, list, link] of records) {
        await page.goto(list)
        await page.getByRole('main').getByRole('link', { name: link, exact: typeof link === 'string' }).first().click()
        await expect(page.locator('[data-slot=action-bar]')).toBeVisible()
        const m = await measure()
        const at = `${what} in ${lang} at ${width}px`
        // One line of text-xl is 28px, two 56; an item's 40px picture is in its heading too.
        expect(m.title, `${at}: the title is one line`).toBeLessThanOrEqual(44)
        expect(m.bar, `${at}: the actions are one line`).toBeLessThanOrEqual(53)
        // Beside its list (from lg) the record row ends where the screen's header does, so the titles line up.
        if (width >= 1024) expect(Math.abs(m.rowBottom - m.screenBottom!), `${at}: the row lines up with the screen's header`).toBeLessThanOrEqual(1)
        else expect(m.row, `${at}: the row is a header's height`).toBeLessThanOrEqual(57)
      }
    }
  }
  await language('English', 'en')
  await page.setViewportSize(before)
})

test("the employee's page: the list opens her beside it, every other link her page, whose way back returns there", async () => {
  // docs/ux/employee-page.md, Option B with A.
  const before = page.viewportSize()!
  await page.setViewportSize({ width: 1440, height: 900 })
  const employeesLink = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'People', exact: true })

  // From an order: the employee's name opens her page on Workwear, named by the order, in the Employees section.
  await page.goto('/orders')
  let order = await openOrder(recordNumber)
  const name = order.locator('a[href*="/page"]')
  await expect(name).toHaveAttribute('href', /\/page\?tab=workwear$/)
  const who = (await name.textContent())!.trim()
  await name.click()
  await expect(page).toHaveURL(/\/people\/[0-9a-f-]{36}\/page\?tab=workwear$/)
  const pageURL = page.url().replace(/\?.*$/, '')
  await expect(page.getByRole('heading', { level: 1, name: who })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'People', exact: true })).toHaveCount(0)
  await expect(employeesLink).toHaveAttribute('aria-current', /page|true/)
  // No pane: no Close, no Open page.
  await expect(page.getByRole('button', { name: 'Close employee' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Open page' })).toHaveCount(0)
  // Tabs (WARE-65): Overview first, then each area the Administrator may see; Workwear open, its parts shown open.
  const tabs = page.getByRole('tablist', { name: 'Parts of the record' })
  await expect(tabs.getByRole('tab')).toHaveText([/^Overview/, /^Person/, /^Employment/, /^Qualifications/, /^Workwear/, /^Company assets/, /^Documents/, /^Changes/])
  await expect(tabs.getByRole('tab', { name: /^Workwear/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('heading', { name: 'Sizes', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: /^Items given/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Items given/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: `Receipt ${recordNumber}` }).first()).toBeVisible()
  // Her photo at the top: none yet, so Add Photo in its place. One picture opens Edit Photo first (WARE-67):
  // turned a quarter right and saved, the header shows it, 800 × 680 from the 680 × 800 card.
  // (Both photos are removed again after: later steps know her without one.)
  const header = page.locator('[data-slot=record-header]')
  // The photo is in the title's row; Add Photo is also a tool in the action bar below it (WARE-66).
  const photoSlot = header.locator('[data-slot=record-row]')
  await expect(photoSlot.getByRole('button', { name: 'Add Photo' })).toBeVisible()
  await expect(header.locator('[data-slot=action-bar]').getByRole('button', { name: 'Add Photo' })).toBeVisible()
  await header.locator('input[type=file]').setInputFiles(join(repoRoot, 'web/e2e/fixtures/sim-cards/card-1-front.png'))
  const newPhoto = page.getByRole('dialog', { name: `New Photo: ${who}` })
  await expect(newPhoto.getByRole('button', { name: 'Save as it is' })).toBeVisible()
  await newPhoto.getByRole('button', { name: 'Rotate right' }).click()
  await newPhoto.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(newPhoto).toHaveCount(0)
  // The manager edits it from the header; Save waits for a change.
  const headerPhoto = header.getByRole('button', { name: `Edit Photo: ${who}` })
  await expect(headerPhoto.locator('img')).toBeVisible()
  expect(await headerPhoto.locator('img').evaluate((img: HTMLImageElement) => [img.naturalWidth, img.naturalHeight])).toEqual([800, 680])
  await headerPhoto.click()
  const editPhoto = page.getByRole('dialog', { name: `Edit Photo: ${who}` })
  await expect(editPhoto.getByRole('button', { name: 'Save', exact: true })).toBeDisabled()
  await expect(editPhoto.getByRole('button', { name: 'Save as it is' })).toHaveCount(0)
  await editPhoto.getByRole('button', { name: 'Crop', exact: true }).click()
  await editPhoto.getByRole('button', { name: 'Square' }).click()
  await expect(editPhoto.getByRole('group', { name: 'Crop the photo' })).toBeVisible()
  await editPhoto.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(editPhoto).toHaveCount(0)
  // Square now, and the original kept in Photos as the Original, the edit the default; Changes say so.
  await expect.poll(() => headerPhoto.locator('img').evaluate((img: HTMLImageElement) => img.naturalWidth === img.naturalHeight)).toBe(true)
  await tabs.getByRole('tab', { name: /^Person/ }).click()
  await expect(page.getByRole('heading', { name: /^Photos\s*2$/ })).toBeVisible()
  const photoCards = page.getByRole('region', { name: /^Photos/ }).getByRole('listitem')
  await expect(photoCards.first()).toContainText('Default')
  await expect(photoCards.nth(1)).toContainText('Original')
  await tabs.getByRole('tab', { name: /^Changes/ }).click()
  await expect(page.getByText('Photo edited', { exact: true }).first()).toBeVisible()
  await tabs.getByRole('tab', { name: /^Person/ }).click()
  for (let i = 0; i < 2; i++) {
    page.once('dialog', (d) => void d.accept())
    await page.getByRole('button', { name: 'Remove', exact: true }).first().click()
    await expect(page.getByRole('heading', { name: new RegExp(`^Photos\\s*${1 - i}$`) })).toBeVisible()
  }
  await expect(photoSlot.getByRole('button', { name: 'Add Photo' })).toBeVisible()
  await page.goBack()
  await page.goBack()
  await page.goBack()
  await expect(page).toHaveURL(/\/page\?tab=workwear$/)
  // Each tab is in the address; Back returns to the one before.
  await tabs.getByRole('tab', { name: /^Person/ }).click()
  await expect(page).toHaveURL(/\/page\?tab=person$/)
  await expect(page.getByRole('heading', { name: 'Sizes', exact: true })).toHaveCount(0)
  await tabs.getByRole('tab', { name: /^Overview/ }).click()
  await expect(page).toHaveURL(pageURL)
  await expect(page.getByRole('heading', { name: 'Needs attention' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Latest changes' })).toBeVisible()
  await page.goBack()
  await expect(page).toHaveURL(/\/page\?tab=person$/)
  await expect(tabs.getByRole('tab', { name: /^Person/ })).toHaveAttribute('aria-selected', 'true')
  // A reload keeps the tab.
  await page.reload()
  await expect(page.getByRole('tablist', { name: 'Parts of the record' }).getByRole('tab', { name: /^Person/ })).toHaveAttribute('aria-selected', 'true')
  // Its way back says the order and returns to it at once, over the tabs chosen on the page.
  await page.getByRole('button', { name: recordNumber, exact: true }).click()
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}$/)
  order = page.getByRole('complementary', { name: 'Order' })
  await expect(order).toContainText(recordNumber)

  // From the list: a click opens her beside it; her name's address is her page (a new tab, a copied link).
  await openTab('People')
  const listName = page.getByRole('main').getByRole('link', { name: who, exact: true })
  await expect(listName).toHaveAttribute('href', new URL(pageURL).pathname)
  await listName.click()
  await expect(page).toHaveURL(/\/people\/[0-9a-f-]{36}$/)
  const pane = page.getByRole('complementary', { name: 'Employee' })
  await expect(pane.getByRole('heading', { level: 2, name: who })).toBeVisible()
  // Open page, a tool of the pane: the page, its way back Employees, to the list with her open.
  await pane.getByRole('button', { name: 'Open page' }).click()
  await expect(page).toHaveURL(pageURL)
  // The pane has no tabs: its parts are one column, closed at first.
  await page.getByRole('button', { name: 'People', exact: true }).click()
  await expect(page).toHaveURL(/\/people\/[0-9a-f-]{36}$/)
  await expect(pane.getByRole('heading', { level: 2, name: who })).toBeVisible()

  // Opened directly (a bookmark, a new tab): its way back is Employees, the list.
  await page.goto(pageURL)
  await expect(page.getByRole('heading', { level: 1, name: who })).toBeVisible()
  await page.getByRole('button', { name: 'People', exact: true }).click()
  await expect(page).toHaveURL(/\/people$/)

  // A phone: the page is the whole screen, its ← in the record row says the order and returns to it.
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto('/orders')
  order = await openOrder(recordNumber)
  await order.locator('a[href*="/page"]').click()
  await expect(page).toHaveURL(`${pageURL}?tab=workwear`)
  // The tabs scroll sideways inside their row, never the page.
  await page.getByRole('tab', { name: /^Changes/ }).click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'the employee page scrolls sideways at 375px').toBe(true)
  await page.getByRole('button', { name: `Back to ${recordNumber}` }).click()
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}$/)
  await page.setViewportSize(before)
})

/**
 * From App Launcher, where someone with several apps lands after signing in at
 * the staff app's start (ADR 0006), into Workwear by its tile, as people do.
 */
async function throughLauncher(p: Page, workwear = 'Workwear & Equipment') {
  await expect(p).toHaveURL(/\/apps\/$/)
  await p.getByRole('main').getByRole('link', { name: workwear, exact: true }).first().click()
}

/**
 * Waits until the API sees a role given or taken in the database rather than through the API:
 * it reads a signed-in user's permissions from their roles at most every 5 seconds (permsLive,
 * cmd/api/authn.go; a change through the API is seen at once). held: whether p's sign-in should
 * now hold any of keys. Not signed in, there is
 * nothing to wait for: the sign-in reads them afresh.
 */
async function permissionsSeen(p: Page, keys: string[], held = true) {
  await expect
    .poll(
      async () => {
        const res = await p.request.get(webURL + '/api/v1/auth/session')
        if (res.status() === 401) return held
        const { permissions } = (await res.json()) as { permissions: string[] }
        return keys.some((k) => permissions.includes(k))
      },
      { timeout: 15_000 },
    )
    .toBe(held)
}

/** Signs in as someone else in a fresh browser context (its own cookies and storage); returns its page. */
async function signInElsewhere(browser: Browser, email: string, password: string) {
  const other = await (await browser.newContext()).newPage()
  await other.goto(webURL + '/')
  await other.getByLabel('Email').fill(email)
  await other.getByLabel(/^Password/).fill(password)
  await signInWith(other, email)
  return other
}

test('Users: an administrator adds, edits, deactivates and resets a user', async ({ browser }) => {
  const mia = { name: 'Mia Manager', email: 'mia@example.com', password: 'mia-password-1' }
  await openTab('Users')
  await expect(page.getByRole('heading', { name: 'Users' })).toBeVisible()
  await expect(page.getByRole('row', { name: new RegExp(admin.name) })).toContainText('You')

  // Add User: an employee by default; made a manager instead.
  await page.getByRole('button', { name: 'Add User' }).click()
  let dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(mia.name)
  await dialog.getByLabel('Email').fill(mia.email)
  await dialog.getByRole('checkbox', { name: /^Manager/ }).check()
  await dialog.getByRole('checkbox', { name: /^Employee/ }).uncheck()
  await dialog.getByRole('textbox', { name: /^Password/ }).fill('short')
  await dialog.getByRole('button', { name: 'Add User' }).click()
  await expect(dialog.getByText('Use at least 8 characters.')).toBeVisible()
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(mia.password)
  await dialog.getByLabel('Confirm password').fill(mia.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  const row = page.getByRole('row', { name: new RegExp(mia.name) })
  await expect(row).toContainText('Manager')
  await expect(row).toContainText('Active')

  // The same email twice is refused on its field.
  await page.getByRole('button', { name: 'Add User' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill('Someone Else')
  await dialog.getByLabel('Email').fill(mia.email.toUpperCase())
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(mia.password)
  await dialog.getByLabel('Confirm password').fill(mia.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  await expect(dialog.getByText('Another user already has this email address.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // The own account cannot be deactivated or lose Administrator.
  await page.getByRole('button', { name: `Edit ${admin.name}` }).click()
  dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('checkbox', { name: /^Active/ })).toBeDisabled()
  await expect(dialog.getByRole('checkbox', { name: /^Administrator/ })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // A manager starts on the Manager Dashboard and has no Users tab; the
  // administrator's Dashboard address shows the manager's own.
  let other = await signInElsewhere(browser, mia.email, mia.password)
  await throughLauncher(other)
  const nav = other.getByRole('navigation', { name: 'Main' })
  await expect(other.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await expect(nav.getByRole('link', { name: 'Item Catalogue' })).toBeVisible()
  await expect(nav.getByRole('link', { name: 'Users' })).toHaveCount(0)
  // Administration opens only the qualifications topology to a manager (See the qualifications
  // topology, WARE-79), read-only, never the Overview.
  await expect(other.getByRole('link', { name: 'Administration' })).not.toHaveCount(0)
  await other.goto(webURL + '/admin/')
  await expect(other.getByRole('heading', { name: 'Qualifications topology', level: 1 })).toBeVisible()
  await expect(other.getByText('Read-only', { exact: true })).toBeVisible()
  // A laptop's width opens the canvas (WARE-81), drawn under the Content-Security-Policy (the last step checks it);
  // the outline is the same topology as a list.
  const canvas = other.getByRole('region', { name: 'Topology canvas' })
  await expect(canvas.getByRole('button', { name: 'Pipefitter', exact: true })).toBeVisible()
  await other.getByRole('group', { name: 'Show as' }).getByRole('button', { name: 'Outline', exact: true }).click()
  await expect(other.getByRole('heading', { name: 'Outline' })).toBeVisible()
  await expect(canvas).toHaveCount(0)
  await expect(other.getByRole('link', { name: 'Overview' })).toHaveCount(0)
  await other.goto(webURL + '/')
  await expect(other.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  // Items, prices and purchasing: the price change made earlier, the unpriced helmet,
  // the second pair of shoes not yet on order again.
  const priceChange = other.getByRole('listitem').filter({ hasText: 'Safety shoes' }).filter({ hasText: '→' })
  await expect(priceChange).toContainText('€49.99 → €59.99')
  await expect(priceChange).toContainText('+20%')
  await expect(other.getByRole('region', { name: 'Without a price or service period' })).toContainText('Safety helmet')
  await expect(other.getByText('Size 42: 1 employee')).toBeAttached()
  // A figure with a list behind it opens that list: On order opens Orders on its Ordered tab.
  await other.getByRole('list', { name: 'Key figures' }).getByRole('button', { name: /^On order/ }).click()
  await expect(other.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible()
  await expect(other.getByRole('button', { name: /^Ordered/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(other).toHaveURL(/\/orders\?status=ORDERED$/)
  await other.goBack()
  await other.setViewportSize({ width: 375, height: 812 })
  expect(
    await other.evaluate(
      () =>
        document.documentElement.scrollWidth <= window.innerWidth &&
        [...document.querySelectorAll('[data-slot=table-container]')].every((t) => t.scrollWidth <= t.clientWidth),
    ),
    'the Manager Dashboard scrolls sideways',
  ).toBe(true)
  await other.goto(webURL + '/dashboard')
  await expect(other.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await other.context().close()

  // Add User with the default role: the employee role starts on the Employee
  // Dashboard, covering only their own orders; the other dashboards are not theirs.
  const eli = { name: 'Eli Employee', email: 'eli@example.com', password: 'eli-password-1' }
  await page.getByRole('button', { name: 'Add User' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(eli.name)
  await dialog.getByLabel('Email').fill(eli.email)
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(eli.password)
  await dialog.getByLabel('Confirm password').fill(eli.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  await expect(page.getByRole('row', { name: new RegExp(eli.name) })).toContainText('Employee')
  other = await signInElsewhere(browser, eli.email, eli.password)
  await expect(other.getByRole('heading', { name: 'Employee Dashboard' })).toBeVisible()
  const eliNav = other.getByRole('navigation', { name: 'Main' })
  await expect(eliNav.getByRole('link', { name: 'Dashboard' })).toHaveAttribute('aria-current', 'page')
  await expect(eliNav.getByRole('link', { name: 'Users' })).toHaveCount(0)
  await expect(other.getByText('Every order of yours is confirmed.')).toBeVisible()
  await expect(other.getByRole('region', { name: 'Needs you' }).getByRole('button', { name: /^Send link/ })).toHaveCount(0)
  await expect(other.getByRole('list', { name: 'Key figures' }).getByRole('listitem').filter({ hasText: 'Replacements due' })).toBeVisible()
  await other.setViewportSize({ width: 375, height: 812 })
  expect(
    await other.evaluate(
      () =>
        document.documentElement.scrollWidth <= window.innerWidth &&
        [...document.querySelectorAll('[data-slot=table-container]')].every((t) => t.scrollWidth <= t.clientWidth),
    ),
    'the Employee Dashboard scrolls sideways',
  ).toBe(true)
  for (const path of ['/dashboard', '/manager']) {
    await other.goto(webURL + path)
    await expect(other.getByRole('heading', { name: 'Employee Dashboard' })).toBeVisible()
  }
  await other.context().close()

  // Deactivated: signed out where she is signed in, and can no longer sign in.
  const miaPhone = await signInElsewhere(browser, mia.email, mia.password)
  await throughLauncher(miaPhone)
  await expect(miaPhone.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await page.getByRole('button', { name: `Edit ${mia.name}` }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('checkbox', { name: /^Active/ }).uncheck()
  // Deactivating asks first; the status line then says what it did.
  let asked = ''
  page.once('dialog', (d) => {
    asked = d.message()
    void d.accept()
  })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(row).toContainText('Inactive')
  expect(asked).toContain(`Deactivate ${mia.name}?`)
  await expect(page.getByRole('status').filter({ hasText: `${mia.name} saved. They can no longer sign in.` })).toBeVisible()
  await miaPhone.reload()
  await expect(miaPhone.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await miaPhone.context().close()
  other = await signInElsewhere(browser, mia.email, mia.password)
  await expect(other.getByText('Wrong email or password.')).toBeVisible()
  await other.context().close()

  // Reactivated with a password reset: only the new password works.
  await page.getByRole('button', { name: `Edit ${mia.name}` }).click()
  await page.getByRole('dialog').getByRole('checkbox', { name: /^Active/ }).check()
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(row).not.toContainText('Inactive')
  // Reset password is under ⋯, beside Edit.
  await row.getByRole('button', { name: `More actions for ${mia.name}` }).click()
  await page.getByRole('menuitem', { name: 'Reset password…' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox', { name: /^New password/ }).fill('mia-password-2')
  await dialog.getByLabel('Confirm new password').fill('mia-password-2')
  await dialog.getByRole('button', { name: 'Set password' }).click()
  await expect(dialog.getByText(`The password for ${mia.name} has been changed.`)).toBeVisible()
  await dialog.getByRole('button', { name: 'Done' }).click()
  other = await signInElsewhere(browser, mia.email, 'mia-password-2')
  await throughLauncher(other)
  await expect(other.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await other.context().close()
})

test('Export: Orders exports every order matching the filters, Users the ticked users', async () => {
  const csvOf = async (download: Download) => (await new Response((await download.createReadStream()) as unknown as ReadableStream).text()).replace(/^\uFEFF/, '')

  // Orders loads a page at a time: Export all takes every order matching the tab and filters.
  await openTab('Orders')
  const total = Number((await page.getByText(/^\d+ orders? · Page/).textContent())?.match(/^(\d+)/)?.[1])
  expect(total).toBeGreaterThan(0)
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  await page.getByRole('region', { name: 'Export Orders' }).getByRole('button', { name: `Export all ${total} matching…` }).click()
  let sheet = page.getByRole('dialog', { name: 'Export Orders' })
  await expect(sheet.getByText(`All matching the filters (${total})`)).toBeVisible()
  await sheet.getByRole('button', { name: 'CSV' }).click()
  let downloading = page.waitForEvent('download')
  await sheet.getByRole('button', { name: `Export (${total})` }).click()
  let file = await downloading
  expect(file.suggestedFilename()).toMatch(/^Orders \d{4}-\d{2}-\d{2}\.csv$/)
  let lines = (await csvOf(file)).trimEnd().split('\r\n')
  expect(lines[0]).toBe('Record,Employee,Status,Ordered on,Given on,Total value')
  expect(lines).toHaveLength(total + 1)

  // Administration's lists the same way: Export, a ticked user, Export 1….
  await openTab('Users')
  await page.getByRole('button', { name: 'Export', exact: true }).click()
  const bar = page.getByRole('region', { name: 'Export Users' })
  await page.getByRole('checkbox', { name: `Select ${admin.name}` }).click()
  await bar.getByRole('button', { name: 'Export 1…' }).click()
  sheet = page.getByRole('dialog', { name: 'Export Users' })
  await expect(sheet.getByText('1 selected', { exact: true })).toBeVisible()
  await sheet.getByRole('button', { name: 'CSV' }).click()
  downloading = page.waitForEvent('download')
  await sheet.getByRole('button', { name: 'Export (1)' }).click()
  file = await downloading
  lines = (await csvOf(file)).trimEnd().split('\r\n')
  expect(lines).toHaveLength(2)
  expect(lines[1]).toContain(admin.email)
  await expect(bar).toBeHidden()
})

test('Roles & permissions: a role made of permissions, given to a user, lets them do what it allows', async ({ browser }) => {
  await openTab('Roles & permissions')
  await expect(page.getByRole('heading', { name: 'Roles & permissions' })).toBeVisible()
  // Administrator is shown as it is: nothing in it can change, and it cannot be deleted.
  const adminRow = page.getByRole('row', { name: /^Administrator/ })
  await expect(adminRow.getByRole('button', { name: /^More actions/ })).toHaveCount(0)
  await adminRow.getByRole('button', { name: 'View Administrator' }).click()
  let dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('checkbox', { name: /^Manage roles/ })).toBeChecked()
  await expect(dialog.getByRole('checkbox', { name: /^Manage roles/ })).toBeDisabled()
  await expect(dialog.getByRole('checkbox', { name: /^Delete orders/ })).not.toBeChecked()
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  // Manager's permissions change, its name and description (in the reader's language) do not; saving keeps them.
  await page.getByRole('button', { name: 'Edit Manager' }).click()
  dialog = page.getByRole('dialog')
  // The role's own fields: permissions' descriptions also say "name" (employee profiles).
  await expect(dialog.getByRole('textbox', { name: /^Name/ })).toBeDisabled()
  await expect(dialog.getByRole('textbox', { name: /^Description/ })).toHaveValue('Manages Item Catalogue prices and Item Sets, plus everything the employee role can do.')
  await expect(dialog.getByRole('textbox', { name: /^Description/ })).toBeDisabled()
  await expect(dialog.getByText('A built-in role keeps its name and description.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()

  // A permission comes with what it needs: Manage users brings See users, which it then keeps ticked.
  await page.getByRole('button', { name: 'Add Role' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Storekeeper')
  await dialog.getByRole('checkbox', { name: /^Manage users/ }).check()
  await expect(dialog.getByRole('checkbox', { name: /^See users/ })).toBeChecked()
  await expect(dialog.getByRole('checkbox', { name: /^See users/ })).toBeDisabled()
  await dialog.getByRole('checkbox', { name: /^Manage users/ }).uncheck()
  await expect(dialog.getByRole('checkbox', { name: /^See users/ })).toBeEnabled()
  await dialog.getByRole('checkbox', { name: /^See users/ }).uncheck()
  await dialog.getByRole('checkbox', { name: /^Manage Item Catalogue/ }).check()
  await dialog.getByRole('button', { name: 'Add Role' }).click()
  const storeRow = page.getByRole('row', { name: /^Storekeeper/ })
  await expect(storeRow).toContainText('Manage Item Catalogue')
  await expect(storeRow).toContainText('0 users')
  // A second role of the same name is refused on its field.
  await page.getByRole('button', { name: 'Add Role' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('storekeeper')
  await dialog.getByRole('button', { name: 'Add Role' }).click()
  await expect(dialog.getByText('Another role already has this name.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // Given to a user besides the employee role: they manage the catalogue, which the employee role alone does not.
  const sam = { name: 'Sam Storekeeper', email: 'sam@example.com', password: 'sam-password-1' }
  await openTab('Users')
  await page.getByRole('button', { name: 'Add User' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(sam.name)
  await dialog.getByLabel('Email').fill(sam.email)
  await expect(dialog.getByRole('checkbox', { name: /^Employee/ })).toBeChecked()
  await dialog.getByRole('checkbox', { name: /^Storekeeper/ }).check()
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(sam.password)
  await dialog.getByLabel('Confirm password').fill(sam.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  await expect(page.getByRole('row', { name: new RegExp(sam.name) })).toContainText('Storekeeper')
  const other = await signInElsewhere(browser, sam.email, sam.password)
  await expect(other.getByRole('heading', { name: 'Employee Dashboard' })).toBeVisible()
  await other.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Item Catalogue' }).click()
  await expect(other.getByRole('button', { name: 'Add Item' })).toBeVisible()
  // Prices take Change Item prices, which Storekeeper lacks: Add Item shows them, disabled.
  await other.getByRole('button', { name: 'Add Item' }).click()
  const itemForm = other.getByRole('dialog')
  await expect(itemForm.getByLabel('Price (€)', { exact: true })).toBeDisabled()
  await expect(itemForm.getByLabel('Purchase price (€)')).toBeDisabled()
  await expect(itemForm.getByText('Changing prices takes the permission Change Item prices.').first()).toBeVisible()
  await itemForm.getByRole('button', { name: 'Cancel' }).click()
  // Not an administrator, so no way to Administration.
  await expect(other.getByRole('link', { name: 'Administration' })).toHaveCount(0)
  await other.context().close()

  // A role someone holds is not deleted.
  await openTab('Roles & permissions')
  await expect(page.getByRole('row', { name: /^Storekeeper/ })).toContainText('1 user')
  await page.getByRole('row', { name: /^Storekeeper/ }).getByRole('button', { name: /^More actions/ }).click()
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('menuitem', { name: 'Delete role…' }).click()
  await expect(page.getByText('Users hold this role. Take it from them on Users first.')).toBeVisible()
  await expect(page.getByRole('row', { name: /^Storekeeper/ })).toBeVisible()
})

test('Export takes Export data: a role without it shows no Export on any list, on a phone neither, until it is given', async ({ browser }) => {
  // The built-in staff roles hold it (migration 0059); a role added since does not, unless ticked.
  await openTab('Roles & permissions')
  await page.getByRole('button', { name: 'Edit Manager' }).click()
  let dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('checkbox', { name: /^Export data/ })).toBeChecked()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('row', { name: /^Storekeeper/ })).not.toContainText('Export data')

  // Someone holding Storekeeper alone: the lists it opens (Orders, Item Catalogue; Employees takes an employee permission),
  // with no Export in the header or under ⋯.
  const ned = { name: 'Ned Noexport', email: 'ned@example.com', password: 'ned-password-1' }
  await openTab('Users')
  await page.getByRole('button', { name: 'Add User' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(ned.name)
  await dialog.getByLabel('Email').fill(ned.email)
  await dialog.getByRole('checkbox', { name: /^Employee/ }).uncheck()
  await dialog.getByRole('checkbox', { name: /^Storekeeper/ }).check()
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(ned.password)
  await dialog.getByLabel('Confirm password').fill(ned.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  await expect(page.getByRole('row', { name: new RegExp(ned.name) })).toContainText('Storekeeper')
  const other = await signInElsewhere(browser, ned.email, ned.password)
  await expect(other.getByRole('heading', { name: 'Create Order' })).toBeVisible()
  const nav = other.getByRole('navigation', { name: 'Main' })
  for (const list of ['Orders', 'Item Catalogue']) {
    await nav.getByRole('link', { name: list }).click()
    await expect(other.getByRole('heading', { name: list, level: 1 })).toBeVisible()
    await expect(other.getByRole('button', { name: 'Export', exact: true })).toHaveCount(0)
  }
  // Item Catalogue's ⋯ (Pictures, Storekeeper's) holds no Export either, on a phone as on a desktop.
  await other.setViewportSize({ width: 375, height: 812 })
  await other.getByRole('button', { name: 'More actions for Item Catalogue' }).click()
  await expect(other.getByRole('menuitem', { name: 'Pictures' })).toBeVisible()
  await expect(other.getByRole('menuitem', { name: 'Export' })).toHaveCount(0)
  await other.keyboard.press('Escape')

  // Given Export data, the role exports, at the next sign-in renewal (here a reload).
  await openTab('Roles & permissions')
  await page.getByRole('button', { name: 'Edit Storekeeper' }).click()
  dialog = page.getByRole('dialog')
  await dialog.getByRole('checkbox', { name: /^Export data/ }).check()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('row', { name: /^Storekeeper/ })).toContainText('Export data')
  await other.reload()
  await other.getByRole('button', { name: 'More actions for Item Catalogue' }).click()
  await expect(other.getByRole('menuitem', { name: 'Export' })).toBeVisible()
  await other.context().close()
})

test('Orders: only a manager deletes an order, after asking; it then leaves Orders', async ({ browser }) => {
  // The administrator has no Delete order: the order's ⋯ holds Copy for WhatsApp only.
  await openTab('Orders')
  const detail = await openOrder(paperRecord)
  await expect(detail.getByRole('heading', { name: paperRecord })).toBeVisible()
  await detail.getByRole('button', { name: `More actions for ${paperRecord}` }).click()
  await expect(page.getByRole('menuitem', { name: 'Copy for WhatsApp' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Delete order…' })).toHaveCount(0)
  await page.keyboard.press('Escape')

  // Mia, the manager from the Users step, with the password reset there.
  const other = await signInElsewhere(browser, 'mia@example.com', 'mia-password-2')
  await throughLauncher(other)
  await expect(other.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await other.goto(webURL + '/orders')
  await expect(other).toHaveURL(/\/orders$/)
  await other.getByRole('link', { name: paperRecord, exact: true }).click()
  const pane = other.getByRole('complementary', { name: 'Order' })
  const more = pane.getByRole('button', { name: `More actions for ${paperRecord}` })
  // Delete asks first, saying the order was given; declining keeps it.
  let asked = ''
  other.once('dialog', (d) => {
    asked = d.message()
    void d.dismiss()
  })
  await more.click()
  await other.getByRole('menuitem', { name: 'Delete order…' }).click()
  expect(asked).toContain(`Delete ${paperRecord}`)
  expect(asked).toContain('given and confirmed')
  await expect(pane.getByRole('heading', { name: paperRecord })).toBeVisible()

  other.once('dialog', (d) => void d.accept())
  await more.click()
  await other.getByRole('menuitem', { name: 'Delete order…' }).click()
  await expect(other).toHaveURL(/\/orders$/)
  await expect(other.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible()
  await expect(other.getByRole('link', { name: paperRecord, exact: true })).toHaveCount(0)

  // Help shows a manager what their role can do: Delete order, but not Users.
  await other.getByRole('link', { name: 'Help' }).click()
  await expect(other.getByRole('heading', { name: 'User guide' })).toBeVisible()
  await expect(other.locator('#orders')).toContainText('Delete order…')
  await expect(other.locator('#users')).toHaveCount(0)
  await other.context().close()

  // Gone for everyone: the administrator's open copy no longer loads, and the list leaves it out.
  await page.reload()
  await expect(page.getByRole('complementary', { name: 'Order' })).toContainText('order not found')
  await openTab('Orders')
  await expect(page.getByRole('link', { name: recordNumber, exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: paperRecord, exact: true })).toHaveCount(0)
})

test('Language: Lithuanian or Russian on Account; the app and every later sign-in follow it', async ({ browser }) => {
  await page.getByRole('link', { name: admin.name }).click()
  await expect(page.getByRole('heading', { name: 'Account' })).toBeVisible()
  let languages = page.getByRole('group', { name: 'Language' })
  await expect(languages.getByRole('button', { name: 'English' })).toHaveAttribute('aria-pressed', 'true')

  // The app switches at once: the page, the navigation and <html lang>.
  await languages.getByRole('button', { name: 'Lietuvių' }).click()
  await expect(page.getByRole('heading', { name: 'Paskyra' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'lt')
  await page.getByRole('navigation', { name: 'Pagrindinė navigacija' }).getByRole('link', { name: 'Užsakymai' }).click()
  await expect(page.getByRole('heading', { name: 'Užsakymai', exact: true })).toBeVisible()
  // The record stays English / Russian whatever the interface language.
  await openOrder(recordNumber)
  await page.getByRole('button', { name: 'Peržiūrėti užsakymą' }).click()
  await expect(page.getByRole('heading', { name: 'Items Given Record / Акт выдачи' })).toBeVisible()

  // Saved on the account, so a sign-in on another device opens in Lithuanian too.
  const other = await signInElsewhere(browser, admin.email, admin.password)
  await throughLauncher(other, 'Darbo drabužiai ir įranga')
  await expect(other.getByRole('heading', { name: 'Suvestinė' })).toBeVisible()
  await other.context().close()

  // Help opens the guide in the user's language; its own switch changes the guide, not the app.
  await page.getByRole('link', { name: 'Pagalba' }).click()
  await expect(page).toHaveURL(/\/help$/)
  await expect(page.getByRole('heading', { name: 'Naudotojo vadovas' })).toBeVisible()
  // An administrator's guide has Users and no Delete order, which is the manager's.
  await expect(page.locator('#users')).toBeVisible()
  await expect(page.locator('#orders')).not.toContainText('Ištrinti užsakymą')
  // Guide language ▾ and Device ▾: menu buttons that say the choice, the menu ticking it.
  await page.getByRole('button', { name: /^Vadovo kalba:/ }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await expect(page.getByRole('heading', { name: 'User guide' })).toBeVisible()
  await expect(page.locator('#create img')).toHaveAttribute('src', /help-img\/en\/desktop\/create-order\.png$/)
  expect(await page.locator('#create img').evaluate((img: HTMLImageElement) => img.decode().then(() => img.naturalWidth))).toBeGreaterThan(0)
  // The guide is the device's: on a desktop the keyboard's way; a phone-sized window shows the phone's
  // screenshots and words; the switch shows another device's, until the window is resized.
  const device = page.getByRole('button', { name: /^Device:/ })
  const chooseDevice = async (name: string) => {
    await device.click()
    await page.getByRole('menuitemradio', { name }).click()
  }
  await expect(device).toHaveAccessibleName('Device: Desktop')
  await expect(page.locator('#orders')).toContainText('J and K move between orders')
  const desk = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(device).toHaveAccessibleName('Device: Phone')
  await expect(page.locator('#create img')).toHaveAttribute('src', /help-img\/en\/phone\/create-order\.png$/)
  await expect(page.locator('#orders')).toContainText('Filters holds Date. The sort button above the orders')
  await expect(page.locator('#shortcuts h2')).toHaveText(/Search$/)
  await chooseDevice('Tablet')
  await expect(page.locator('#create img')).toHaveAttribute('src', /help-img\/en\/tablet\/create-order\.png$/)
  await page.setViewportSize(desk)
  await expect(device).toHaveAccessibleName('Device: Tablet')
  await chooseDevice('Desktop')
  await expect(page.locator('#shortcuts h2')).toHaveText(/Search and shortcuts$/)
  await expect(page.getByRole('navigation', { name: 'Pagrindinė navigacija' }).getByRole('link', { name: 'Užsakymai' })).toBeVisible()

  // Longer labels wrap inside their buttons, not into the padding or past it: Create Order's panel at desktop width.
  await page.goto('/orders/new')
  await expect(page.getByRole('button', { name: 'Peržiūrėti ir pažymėti kaip užsakytą' })).toBeVisible()
  expect(
    await page.evaluate(() =>
      [...document.querySelectorAll('main button')]
        .filter((b) => {
          if (!b.checkVisibility()) return false
          const style = getComputedStyle(b)
          const room = b.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)
          const text = document.createRange()
          text.selectNodeContents(b)
          return text.getBoundingClientRect().width > room + 1
        })
        .map((b) => b.textContent),
    ),
    'buttons whose text is wider than their content box in Lithuanian',
  ).toEqual([])

  await page.getByRole('link', { name: admin.name }).click()
  await page.getByRole('group', { name: 'Kalba' }).getByRole('button', { name: 'Русский' }).click()
  await expect(page.getByRole('heading', { name: 'Учётная запись' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')

  // Longer words must not push any screen sideways on a phone.
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  for (const path of [
    '/dashboard',
    '/orders/new',
    '/orders',
    '/people',
    '/catalogue',
    '/item-sets',
    '/replacements',
    '/help',
    '/admin/users',
    '/admin/roles',
    '/admin/audit',
    '/admin/settings',
    '/admin/mail-templates',
    '/admin/mail-templates/sim.blocking',
    '/admin/suppliers',
    '/admin/system/backups',
    '/account',
  ]) {
    await page.goto(path)
    await expect(page.locator('main h1')).toBeVisible()
    await page.waitForLoadState('networkidle')
    expect(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth <= window.innerWidth &&
          [...document.querySelectorAll('[data-slot=table-container]')].every((t) => t.scrollWidth <= t.clientWidth),
      ),
      `${path} scrolls sideways in Russian`,
    ).toBe(true)
  }
  await page.setViewportSize(desktop)

  // Back to English for the steps after.
  languages = page.getByRole('group', { name: 'Язык' })
  await languages.getByRole('button', { name: 'English' }).click()
  await expect(page.getByRole('heading', { name: 'Account' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
})

test('the confirmation page and hand-over open in the employee’s preferred language', async ({ browser }) => {
  // Ona prefers Russian (set in the Employees step); a new order for her, with its link.
  await openTab('Create Order')
  await page.getByRole('combobox', { name: 'Assigned to' }).click()
  await page.getByRole('combobox', { name: 'Assigned to' }).fill('Kazlausk')
  await page.getByRole('option', { name: /Ona Kazlauskienė/ }).click()
  await addItem('nitrile', /^Protective gloves/)
  await markAsOrdered()
  const record = /WE-\d{6}/.exec((await page.getByText(/Order WE-\d{6} is ordered/).textContent()) ?? '')![0]
  const link = await page.getByLabel('Confirmation link').inputValue()
  await page.getByRole('button', { name: 'Start a new order' }).click()

  // Her phone's browser is English, yet the page opens in Russian; EN still switches it.
  const phone = await (await browser.newContext({ locale: 'en-GB' })).newPage()
  await phone.goto(link)
  await expect(phone.getByRole('button', { name: 'Подтвердить получение' })).toBeVisible()
  const switchLang = phone.getByRole('group', { name: 'Language / Язык' })
  await expect(switchLang.getByRole('button', { name: 'Русский' })).toHaveAttribute('aria-pressed', 'true')
  await switchLang.getByRole('button', { name: 'English' }).click()
  await expect(phone.getByRole('button', { name: 'Confirm receipt' })).toBeVisible()
  await phone.context().close()

  // Hand-over on this (English) staff device opens in Russian too, while Hand over now is shown.
  if (!HAND_OVER_NOW) return
  await openTab('Orders')
  const order = await openOrder(record)
  await order.getByRole('button', { name: 'Hand over now' }).click()
  const screen = page.getByRole('dialog', { name: 'Hand-over / Выдача' })
  await expect(screen.getByRole('button', { name: 'Подтвердить получение' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(screen).toBeHidden()
})

test('Theme: light, dark or the device’s own, kept on this device through a reload and at sign-in', async ({ browser }) => {
  await page.getByRole('link', { name: admin.name }).click()
  const theme = page.getByRole('group', { name: 'Theme' })
  const scheme = () => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme)
  await expect(theme.getByRole('button', { name: 'System' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('html')).not.toHaveAttribute('data-theme')

  await theme.getByRole('button', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  expect(await scheme()).toBe('dark')
  // Set before the first paint, so a reload shows no flash of light.
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(theme.getByRole('button', { name: 'Dark' })).toHaveAttribute('aria-pressed', 'true')
  // The device's, not the account's: this browser's storage without its sign-in shows the sign-in page dark too.
  const deviceOnly = await browser.newContext({ storageState: { cookies: [], origins: (await page.context().storageState()).origins } })
  const tab = await deviceOnly.newPage()
  await tab.goto(webURL)
  await expect(tab.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(tab.locator('html')).toHaveAttribute('data-theme', 'dark')
  // In dark mode the logo is white, the brand book's variation 3 (the brand-mark token).
  expect(await tab.getByRole('img', { name: 'GAVORT' }).evaluate((e) => getComputedStyle(e).fill)).toBe('oklch(0.985 0 0)')
  await deviceOnly.close()
  // A browser that never chose follows its own setting.
  const fresh = await browser.newPage({ colorScheme: 'dark' })
  await fresh.goto(webURL)
  await expect(fresh.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(fresh.locator('html')).not.toHaveAttribute('data-theme')
  expect(await fresh.evaluate(() => getComputedStyle(document.documentElement).colorScheme)).toBe('dark')
  await fresh.close()

  // ⌘K offers the other themes; Light from there.
  await page.keyboard.press('ControlOrMeta+k')
  const palette = page.getByRole('dialog', { name: 'Search or jump to' })
  await palette.getByRole('combobox').fill('theme')
  await expect(palette.getByRole('option', { name: /Dark theme/ })).toHaveCount(0)
  await palette.getByRole('option', { name: /Light theme/ }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  expect(await scheme()).toBe('light')

  await theme.getByRole('button', { name: 'System' }).click()
  await expect(page.locator('html')).not.toHaveAttribute('data-theme')
})

test('a sign-in from before the session cookie signs in again, and a sign-in is read again while the app is open', async ({ browser }) => {
  const context = await browser.newContext({ baseURL: webURL })
  // Every request is signed in by the cookie alone, and says it comes from a script (the API's CSRF check).
  const sent: { method: string; url: string; headers: Record<string, string> }[] = []
  context.on('request', (r) => {
    if (r.url().includes('/api/v1/')) sent.push({ method: r.method(), url: r.url(), headers: r.headers() })
  })
  let tab = await context.newPage()
  // At her dashboard's own address, so signing in stays here (App Launcher is for the start, /).
  await tab.goto('/manager')
  await tab.getByLabel('Email').fill('mia@example.com')
  await tab.getByLabel(/^Password/).fill('mia-password-2')
  await signInWith(tab, 'mia@example.com')
  await expect(tab.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  await tab.close()

  // A browser signed in before A11-3a holds the refresh cookie alone. The server traded those for
  // session cookies until A12-4b; now each of its tabs asks for the password again, and the app no
  // longer tries the trade.
  await context.clearCookies({ name: 'ppe_session' })
  await context.addCookies([{ name: 'ppe_refresh', value: 'a-refresh-token', domain: new URL(webURL).hostname, path: '/api/v1/auth', httpOnly: true, sameSite: 'Strict' }])
  sent.length = 0
  const [a, b] = await Promise.all([context.newPage(), context.newPage()])
  // A fake clock in the first tab only, for the read every 5 minutes below; it runs at real speed till then.
  await a.clock.install()
  await Promise.all([a.goto('/manager'), b.goto('/manager')])
  await expect(a.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await expect(b.getByRole('button', { name: 'Sign in' })).toBeVisible()
  expect(sent.filter((r) => r.method === 'POST' && r.url.endsWith('/api/v1/auth/session'))).toHaveLength(0)
  await b.close()
  await a.getByLabel('Email').fill('mia@example.com')
  await a.getByLabel(/^Password/).fill('mia-password-2')
  await signInWith(a, 'mia@example.com')
  await expect(a.getByRole('heading', { name: 'Manager Dashboard' })).toBeVisible()
  // Signing in clears the old refresh cookie.
  expect(await refreshCookie(context)).toBeUndefined()
  expect(await sessionCookie(context)).toBeDefined()

  // While the app is open it reads the sign-in again every 5 minutes.
  tab = a
  const reread = tab.waitForRequest((r) => r.method() === 'GET' && r.url().endsWith('/api/v1/auth/session'))
  await tab.clock.fastForward(5 * 60_000 + 1000)
  await reread
  await tab.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'People' }).click()
  await expect(tab.getByRole('heading', { name: 'People' })).toBeVisible()

  expect(sent.length).toBeGreaterThan(0)
  for (const r of sent) {
    expect(r.headers['authorization'], `${r.method} ${r.url}`).toBeUndefined()
    expect(r.headers['x-requested-with'], `${r.method} ${r.url}`).toBe('fetch')
  }
  await context.close()
})

test('Keep me signed in unticked: signed in until the browser closes, and remembered for the next sign-in', async ({ browser }) => {
  const context = await browser.newContext({ baseURL: webURL })
  const tab = await context.newPage()
  await tab.goto('/')
  await tab.getByLabel('Email').fill('eli@example.com')
  await tab.getByLabel(/^Password/).fill('eli-password-1')
  await tab.getByRole('checkbox', { name: /^Keep me signed in/ }).uncheck()
  await signInWith(tab, 'eli@example.com')
  await expect(tab.getByRole('heading', { name: 'Employee Dashboard' })).toBeVisible()
  // A browser-session cookie: no expiry of its own.
  expect((await sessionCookie(context))?.expires).toBe(-1)
  await tab.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(tab.getByRole('checkbox', { name: /^Keep me signed in/ })).not.toBeChecked()
  // Sign out clears it.
  expect(await sessionCookie(context)).toBeUndefined()
  await context.close()
})

test('a tab still open for someone else starts again as whoever signs in on this browser after', async ({ browser }) => {
  const context = await browser.newContext({ baseURL: webURL })
  const tab = await context.newPage()
  // At Account, where signing in stays (App Launcher is for the start, /).
  await tab.goto('/account')
  await tab.getByLabel('Email').fill('mia@example.com')
  await tab.getByLabel(/^Password/).fill('mia-password-2')
  await signInWith(tab, 'mia@example.com')
  await expect(tab.getByRole('link', { name: 'Mia Manager' })).toBeVisible()
  await tab.evaluate(() => Object.assign(window, { notReloaded: true }))

  // Another tab signs in as Eli (as its Sign in does: the login, then the message to the other tabs).
  const other = await context.newPage()
  await other.goto('/account')
  await other.evaluate(async () => {
    const res = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'fetch' },
      body: JSON.stringify({ email: 'eli@example.com', password: 'eli-password-1', keep_signed_in: true }),
    })
    if (!res.ok) throw new Error(`login: ${res.status}`)
    new BroadcastChannel('workwear.session').postMessage('signed-in')
  })
  // Mia's tab starts again, as Eli's: nothing it held for her is kept.
  await expect(tab.getByRole('link', { name: 'Eli Employee' })).toBeVisible()
  expect(await tab.evaluate(() => 'notReloaded' in window)).toBe(false)
  await context.close()
})

test('a browser that keeps no cookies is told so at Sign in, not that the password is wrong', async ({ browser }) => {
  const context = await browser.newContext({ baseURL: webURL })
  // The login's cookies are dropped on the way, as a browser blocking this site's cookies drops them:
  // route.fetch stores them in the context, so they are cleared too.
  await context.route('**/api/v1/auth/login', async (route) => {
    const res = await route.fetch()
    await context.clearCookies()
    const headers = Object.fromEntries(Object.entries(res.headers()).filter(([k]) => k.toLowerCase() !== 'set-cookie'))
    await route.fulfill({ response: res, headers })
  })
  const tab = await context.newPage()
  await tab.goto('/manager')
  await tab.getByLabel('Email').fill('mia@example.com')
  await tab.getByLabel(/^Password/).fill('mia-password-2')
  await signInWith(tab, 'mia@example.com')
  await expect(tab.getByText('Your password is right, but this browser blocks cookies for this site')).toBeVisible()
  expect(await sessionCookie(context)).toBeUndefined()
  // The sign-in the login made, which no cookie can carry, is left to expire unused (A12-4c).
  await context.close()
})

test('Account: signed-in devices, each but this one with Sign out', async ({ browser }) => {
  await page.getByRole('link', { name: admin.name }).click()
  const devices = page.getByRole('list', { name: 'Signed-in devices' })
  // Earlier steps signed in on other browsers: closing them did not sign them out.
  await expect(devices.getByRole('listitem').first()).toContainText('This device')
  await expect(devices.getByRole('listitem').first()).toContainText('Kept signed in')
  await page.getByRole('button', { name: 'Sign out all other devices' }).click()
  await expect(devices.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByText('You are not signed in anywhere else.')).toBeVisible()

  // A laptop signs in; Account lists it with its own Sign out, which signs it out.
  const laptop = await signInElsewhere(browser, admin.email, admin.password)
  await throughLauncher(laptop)
  await expect(laptop.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await page.reload()
  await expect(devices.getByRole('listitem')).toHaveCount(2)
  await devices.getByRole('button', { name: /^Sign out Chrome/ }).click()
  await expect(devices.getByRole('listitem')).toHaveCount(1)
  await laptop.reload()
  await expect(laptop.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await laptop.context().close()
})

test('Account: Install app takes the browser’s prompt, says how on an iPhone, and knows the app runs from the home screen', async ({ browser }) => {
  // Desktop Chrome offers its prompt only to an installable page it trusts; this one is offered by hand, as Chrome would.
  await page.getByRole('link', { name: admin.name }).click()
  const card = page.locator('[data-slot=install-app]')
  await expect(card).toHaveCount(0)
  const prompted = await page.evaluate(() => {
    const e = Object.assign(new Event('beforeinstallprompt', { cancelable: true }), {
      prompt: async () => {
        ;(window as unknown as { __prompted: boolean }).__prompted = true
      },
      userChoice: Promise.resolve({ outcome: 'accepted' }),
    })
    window.dispatchEvent(e)
    return e.defaultPrevented
  })
  // Chrome's own banner is held back for the button.
  expect(prompted).toBe(true)
  await expect(card.locator('[data-slot=card-title]', { hasText: 'Install app' })).toBeVisible()
  await card.getByRole('button', { name: 'Install app' }).click()
  expect(await page.evaluate(() => (window as unknown as { __prompted?: boolean }).__prompted)).toBe(true)
  await expect(card).toContainText('Installed. Open the app from the home screen.')

  // An iPhone has no prompt: Share, then Add to Home Screen; opened from the home screen, the card says so.
  const iphone = await browser.newContext({ ...deviceProfiles['iPhone 15'], baseURL: webURL })
  const phone = await iphone.newPage()
  await phone.goto('/')
  await phone.getByLabel('Email').fill(admin.email)
  await phone.getByLabel(/^Password/).fill(admin.password)
  await signInWith(phone, admin.email)
  await expect(phone).toHaveURL(/\/apps\/$/)
  await phone.goto('/account')
  const phoneCard = phone.locator('[data-slot=install-app]')
  await expect(phoneCard).toContainText('tap Share, then Add to Home Screen')
  await phone.addInitScript(() => Object.defineProperty(navigator, 'standalone', { value: true }))
  await phone.reload()
  await expect(phoneCard).toContainText('You are using the app from the home screen.')
  // Leave no extra signed-in device for the steps after.
  await phone.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(phone.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await iphone.close()
})

test('Account: change password, then only the new one signs in, and the other devices are signed out', async ({ browser }) => {
  const newPassword = 'e2e-new-password-456'
  const laptop = await signInElsewhere(browser, admin.email, admin.password)
  await throughLauncher(laptop)
  await expect(laptop.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await page.getByRole('link', { name: admin.name }).click()
  await expect(page.getByRole('heading', { name: 'Account' })).toBeVisible()
  // A hidden username field tells a password manager whose password changes.
  await expect(page.locator('input[autocomplete=username]')).toHaveValue(admin.email)

  // Wrong current password is reported on its field.
  await page.getByLabel('Current password').fill('not-the-password')
  await page.getByLabel('New password', { exact: false }).first().fill(newPassword)
  await page.getByLabel('Confirm new password').fill(newPassword)
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByText('The current password is incorrect.')).toBeVisible()

  await page.getByLabel('Current password').fill(admin.password)
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByText('Password changed')).toBeVisible()
  await expect(page.getByText('Your other devices have been signed out.')).toBeVisible()
  // The laptop is signed out; this device is not.
  await laptop.reload()
  await expect(laptop.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await laptop.context().close()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Account' })).toBeVisible()

  // Sign out ends the sign-in on the server: a reload does not bring it back.
  await page.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  expect(await refreshCookie(page.context())).toBeUndefined()
  await page.reload()
  await page.getByLabel('Email').fill(admin.email)
  await page.getByLabel(/^Password/).fill(admin.password)
  await signInWith(page, admin.email)
  await expect(page.getByText('Wrong email or password.')).toBeVisible()

  await page.getByLabel(/^Password/).fill(newPassword)
  await signInWith(page, admin.email)
  await expect(page.getByRole('link', { name: admin.name })).toBeVisible()
})

test('Sign in: too many failed attempts for one account are refused for a while', async ({ browser }) => {
  // API_LOGIN_EMAIL_FAILURES (10) failures for one email within 15 minutes; an email with no account counts too.
  const other = await (await browser.newContext({ baseURL: webURL })).newPage()
  await other.goto('/')
  await other.getByLabel('Email').fill('nobody@example.com')
  for (let i = 0; i < 10; i++) {
    await other.getByLabel(/^Password/).fill(`guess-${i}`)
    await signInWith(other, 'nobody@example.com')
    await expect(other.getByText('Wrong email or password.')).toBeVisible()
    await other.getByLabel(/^Password/).fill('')
  }
  await other.getByLabel(/^Password/).fill('guess-10')
  await signInWith(other, 'nobody@example.com')
  await expect(other.getByText('Too many sign-in attempts. Wait a few minutes, then try again.')).toBeVisible()
  await other.context().close()
})

test('Scan SIMs: photos of the cards read into a list, checked, added at once', async () => {
  test.skip(!runsApp('sim-scan'), 'Scan SIMs is not published (E2E_APPS)')
  // The trial app on the apps origin (A15-3c), signed in by hand-over from the staff app's session. The cards are
  // made up (fixtures/sim-cards/make.ts).
  await page.goto(`${appsURL}/sim-scan/`)
  await expect(page.getByRole('heading', { name: 'Scan SIMs' })).toBeVisible()
  // What every card of the batch shares, from Settings (the default provider, its plan and the default value):
  // a read-only line; Edit turns it over to the form, and Cancel or Save back.
  const shared = page.getByRole('region', { name: 'For every SIM' })
  await expect(shared).toContainText('Telia')
  await expect(shared).toContainText('Biz 5 GB')
  await expect(shared).toContainText('€25.00')
  await expect(shared.getByRole('textbox')).toHaveCount(0)
  await shared.getByRole('button', { name: 'Edit For every SIM' }).click()
  await expect(shared.getByLabel('Provider')).toHaveValue('Telia')
  await expect(shared.getByLabel('Plan')).toHaveValue('Biz 5 GB')
  await expect(shared.getByLabel('Non-return Value (€)')).toHaveValue('25.00')
  await shared.getByLabel('Plan').fill('Changed, then cancelled')
  await shared.getByRole('button', { name: 'Cancel' }).click()
  await expect(shared.getByRole('textbox')).toHaveCount(0)
  await expect(shared).toContainText('Biz 5 GB')
  // A card at a time: a photo of each side. The front's barcode is its SIM No. (never the product code); with
  // only that, the card stays here, Next SIM dimmed, until the back's photo fills in its PIN and PUK.
  const photo = (name: string) => join(repoRoot, 'web/e2e/fixtures/sim-cards', name)
  const current = page.getByRole('region', { name: 'SIM 1' })
  // A phone scans with the camera, full screen, as a camera app: no card at a time there, and no Choose Photos
  // while the camera can be used. Before the first card the camera shows what every SIM gets (the provider and plan,
  // the value), with its edit button; where the camera
  // does not start (here, no camera is allowed), it offers photos instead.
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(current).toBeHidden()
  await expect(page.getByText('Scan the cards with the camera, card after card.', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Choose Photos' })).toBeHidden()
  await page.getByRole('button', { name: 'Scan with the Camera' }).click()
  const phoneCamera = page.getByRole('dialog', { name: 'Scan SIMs' })
  await expect(phoneCamera.getByText('Telia · Biz 5 GB', { exact: true })).toBeVisible()
  await expect(phoneCamera.getByText('Value €25.00')).toBeVisible()
  await expect(phoneCamera.getByRole('button', { name: /^Edit For every SIM: Telia/ })).toBeVisible()
  await expect(phoneCamera.getByRole('alert')).toBeVisible()
  await expect(phoneCamera.getByRole('button', { name: 'Choose Photos' })).toBeVisible()
  await expect(phoneCamera.getByRole('button', { name: 'Review 0 SIMs' })).toBeDisabled()
  await expect(phoneCamera.getByRole('button', { name: 'No Back' })).toBeDisabled()
  await phoneCamera.getByRole('button', { name: 'Close the camera' }).click()
  await expect(phoneCamera).toBeHidden()
  await page.setViewportSize(desktop)
  await expect(current).toBeVisible()
  await expect(page.getByText('Or scan with the camera, card after card, or choose photos taken earlier.', { exact: true })).toBeVisible()
  const takePhoto = async (side: string, name: string) => {
    const chooser = page.waitForEvent('filechooser')
    await current.getByRole('button', { name: side }).click()
    await (await chooser).setFiles(photo(name))
  }
  await expect(current.getByText(/Not a SIM No/)).toHaveCount(0)
  await takePhoto('Photo of the SIM No.', 'card-1-front.png')
  // The values read are plain text, to take little room; Edit turns them into fields.
  await expect(current.getByTestId('sim-no')).toHaveText('8937099000000000049', { timeout: 60_000 })
  await expect(current.getByTestId('pin')).toHaveText('–')
  await expect(current.getByRole('button', { name: 'Next SIM' })).toBeDisabled()
  // Edit turns the values into fields: a digit typed wrong fails the check digit.
  await current.getByRole('button', { name: 'Edit' }).click()
  await current.getByLabel('SIM No.', { exact: true }).fill('8937099000000000048')
  await expect(current.getByText('The last digit does not check')).toBeVisible()
  await current.getByLabel('SIM No.', { exact: true }).fill('8937099000000000049')
  await expect(current.getByText('The last digit does not check')).toHaveCount(0)
  const rows = page.getByTestId('scan-row')
  await expect(rows).toHaveCount(0)
  await takePhoto('Photo of the PIN and PUK', 'card-1-back.png')
  // All three filled in: the card goes to the list, and the next one starts.
  await expect(page.getByText('SIM 1 is in the list.')).toBeVisible({ timeout: 90_000 })
  await expect(page.getByRole('heading', { name: 'SIM 2' })).toBeVisible()
  await expect(rows).toHaveCount(1)
  // Photos taken earlier: front, back, card after card.
  await page.getByLabel('Choose Photos').setInputFiles(['card-2-front.png', 'card-2-back.png'].map(photo))
  await expect(rows).toHaveCount(2, { timeout: 90_000 })
  // The barcodes were read in the barcode reader's own worker, not on the page's thread (behind Caddy, under the policy).
  expect(page.workers().map((w) => w.url())).toContainEqual(expect.stringMatching(/barcode\.worker/))
  await expect(rows.nth(0).getByTestId('sim-no')).toHaveText('8937099000000000049')
  await expect(rows.nth(0).getByTestId('pin')).toHaveText('4826')
  await expect(rows.nth(0).getByTestId('puk')).toHaveText('31597264')
  await expect(rows.nth(1).getByTestId('sim-no')).toHaveText('8937099000000000056')
  await expect(rows.nth(1).getByTestId('pin')).toHaveText('7051')
  await expect(rows.nth(1).getByTestId('puk')).toHaveText('68203915')
  // A card in the list is not edited, only removed.
  await expect(rows.nth(1).getByRole('button', { name: /^Edit/ })).toHaveCount(0)
  await expect(rows.nth(1).getByRole('textbox')).toHaveCount(0)
  // On a phone the list is rows that open the card's sheet (the ones to fix first), with Add and Scan More in a bar at the bottom.
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(page.getByText('All ready to add')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Scan More' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add 2 SIMs' })).toBeInViewport()
  await page.getByRole('button', { name: 'Check SIM 2' }).click()
  const cardSheet = page.getByRole('dialog', { name: 'SIM 2' })
  // Read only at first, no field to bring up the keyboard; the pencil turns the values into fields.
  await expect(cardSheet.getByTestId('pin')).toHaveText('7051')
  await expect(cardSheet.getByRole('textbox')).toHaveCount(0)
  await cardSheet.getByRole('button', { name: 'Edit SIM No., PIN and PUK' }).click()
  await expect(cardSheet.getByLabel('PIN', { exact: true })).toHaveValue('7051')
  await expect(cardSheet.getByLabel('SIM No.', { exact: true })).toBeFocused()
  await cardSheet.getByRole('button', { name: 'Done' }).click()
  await expect(cardSheet).toBeHidden()
  await page.setViewportSize(desktop)
  // Scrolled, the screen's own header alone is at the top: the app's bar scrolls away (AppFrame).
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await expect
    .poll(() => page.evaluate(() => document.elementFromPoint(window.innerWidth / 2, 8)?.closest('[data-slot=page-header]') !== null))
    .toBe(true)
  await expect(page.locator('[data-slot=app-frame-bar]')).not.toBeInViewport()
  await page.getByRole('button', { name: 'Add 2 SIMs' }).click()
  await expect(page.getByText('2 SIMs added, Not Activated:')).toBeVisible()
  await expect(rows).toHaveCount(0)
  // The same card again is already in SIM Cards, named with a link to it.
  await page.getByLabel('Choose Photos').setInputFiles([photo('card-1-front.png')])
  await expect(rows.nth(0).getByText('Already in SIM Cards.')).toBeVisible({ timeout: 60_000 })
  await expect(rows.nth(0).getByRole('link', { name: 'Open' })).toHaveAttribute('href', new RegExp(`^${webURL}/assets/sim-cards/[0-9a-f-]{36}$`))
  await expect(page.getByRole('button', { name: 'Add 1 SIM' })).toBeDisabled()
  await expect(rows.nth(0).getByText('No back: added without PIN and PUK.')).toBeVisible()

  // Show PIN and PUK: found by part of its number, shown, and recorded without the codes, by the app's token
  // (it needs no recent sign-in, A15-4). The list scanned so far is kept meanwhile: the tab switch only hides Scan.
  const nav = page.getByRole('navigation', { name: 'Main' })
  await nav.getByRole('link', { name: 'PIN and PUK' }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows.nth(0)).toBeHidden()
  await page.getByLabel('SIM No. or phone number').fill('0000000049')
  const found = page.getByRole('listitem').filter({ hasText: '8937099000000000049' })
  await found.getByRole('button', { name: 'Show PIN and PUK' }).click()
  await expect(found.getByText('4826', { exact: true })).toBeVisible()
  await expect(found.getByText('31597264', { exact: true })).toBeVisible()
  await expect(found.getByText('Shown and recorded in the Audit log.')).toBeVisible()
  // Back on Scan, the card is still in the list; leaving PIN and PUK took its shown codes with it.
  await nav.getByRole('link', { name: 'Scan', exact: true }).click()
  await expect(rows.nth(0).getByTestId('sim-no')).toHaveText('8937099000000000049')
  await expect(page.getByText('31597264', { exact: true })).toHaveCount(0)
  // Leaving with SIMs not added asks first, and so does Clear List.
  let asked = ''
  page.once('dialog', (d) => {
    asked = d.message()
    void d.dismiss()
  })
  await page.getByRole('link', { name: 'SIM Cards', exact: true }).click()
  await expect.poll(() => asked).toBe('1 SIM is not added yet. Leave and drop it?')
  await expect(rows).toHaveCount(1)
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('button', { name: 'Clear List' }).click()
  await expect(rows).toHaveCount(0)

  // In SIM Cards, the two cards as any SIM added: Not Activated, in the Office, the provider and plan chosen once.
  await page.goto('/assets/sim-cards')
  const added = page.getByRole('row', { name: /8937099000000000049/ })
  await expect(added.getByText('Not Activated', { exact: true })).toBeVisible()
  await expect(added).toContainText('Office')
  await expect(page.getByRole('row', { name: /8937099000000000056/ })).toBeVisible()
  await added.getByRole('link').first().click()
  await openSection(/^Changes/)
  await expect(page.getByText('PIN and PUK shown')).toBeVisible()
  await expect(page.getByText('4826')).toHaveCount(0)

  // In the staff app the card's key shows them too (WARE-37): asked for on the click, so recorded again, with no
  // password asked; Done takes them off the page. A card without them has the key greyed out.
  await page.getByRole('button', { name: 'Show PIN and PUK' }).click()
  const codes = page.getByRole('dialog', { name: 'PIN and PUK' })
  await expect(codes).toContainText('SIM-')
  await expect(codes).toContainText('8937099000000000049')
  await expect(codes).toContainText('4826')
  await expect(codes).toContainText('31597264')
  await expect(codes.getByRole('button', { name: 'Copy PUK' })).toBeVisible()
  await codes.getByRole('button', { name: 'Done' }).click()
  await expect(codes).toBeHidden()
  await expect(page.getByText('31597264')).toHaveCount(0)
  await expect(page.getByText('PIN and PUK shown')).toHaveCount(2)
  // The SIM added by hand on Add SIM, earlier, has none.
  await page.goto('/assets/sim-cards')
  await page.getByRole('row', { name: /0089370011/ }).getByRole('link').first().click()
  await expect(page.getByRole('button', { name: 'Show PIN and PUK' })).toBeDisabled()
})

test('Import Documents: a passport and an ID card read from photos, checked and saved to Personnel files', async () => {
  test.skip(!runsApp('docs-import'), 'Import Documents is not started (E2E_APPS)')
  // Each photo is read twice in the browser (FR-4): a few seconds each.
  test.setTimeout(240_000)
  // The documents are made up (fixtures/documents/make.ts), in OCR-B, marked SPECIMEN.
  const specimen = (name: string) => join(repoRoot, 'web/e2e/fixtures/documents', name)
  // Without Personnel Documents, an administrator included, the app is not theirs: its hand-over sends them to
  // App Launcher, which shows the apps they have.
  await page.goto(`${appsURL}/docs-import/`)
  await expect(page).toHaveURL(`${webURL}/apps/`)
  // The built-in role Personnel Documents (role.PersonnelID), given in the database and seen at the next load
  // (permissionsSeen); and Testers (role.TestersID), as the app is a POC: its tile, and so its hand-over, is theirs.
  const db = new pg.Client({ connectionString: dbDSN })
  await db.connect()
  try {
    await db.query(giveRoleSQL, [admin.email, 'a0e1d000-0000-4000-8000-000000000006'])
    await db.query(giveRoleSQL, [admin.email, 'a0e1d000-0000-4000-8000-000000000005'])
  } finally {
    await db.end()
  }
  await permissionsSeen(page, ['personnel.document.write'])
  await permissionsSeen(page, ['launcher.app.preview'])
  await page.goto(`${appsURL}/docs-import/`)

  // A passport, for an employee made from it: one photo of its data page, read twice in the browser.
  await expect(page.getByRole('heading', { name: 'Whose document is it?' })).toBeVisible()
  await page.getByRole('button', { name: 'New Employee from Document' }).click()
  await expect(page.getByText('A new employee, from the document')).toBeVisible()
  await page.getByLabel('Choose Photo').setInputFiles(specimen('passport-lt.jpg'))
  await expect(page.getByText('Code lines found. Read twice, the same both times.')).toBeVisible({ timeout: 90_000 })
  // The MRZ was found in the image worker, not on the page's thread (behind Caddy, under the device policy).
  expect(page.workers().map((w) => w.url())).toContainEqual(expect.stringMatching(/image\.worker/))
  await page.getByRole('button', { name: 'Review' }).click()
  await expect(page.getByRole('heading', { name: 'Check what was read' })).toBeVisible()
  await expect(page.getByLabel('Code lines (MRZ)')).toHaveValue(/^P<LTUPAVYZDYS<<JONAS/)
  await expect(page.getByLabel('Surname')).toHaveValue('Pavyzdys')
  await expect(page.getByLabel('Given names')).toHaveValue('Jonas')
  const read = page.getByRole('region', { name: 'Read from the code lines' })
  await expect(read).toContainText('91234567')
  await expect(read).toContainText('1933-09-24')
  await expect(read).toContainText('33309240064')
  // A character changed by hand fails its check digit, and Save waits; put back, it passes.
  const lines = page.getByLabel('Code lines (MRZ)')
  const original = await lines.inputValue()
  await lines.fill(original.replace('3309243', '3309253'))
  await expect(page.getByText(/check digit does not match/).first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Next: Portrait' })).toBeDisabled()
  await lines.fill(original)
  // Both reads agreed, so no comparison with the document is asked for.
  await expect(page.getByRole('checkbox', { name: /I have compared the code lines/ })).toHaveCount(0)
  await page.getByLabel('Place of Birth').fill('Vilnius')
  await page.getByRole('checkbox', { name: /Add to Employee Record/ }).check()
  // The portrait, found from the code lines' place on the page: kept, and made the employee's photo.
  await page.getByRole('button', { name: 'Next: Portrait' }).click()
  await expect(page.getByRole('heading', { name: 'The portrait' })).toBeVisible()
  const crop = page.getByRole('group', { name: 'Portrait box' })
  await expect(crop).toBeVisible()
  // It starts over the specimen's portrait (centred 22 mm across and 34 mm down the 125 × 88 mm page),
  // placed from where the code lines were found.
  const picture = await page.getByRole('img', { name: 'The document, with the portrait’s box' }).boundingBox()
  const before = await crop.boundingBox()
  expect(Math.abs((before!.x + before!.width / 2 - picture!.x) / picture!.width - 22 / 125)).toBeLessThan(0.04)
  expect(Math.abs((before!.y + before!.height / 2 - picture!.y) / picture!.height - 34 / 88)).toBeLessThan(0.06)
  // The keyboard moves and sizes it, inside the picture.
  await crop.focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('+')
  const after = await crop.boundingBox()
  expect(after!.width).toBeGreaterThan(before!.width)
  await page.getByRole('checkbox', { name: /Also make it the employee's photo/ }).check()
  await page.getByRole('button', { name: 'Save Document' }).click()
  await expect(page.getByRole('heading', { name: 'Document saved' })).toBeVisible()
  await expect(page.getByText('Passport · LTU · valid until 2031-05-15')).toBeVisible()
  await expect(page.getByText('91234567')).toHaveCount(0)

  // The same passport again: the register knows it, and Save is not offered.
  await page.getByRole('button', { name: 'Import Another' }).click()
  await page.getByRole('button', { name: 'New Employee from Document' }).click()
  await page.getByLabel('Choose Photo').setInputFiles(specimen('passport-lt.jpg'))
  await page.getByRole('button', { name: 'Review' }).click({ timeout: 90_000 })
  await expect(page.getByText('This document is already on file.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Next: Portrait' })).toBeDisabled()
  await page.getByRole('button', { name: 'Back' }).click()
  await page.getByRole('button', { name: 'Change' }).click()

  // An ID card for a new employee: its front, then its back, which has the code lines; the names typed as printed.
  await page.getByRole('button', { name: 'New Employee from Document' }).click()
  await page.getByRole('button', { name: 'ID card or residence permit' }).click()
  await page.getByLabel('Choose Photo').setInputFiles(specimen('id-lt-front.jpg'))
  await expect(page.getByText('This is the front. Photograph the back too, with the code lines.')).toBeVisible({ timeout: 90_000 })
  await page.getByLabel('Choose Photo').setInputFiles(specimen('id-lt-back.jpg'))
  await expect(page.getByText(/^Code lines found\./)).toBeVisible({ timeout: 90_000 })
  await page.getByRole('button', { name: 'Review' }).click()
  await expect(page.getByLabel('Surname')).toHaveValue('Pavyzdyte')
  await page.getByLabel('Surname').fill('Pavyzdytė')
  await page.getByLabel('Given names').fill('Eglė')
  const compared = page.getByRole('checkbox', { name: /I have compared the code lines/ })
  if (await compared.isVisible()) await compared.check()
  // On a phone the review fits the screen: nothing scrolls sideways.
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.setViewportSize(desktop)
  // The card's portrait is on its front, taken as filling its photo.
  await page.getByRole('button', { name: 'Next: Portrait' }).click()
  await expect(page.getByRole('group', { name: 'Portrait box' })).toBeVisible()
  await page.getByRole('button', { name: 'Save Document' }).click()
  await expect(page.getByText('ID card · LTU · valid until 2033-03-03')).toBeVisible()

  // The employee made from the card is on the staff app's Employees, with the name as typed.
  await page.goto('/people')
  await expect(page.getByRole('row', { name: /Eglė Pavyzdytė/ })).toBeVisible()

  // On the passport holder's page, Identity: the document, never its number until Show Document,
  // which is recorded and hides again; a copy shown; Mark Employment Ended for the cleanup to run from.
  await page.getByRole('row', { name: /Jonas Pavyzdys/ }).click()
  await openSection(/^Identity/)
  const passport = page.getByRole('listitem', { name: 'Passport LTU' })
  await expect(passport).toContainText('Valid until 2031-05-15')
  await expect(passport).toContainText('On the employee record')
  await expect(passport.getByText('91234567')).toHaveCount(0)
  await passport.getByRole('button', { name: 'Show Document' }).click()
  await expect(passport.getByText('91234567', { exact: true })).toBeVisible()
  await expect(passport.getByText('33309240064', { exact: true })).toBeVisible()
  await expect(passport.getByText('Vilnius')).toBeVisible()
  await passport.getByRole('button', { name: 'Hide' }).click()
  await expect(passport.getByText('91234567')).toHaveCount(0)
  await expect(passport.getByRole('button', { name: 'Show Portrait' })).toBeVisible()
  await passport.getByRole('button', { name: 'Show Page' }).click()
  await expect(passport.getByRole('img', { name: 'Show Page' })).toBeVisible()
  await passport.getByRole('button', { name: 'Hide' }).click()
  await page.getByRole('button', { name: 'Mark Employment Ended' }).click()
  await page.getByLabel('Ended on').fill('2026-10-31')
  await page.getByRole('button', { name: 'Mark Employment Ended' }).last().click()
  await expect(page.getByRole('region', { name: 'Retention' })).toContainText('2026-10-31')
  await expect(page.getByRole('button', { name: 'Clear End of Employment' })).toBeVisible()
  // The portrait is the employee's photo too.
  await openSection(/^Photos/)
  await expect(page.getByRole('img', { name: /Jonas Pavyzdys/ }).first()).toBeVisible()
  // The Changes say so, never what the document holds (read again: they load as the page opens).
  await page.reload()
  await openSection(/^Changes/)
  await expect(page.getByText('Identity document shown').first()).toBeVisible()
  await expect(page.getByText('Employment ended').first()).toBeVisible()
})

test('Import Documents, live: the camera reads a passport held inside its frame, the same in two frames', async ({ browser }) => {
  test.skip(!runsApp('docs-import'), 'Import Documents is not started (E2E_APPS)')
  test.setTimeout(240_000)
  // The camera is Chromium's fake one, playing a Motion JPEG: the made-up German passport held inside
  // the guide frame, on a dark table, 1280 × 960 (4:3, as the view). It plays in a browser of its own,
  // started with the camera's flags, signed in there as anyone would be.
  const drawing = await (await browser.newContext({ viewport: { width: 1280, height: 960 } })).newPage()
  const passport = (await readFile(join(repoRoot, 'web/e2e/fixtures/documents/passport-de.jpg'))).toString('base64')
  await drawing.setContent(
    `<body style="margin:0;width:1280px;height:960px;background:#2b2b2b;display:grid;place-items:center">` +
      `<img src="data:image/jpeg;base64,${passport}" style="width:1000px;box-shadow:0 8px 24px #000"></body>`,
  )
  await drawing.locator('img').evaluate((img: HTMLImageElement) => img.decode())
  const frame = await drawing.screenshot({ type: 'jpeg', quality: 92 })
  await drawing.context().close()
  const video = join(await mkdtemp(join(tmpdir(), 'ppe-e2e-camera-')), 'passport.mjpeg')
  await writeFile(video, Buffer.concat(Array.from({ length: 10 }, () => frame)))
  // A user of its own, so no other step's sign-in or password matters: made as the test admin is
  // (api -seed-admin), then holding Personnel Documents alone, set in the database.
  const clerk = { name: 'Rasa Records', email: 'rasa@example.com', password: 'rasa-password-1' }
  execFileSync('go', ['run', './cmd/api', '-seed-admin'], {
    cwd: repoRoot,
    env: { ...apiEnv(), API_SEED_USER_EMAIL: clerk.email, API_SEED_USER_PASSWORD: clerk.password, API_SEED_USER_NAME: clerk.name },
    stdio: 'ignore',
  })
  const db = new pg.Client({ connectionString: dbDSN })
  await db.connect()
  try {
    await db.query(takeRoleSQL, [clerk.email, null])
    await db.query(giveRoleSQL, [clerk.email, 'a0e1d000-0000-4000-8000-000000000006'])
    // A tester too: Import Documents is a POC, so its tile and hand-over are testers'.
    await db.query(giveRoleSQL, [clerk.email, 'a0e1d000-0000-4000-8000-000000000005'])
  } finally {
    await db.end()
  }
  const camera = await chromium.launch({
    args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', `--use-file-for-fake-video-capture=${video}`],
  })
  try {
    const live = await (await camera.newContext()).newPage()
    // Signed out, the app's hand-over sends them to sign in on the staff origin (App Launcher), then back to it.
    await live.goto(`${appsURL}/docs-import/`)
    await expect(live).toHaveURL(`${webURL}/apps/`)
    await live.getByLabel('Email').fill(clerk.email)
    await live.getByLabel(/^Password/).fill(clerk.password)
    await signInWith(live, clerk.email)
    await live.goto(`${appsURL}/docs-import/`)
    await live.getByRole('button', { name: 'New Employee from Document' }).click()
    await live.getByRole('button', { name: 'Camera', exact: true }).click()
    await expect(live.getByLabel('The camera’s picture')).toBeVisible()
    await expect(live.getByText('Hold the photo page inside the frame, its code lines in the band at the bottom.')).toBeVisible()
    // Read live, the same twice: taken as the page's picture, without a second reading of the photo.
    await expect(live.getByText('Code lines found. Read twice, the same both times.')).toBeVisible({ timeout: 120_000 })
    await expect(live.getByLabel('The camera’s picture')).toHaveCount(0)
    await live.getByRole('button', { name: 'Review' }).click()
    await expect(live.getByLabel('Code lines (MRZ)')).toHaveValue(/^P<D<<MUELLER<LUEDENSCHEIDT<<JUERGEN<HANS/)
    await expect(live.getByRole('region', { name: 'Read from the code lines' })).toContainText('C4H7K2M95')
    await expect(live.getByRole('checkbox', { name: /I have compared the code lines/ })).toHaveCount(0)
  } finally {
    await camera.close()
  }
})

test('Import Documents, AI colour photo: Settings → AI with a key, a portrait coloured with consent, labelled, and its cost on AI Usage', async ({ browser }) => {
  test.skip(!runsApp('docs-import'), 'Import Documents is not started (E2E_APPS)')
  test.setTimeout(240_000)
  // OpenAI is a fake here (API_OPENAI_BASE_URL): it takes one key and answers an edit with a flat
  // skin-coloured picture and its usage, as OpenAI's image edits answer.
  const shot = await (await browser.newContext({ viewport: { width: 64, height: 96 } })).newPage()
  await shot.setContent('<body style="margin:0;background:#c8875a"></body>')
  const coloured = (await shot.screenshot({ type: 'png' })).toString('base64')
  await shot.context().close()
  const key = 'sk-e2e-0123456789abcdef4f2a'
  const edits: string[] = []
  const openAI = createServer((req, res) => {
    const chunks: Buffer[] = []
    req.on('data', (c: Buffer) => chunks.push(c))
    req.on('end', () => {
      res.setHeader('Content-Type', 'application/json')
      if (req.headers.authorization !== `Bearer ${key}`) {
        res.statusCode = 401
        return res.end(JSON.stringify({ error: { code: 'invalid_api_key', type: 'invalid_request_error' } }))
      }
      if (req.method === 'GET' && req.url === '/v1/models') return res.end(JSON.stringify({ data: [] }))
      if (req.method === 'POST' && req.url === '/v1/images/edits') {
        edits.push(Buffer.concat(chunks).toString('latin1'))
        res.setHeader('x-request-id', 'req_e2e')
        return res.end(
          JSON.stringify({
            data: [{ b64_json: coloured }],
            usage: { input_tokens: 1050, input_tokens_details: { text_tokens: 50, image_tokens: 1000 }, output_tokens: 4160 },
          }),
        )
      }
      res.statusCode = 404
      res.end('{}')
    })
  })
  await new Promise<void>((resolve) => openAI.listen(openAIPort, '127.0.0.1', resolve))
  try {
    // Colouring takes its own permission, in no built-in role: a role of the administrator's for it,
    // made in the database and seen at the next page load (permissionsSeen), with
    // Personnel Documents (role.PersonnelID), as the first Import Documents step gives it.
    const db = new pg.Client({ connectionString: dbDSN })
    await db.connect()
    try {
      await db.query(giveRoleSQL, [admin.email, 'a0e1d000-0000-4000-8000-000000000006'])
      const colour = (
        await db.query(
          `WITH r AS (INSERT INTO access.roles (id, name, created_at, updated_at)
                    VALUES (gen_random_uuid(), 'AI colour photos', now(), now()) RETURNING id),
                p AS (INSERT INTO access.role_actions (role_id, action) SELECT id, 'personnel.portrait.colorize' FROM r)
           SELECT id FROM r`,
        )
      ).rows[0].id
      await db.query(giveRoleSQL, [admin.email, colour])
    } finally {
      await db.end()
    }
    await permissionsSeen(page, ['personnel.portrait.colorize'])

    // Settings → AI: the key is checked with OpenAI, then shown only by its end; colouring on, low quality, a budget.
    await page.goto('/admin/settings')
    const ai = page.getByRole('region', { name: 'AI colour photos' })
    await expect(ai).toContainText('No OpenAI key saved')
    await ai.getByLabel('OpenAI API key').fill('sk-e2e-not-the-key-000000')
    await ai.getByRole('button', { name: 'Save key' }).click()
    await expect(ai).toContainText('OpenAI refused this key')
    await ai.getByLabel('OpenAI API key').fill(key)
    await ai.getByRole('button', { name: 'Save key' }).click()
    await expect(ai).toContainText('Saved. The key works.')
    await expect(ai).toContainText('An OpenAI key ending 4f2a is saved')
    await expect(ai.getByLabel('Replace the key')).toHaveValue('')
    await ai.getByRole('checkbox', { name: /Make Colour Photo \(AI\) is on/ }).check()
    await ai.getByLabel('Quality').selectOption('low')
    await ai.getByLabel('Monthly budget (US$)').fill('5')
    await ai.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(ai).toContainText('Spent this month: US$0.00 of US$5.00.')

    // Import Documents: a new employee's passport; on the portrait, Make Colour Photo waits for the consent.
    const specimen = (name: string) => join(repoRoot, 'web/e2e/fixtures/documents', name)
    await page.goto(`${appsURL}/docs-import/`)
    await page.getByRole('button', { name: 'New Employee from Document' }).click()
    await page.getByLabel('Choose Photo').setInputFiles(specimen('passport-de.jpg'))
    await expect(page.getByText(/^Code lines found\./)).toBeVisible({ timeout: 90_000 })
    await page.getByRole('button', { name: 'Review' }).click()
    await page.getByLabel('Surname').fill('Müller')
    await page.getByLabel('Given names').fill('Jürgen')
    const compared = page.getByRole('checkbox', { name: /I have compared the code lines/ })
    if (await compared.isVisible()) await compared.check()
    await page.getByRole('button', { name: 'Next: Portrait' }).click()
    const colour = page.getByRole('region', { name: 'Colour photo (AI)' })
    await expect(colour.getByRole('button', { name: 'Make Colour Photo (AI)' })).toBeDisabled()
    await colour.getByRole('radio', { name: 'Verbally, here and now' }).check()
    await colour.getByRole('button', { name: 'Make Colour Photo (AI)' }).click()
    // Before and after, side by side, the colour labelled AI-made.
    await expect(colour.getByRole('img', { name: 'The grey portrait from the document' })).toBeVisible()
    await expect(colour.getByRole('img', { name: 'The AI-coloured photo' })).toBeVisible()
    await expect(colour.getByText('AI-coloured', { exact: true })).toBeVisible()
    // OpenAI got the portrait and the fixed prompt, never the person's name.
    expect(edits).toHaveLength(1)
    expect(edits[0]).toContain('Colourise this black-and-white portrait')
    expect(edits[0]).not.toMatch(/MUELLER|Müller|JUERGEN|Jürgen/)
    await colour.getByRole('button', { name: 'Use' }).click()
    await expect(colour).toContainText('marked AI-coloured. Consent: verbal.')
    await page.getByRole('button', { name: 'Save Document' }).click()
    await expect(page.getByRole('heading', { name: 'Document saved' })).toBeVisible()

    // The staff app: the photo says it is AI-coloured, and is never the ID badge's.
    await page.goto('/people')
    await page.getByRole('row', { name: /Jürgen Müller/ }).click()
    await openSection(/^Photos/)
    await expect(page.getByRole('img', { name: 'AI-coloured photo of Jürgen Müller' })).toBeVisible()
    await expect(page.getByText('AI-coloured', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'ID badge' })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Profile' })).toHaveAttribute('aria-pressed', 'true')

    // Usage → AI Usage: the call, by whom, its tokens and its cost by the prices in Settings
    // (50 × $5 + 1000 × $8 + 4160 × $30 a million tokens = $0.13305).
    await page.goto('/admin/usage')
    const usage = page.getByRole('region', { name: 'AI Usage' })
    await expect(usage).toContainText('3% of the US$5.00 budget')
    const call = usage.getByRole('row', { name: /Colour photo/ })
    await expect(call).toContainText(admin.name)
    await expect(call).toContainText('5,210')
    await expect(call).toContainText('US$0.133')
  } finally {
    await new Promise((resolve) => openAI.close(resolve))
  }
})

test('Import Documents, Scan Document: photos straightened in perspective, kept as an archive, downloaded, removed, and handed to Import', async () => {
  test.skip(!runsApp('docs-import'), 'Import Documents is not started (E2E_APPS)')
  // Each photo is turned, its corners found and flattened, then read again: several seconds each.
  test.setTimeout(300_000)
  const specimen = (name: string) => join(repoRoot, 'web/e2e/fixtures/documents', name)
  await page.goto(`${appsURL}/docs-import/scan`)
  await expect(page.getByRole('heading', { name: 'Scan Document' })).toBeVisible()
  // The same passport twice: flat, and photographed sideways at a slant on a patterned table (fixtures/documents/make.ts).
  await page.getByLabel('Choose Photos', { exact: true }).setInputFiles([specimen('passport-lt.jpg'), specimen('passport-lt-slanted.jpg')])
  const pages = page.getByRole('region', { name: 'Pages' }).getByRole('listitem')
  await expect(pages).toHaveCount(2)
  await expect(page.getByText('Code lines read', { exact: true })).toHaveCount(2, { timeout: 240_000 })
  // The perspective transform and the corner finding ran in their worker (behind Caddy, under the device policy).
  expect(page.workers().map((w) => w.url())).toContainEqual(expect.stringMatching(/perspective\.worker/))
  // The names and number read name the archive.
  const details = page.getByRole('region', { name: 'Document' })
  await expect(details.getByLabel('Surname')).toHaveValue('Pavyzdys')
  await expect(details.getByLabel('Given names')).toHaveValue('Jonas')
  await expect(details.getByLabel('Document number')).toHaveValue('91234567')
  await expect(details).toContainText('Pavyzdys_Jonas_passport.zip')
  // The slanted photo became an upright page of the passport's shape (125 × 88 mm).
  const slanted = page.getByRole('img', { name: 'Page 2, flattened' })
  const ratio = await slanted.evaluate((img: HTMLImageElement) => img.naturalWidth / img.naturalHeight)
  expect(Math.abs(ratio / (125 / 88) - 1)).toBeLessThan(0.02)

  // Adjust Corners: a corner moved with the keyboard, and the page made again from it.
  const before = await slanted.getAttribute('src')
  await pages.nth(1).getByRole('button', { name: 'Adjust Corners' }).click()
  const sheet = page.getByRole('dialog', { name: 'Adjust Corners' })
  await expect(sheet.getByRole('img', { name: 'The photo, turned' })).toBeVisible()
  await sheet.getByRole('button', { name: 'Top left corner' }).focus()
  await page.keyboard.press('ArrowLeft')
  await sheet.getByRole('button', { name: 'Done' }).click()
  await expect(sheet).toBeHidden()
  await expect.poll(() => slanted.getAttribute('src'), { timeout: 120_000 }).not.toBe(before)
  await expect(page.getByText('Code lines read', { exact: true })).toHaveCount(2, { timeout: 120_000 })

  // Download Archive: kept on the server, then downloaded under its name, the 2 pages inside.
  const downloading = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download Archive' }).click()
  const download = await downloading
  expect(download.suggestedFilename()).toBe('Pavyzdys_Jonas_passport.zip')
  const zip = await readFile((await download.path())!)
  const names = [...zip.toString('latin1').matchAll(/PK\x03\x04[\s\S]{26}(page-\d\d\.jpg)/g)].map((m) => m[1])
  expect(names).toEqual(['page-01.jpg', 'page-02.jpg'])
  await expect(page.getByText('The archive is kept for you in Recent scans')).toBeVisible()
  // Recent scans: the maker's own, with its pages and when it goes; Remove asks first.
  const recent = page.getByRole('region', { name: 'Recent scans' })
  const row = recent.getByRole('listitem').filter({ hasText: 'Pavyzdys_Jonas_passport.zip' })
  await expect(row).toContainText('2 pages')
  await expect(row).toContainText(/Deleted in \d days|Deleted within a day/)
  await row.getByRole('button', { name: 'Remove' }).click()
  await expect(row).toContainText('Remove this archive from the server?')
  await row.getByRole('button', { name: 'Remove' }).click()
  await expect(recent.getByText('No archives kept.')).toBeVisible()

  // Save to Personnel: the pages go to Import, which starts at Person with the passport's page placed and read.
  await page.getByRole('button', { name: 'Save to Personnel' }).click()
  await expect(page.getByRole('heading', { name: 'Whose document is it?' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Import to Personnel' })).toHaveAttribute('aria-current', 'page')
  await page.getByRole('button', { name: 'New Employee from Document' }).click()
  await expect(page.getByText('Code lines found. Read twice, the same both times.')).toBeVisible()
  // This passport is on file already (the first Import Documents step): back to Person, nothing saved.
  await page.getByRole('button', { name: 'Change' }).click()
  await expect(page.getByRole('heading', { name: 'Whose document is it?' })).toBeVisible()
})

test('Scan Documents: read first, the printed names offered, then the person found; updated, merged or added; a scan its MRZ did not read, typed and deleted', async () => {
  test.skip(!runsApp('docs-scan'), 'Scan Documents is not started (E2E_APPS)')
  // Every photo is turned, flattened and read twice in the browser: several seconds each.
  test.setTimeout(420_000)
  const specimen = (name: string) => join(repoRoot, 'web/e2e/fixtures/documents', name)
  const db = new pg.Client({ connectionString: dbDSN })
  await db.connect()
  try {
    // Personnel Documents (role.PersonnelID), and the employees a document may belong to: one alike, two of one person.
    await db.query(giveRoleSQL, [admin.email, 'a0e1d000-0000-4000-8000-000000000006'])
    for (const [first, last, code] of [
      ['Migle Ona', 'Zukauskaite-Bandomoji', 'DS-1'],
      ['Petras', 'Bandomasis', 'DS-2'],
      ['Petras', 'Bandomasys', null],
    ]) {
      await db.query(
        `INSERT INTO employees (id, first_name, last_name, code, notes, created_at, updated_at, created_by_user_id, updated_by_user_id)
         SELECT gen_random_uuid(), $2, $3, $4, '', now(), now(), id, id FROM identity.users WHERE email = $1`,
        [admin.email, first, last, code],
      )
    }
  } finally {
    await db.end()
  }
  await permissionsSeen(page, ['personnel.document.write'])
  await page.goto(`${appsURL}/docs-scan/`)
  // Signed in by the steps before; run alone (-g), the hand-over sends it to sign in on the staff origin first.
  if (await page.getByRole('heading', { name: 'Sign in' }).isVisible({ timeout: 5_000 }).catch(() => false)) {
    await page.getByLabel('Email').fill(admin.email)
    await page.getByLabel(/^Password/).fill(admin.password)
    await signInWith(page, admin.email)
    await page.goto(`${appsURL}/docs-scan/`)
  }
  await expect(page.getByRole('heading', { name: 'Scans', level: 1 })).toBeVisible()

  /** Scan Document, then photos chosen (headless Chromium has no camera): the pages made, kept, opened. */
  const scan = async (...files: string[]) => {
    await page.getByRole('button', { name: 'Scan Document' }).click()
    const camera = page.getByRole('dialog', { name: 'Camera' })
    await expect(camera).toBeVisible()
    if (files.some((f) => f.startsWith('passport'))) await camera.getByRole('button', { name: 'Passport' }).click()
    await camera.locator('input[type=file]').setInputFiles(files.map(specimen))
    await expect(page.getByRole('button', { name: 'Find Employee' })).toBeVisible({ timeout: 150_000 })
  }
  const checkNames = async (surname: string, given: string) => {
    await page.getByLabel('Surname').fill(surname)
    await page.getByLabel('Given names').fill(given)
    await page.getByRole('checkbox', { name: 'I have compared the names with the document.' }).check()
  }

  // A: an ID card, one employee alike. The MRZ has no accents: Find Employee waits for the names to be compared.
  await scan('id-lt-misread-front.jpg', 'id-lt-misread-back.jpg')
  await expect(page.getByText('MRZ read and checked')).toBeVisible()
  // Then the printed text, in the background (DS-14): the names as printed (the hyphen is the print's; the MRZ has
  // a space), beside the picture of their line, offered, not taken: Find Employee still waits for the tick.
  await expect(page.getByRole('img', { name: 'The names as printed on the document' })).toBeVisible({ timeout: 90_000 })
  await expect(page.getByLabel('Surname')).toHaveValue(/^[ŽZ]ukauskait[ėe]-Bandomoji$/)
  await expect(page.getByText('MRZ agrees · check the letters').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Find Employee' })).toBeDisabled()
  await checkNames('Žukauskaitė-Bandomoji', 'Miglė Ona')
  // On a phone the details fit: nothing scrolls sideways.
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.setViewportSize(desktop)
  await page.getByRole('button', { name: 'Find Employee' }).click()
  await expect(page.getByRole('heading', { name: 'This person may already be an employee' })).toBeVisible()
  const migle = page.getByRole('article', { name: 'Migle Ona Zukauskaite-Bandomoji' })
  await expect(migle).toContainText('Same name')
  await migle.getByRole('button', { name: 'Use This Employee' }).click()
  await expect(page.getByRole('heading', { name: 'Update Employee' })).toBeVisible()
  // D5: what the record lacks, and the name that differs only by accents, start ticked.
  await expect(page.getByRole('checkbox', { name: /Name · Accents added/ })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: /Birth date · Not on file/ })).toBeChecked()
  await page.getByRole('button', { name: 'Save Document and Update' }).click()
  await expect(page.getByRole('heading', { name: 'Saved' })).toBeVisible({ timeout: 30_000 })
  await expect(page.getByText('ID card saved to Miglė Ona Žukauskaitė-Bandomoji’s personnel file.')).toBeVisible()
  await expect(page.getByText(/Updated: Name, Birth date/)).toBeVisible()
  await page.getByRole('button', { name: 'Back to Scans' }).click()
  await expect(page.getByRole('button', { name: /Zukauskaite.* · ID card · Saved/ })).toBeVisible()

  // B: a passport, two records of one person: merged first, then the kept one updated.
  await scan('passport-lookalike.jpg')
  await checkNames('Bandomasis', 'Petras')
  await page.getByRole('button', { name: 'Find Employee' }).click()
  const pair = page.getByRole('group', { name: /^Petras Bandomas[iy]s and Petras Bandomas[iy]s may be one person$/ })
  await expect(pair).toBeVisible()
  await pair.getByRole('button', { name: 'Merge Employees…' }).click()
  await expect(page.getByRole('heading', { name: 'Merge Employees' })).toBeVisible()
  await page.getByRole('button', { name: 'Merge Employees', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Merge Employees', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Update Employee' })).toBeVisible()
  await expect(page.getByText(/^Merged: /)).toBeVisible()
  await page.getByRole('button', { name: /^Save Document/ }).click()
  await expect(page.getByRole('heading', { name: 'Saved' })).toBeVisible({ timeout: 30_000 })
  await expect(page.getByText('Merged', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Back to Scans' }).click()

  // C: a passport nobody on file is like: a new employee made from it.
  await scan('passport-expired.jpg')
  await checkNames('Eriksson', 'Anna Maria')
  await page.getByRole('button', { name: 'Find Employee' }).click()
  await expect(page.getByRole('heading', { name: 'No employee is like this person' })).toBeVisible()
  await page.getByRole('button', { name: 'Add as New Employee' }).click()
  await expect(page.getByLabel('Last name')).toHaveValue('Eriksson')
  await page.getByRole('button', { name: 'Add Employee and Save Document' }).click()
  await expect(page.getByText('New employee added')).toBeVisible({ timeout: 30_000 })
  await page.getByRole('button', { name: 'Back to Scans' }).click()

  // D: a card's front alone, no MRZ: kept unread, the MRZ typed, read in its place; then deleted.
  await page.getByRole('button', { name: 'Scan Document' }).click()
  await page.getByRole('dialog', { name: 'Camera' }).locator('input[type=file]').setInputFiles(specimen('id-lt-front.jpg'))
  await expect(page.getByText('The MRZ could not be read')).toBeVisible({ timeout: 150_000 })
  await expect(page.getByRole('button', { name: 'Find Employee' })).toBeDisabled()
  await page.getByRole('textbox', { name: 'MRZ' }).fill(mrzOf(specimenDocuments.find((d) => d.id === 'id-wrong-digit')!).join('\n'))
  await page.getByRole('button', { name: 'Read These Lines' }).click()
  // Its true lines read: the specimen printed a wrong digit, these do not.
  await expect(page.getByText('MRZ read and checked')).toBeVisible({ timeout: 30_000 })
  await page.getByRole('button', { name: 'Delete Scan' }).first().click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete Scan' }).click()
  await expect(page.getByRole('heading', { name: 'Scans', level: 1 })).toBeVisible()
  await expect(page.getByText('3 scans · 0 not saved yet')).toBeVisible()
})

test('Document Vault: Personnel Documents alone lists the ID documents, never their numbers, and opens each on its holder’s page', async ({ browser }) => {
  test.skip(!runsApp('docs-scan'), 'Scan Documents is not started (E2E_APPS): it saves the passport listed here')
  // A user holding Personnel Documents alone (ADR 0010, A16-4): made as the test admin is, then the role set in the database.
  const clerk = { name: 'Vida Vault', email: 'vida@example.com', password: 'vida-password-1' }
  execFileSync('go', ['run', './cmd/api', '-seed-admin'], {
    cwd: repoRoot,
    env: { ...apiEnv(), API_SEED_USER_EMAIL: clerk.email, API_SEED_USER_PASSWORD: clerk.password, API_SEED_USER_NAME: clerk.name },
    stdio: 'ignore',
  })
  const db = new pg.Client({ connectionString: dbDSN })
  await db.connect()
  try {
    await db.query(takeRoleSQL, [clerk.email, null])
    await db.query(giveRoleSQL, [clerk.email, 'a0e1d000-0000-4000-8000-000000000006'])
  } finally {
    await db.end()
  }
  const context = await browser.newContext({ baseURL: webURL })
  try {
    const tab = await context.newPage()
    await tab.goto('/vault')
    await tab.getByLabel('Email').fill(clerk.email)
    await tab.getByLabel(/^Password/).fill(clerk.password)
    await signInWith(tab, clerk.email)
    await expect(tab.getByRole('heading', { name: 'Document Vault', level: 1 })).toBeVisible()
    // Scan Documents' case C saved Anna Maria Eriksson's expired passport: listed by its type and state, not its number.
    await tab.getByRole('searchbox').fill('eriksson')
    const row = tab.getByRole('row', { name: /Passport · UTO/ }).filter({ hasText: 'Anna Maria Eriksson' })
    await expect(row).toBeVisible()
    // The search narrowed the list to her (it waits a moment after typing).
    await expect(tab.getByRole('row', { name: /Passport · UTO/ })).toHaveCount(1)
    const passport = specimenDocuments.find((d) => d.id === 'passport-expired')!
    await expect(tab.locator('body')).not.toContainText(passport.documentNumber)
    // Upload Document… is not offered: no one adds an ID document here.
    await expect(tab.getByRole('button', { name: /^Upload Document/ })).toHaveCount(0)
    // It opens on the holder's page, on Person, at the Identity section.
    await row.getByRole('link', { name: 'Passport' }).click()
    await expect(tab).toHaveURL(/\/people\/[0-9a-f-]{36}\/page\?tab=person#identity$/)
    await expect(tab.getByRole('tab', { name: /^Person/ })).toHaveAttribute('aria-selected', 'true')
    await expect(tab.locator('#identity')).toBeVisible()
  } finally {
    await context.close()
  }
})

test('Scan SIMs, published: a new version on Beta, chosen in App Launcher by a tester; Make Stable promotes and rolls back', async () => {
  test.skip(!runsApp('sim-scan'), 'Scan SIMs is not published (E2E_APPS)')
  // A second build, as make prod-publish publishes one: no channel points at it yet.
  expect(publishBuild('sim-scan', '2027.01.02-e2e')).toContain('published sim-scan 2027.01.02-e2e (device')
  await page.goto('/admin/apps/sim-scan')
  const pane = page.getByRole('article', { name: 'Scan SIMs' })
  await openSection(/^Versions and channels/)
  await expect(pane.getByRole('row', { name: /2027\.01\.02-e2e/ })).toBeVisible()
  await expect(pane.getByRole('row', { name: /2027\.01\.01-e2e/ })).toContainText('Stable')

  // Beta: the new version for testers to try beside Stable. Beta and Preview are for testers
  // (Testers, launcher.app.preview), so the administrator is one for this step: set up in the database,
  // seen at the next load (permissionsSeen).
  const asTester = async (on: boolean) => {
    const db = new pg.Client({ connectionString: dbDSN })
    await db.connect()
    try {
      const testers = 'a0e1d000-0000-4000-8000-000000000005' // role.TestersID
      await db.query(on ? giveRoleSQL : takeRoleSQL, [admin.email, testers])
    } finally {
      await db.end()
    }
    await permissionsSeen(page, ['launcher.app.preview'], on)
  }
  await asTester(true)
  await pane.getByRole('button', { name: 'More actions for 2027.01.02-e2e' }).click()
  await page.getByRole('menuitem', { name: 'Make Beta' }).click()
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(pane.getByRole('status').filter({ hasText: 'now opens' })).toHaveText('Beta now opens 2027.01.02-e2e.')
  await expect(pane.getByRole('listitem').filter({ hasText: /^Beta/ })).toContainText('Testers')

  // App Launcher: Versions offers Stable, Beta and Preview; the choice is kept and the tile opens it.
  await page.goto('/apps/')
  await page.getByRole('button', { name: 'More about Scan SIMs' }).click()
  const about = page.getByRole('dialog', { name: 'Scan SIMs' })
  await about.getByRole('button', { name: 'Versions' }).click()
  await about.getByRole('radio', { name: /^Beta/ }).check()
  await about.getByRole('button', { name: 'Close' }).click()
  await page.reload()
  const tile = page.getByRole('main').getByRole('link', { name: /^Scan SIMs/ }).last()
  await expect(tile).toHaveAttribute('href', `${appsURL}/sim-scan/~beta/`)
  await tile.click()
  await expect(page).toHaveURL(`${appsURL}/sim-scan/~beta/`)
  await expect(page.getByRole('heading', { name: 'Scan SIMs' })).toBeVisible()
  await expect(page.getByRole('note').filter({ hasText: 'You are using Beta' })).toContainText('2027.01.02-e2e')
  // The app's own address, from another app or a bookmark, opens the chosen channel on the same screen.
  await page.goto(`${appsURL}/sim-scan/find`)
  await expect(page).toHaveURL(`${appsURL}/sim-scan/~beta/find`)
  // Back to Stable on purpose (~stable), on the same screen: no stripe, not sent on.
  await page.getByRole('link', { name: 'Back to Stable' }).click()
  await expect(page).toHaveURL(`${appsURL}/sim-scan/~stable/find`)
  await expect(page.getByRole('heading', { name: 'Show PIN and PUK' })).toBeVisible()
  await expect(page.getByText('You are using')).toHaveCount(0)
  await asTester(false)
  // No longer a tester: Beta's address sends them to Stable, with no stripe (the page is public; their view decides).
  await page.goto(`${appsURL}/sim-scan/~beta/find`)
  await expect(page).toHaveURL(`${appsURL}/sim-scan/~stable/find`)
  await expect(page.getByRole('heading', { name: 'Show PIN and PUK' })).toBeVisible()
  await expect(page.getByText('You are using')).toHaveCount(0)
  await page.goto('/apps/')
  await expect(page.getByRole('main').getByRole('link', { name: /^Scan SIMs/ }).last()).toHaveAttribute('href', `${appsURL}/sim-scan/`)

  // Make Stable promotes the new version for everyone; Make Stable on the first rolls it back.
  const stableOpens = async () => /name="app-version" content="([^"]+)"/.exec(await (await page.request.get(`${appsURL}/sim-scan/`)).text())?.[1]
  await page.goto('/admin/apps/sim-scan')
  await openSection(/^Versions and channels/)
  for (const version of ['2027.01.02-e2e', '2027.01.01-e2e']) {
    await pane.getByRole('button', { name: `More actions for ${version}` }).click()
    await page.getByRole('menuitem', { name: 'Make Stable' }).click()
    // The menu closes before the next one opens (two menus' items would both match).
    await expect(page.getByRole('menu')).toHaveCount(0)
    await expect(pane.getByRole('status').filter({ hasText: 'now opens' })).toHaveText(`Stable now opens ${version}.`)
    expect(await stableOpens()).toBe(version)
  }
  await openSection(/^Changes/)
  await expect(pane.getByText('Channel moved').first()).toBeVisible()
  // Its address on the staff origin, from before A15-3c, goes on to the apps origin.
  if (caddyMode) {
    const old = await page.request.get('/apps/sim-scan/find?x=1', { maxRedirects: 0 })
    expect(old.status()).toBe(302)
    expect(old.headers()['location']).toBe(`${appsURL}/sim-scan/find?x=1`)
  }
})

test('Second factor on the screens: Users says who has one or still needs one, an administrator resets one, Roles and Account say so', async ({ browser }) => {
  // Two sign-ins elsewhere, each setting up an authenticator app, and three screens.
  test.setTimeout(120_000)
  const pia = { name: 'Pia Personnel', email: 'pia@example.com', password: 'pia-password-1' }
  // The step before leaves the page in a published app, which has no Main navigation.
  await page.goto(webURL + '/admin/')
  await openTab('Users')
  // A new holder of Personnel Documents: their roles need a second factor, not set up yet.
  await page.getByRole('button', { name: 'Add User' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(pia.name)
  await dialog.getByLabel('Email').fill(pia.email)
  await dialog.getByRole('checkbox', { name: /^Personnel Documents/ }).check()
  await dialog.getByRole('textbox', { name: /^Password/ }).fill(pia.password)
  await dialog.getByLabel('Confirm password').fill(pia.password)
  await dialog.getByRole('button', { name: 'Add User' }).click()
  const row = page.getByRole('row', { name: new RegExp(pia.name) })
  await expect(row).toContainText('Not set up yet')
  await expect(page.getByRole('row', { name: new RegExp(admin.name) })).toContainText('Second factor')

  // Pia signs in elsewhere, setting up her authenticator app; the list says so.
  let other = await signInElsewhere(browser, pia.email, pia.password)
  await expect(other.getByRole('heading', { name: 'Sign in' })).toBeHidden()
  await page.reload()
  await expect(row).toContainText('Second factor')
  await expect(row).not.toContainText('Not set up yet')

  // Her phone is lost: Reset authenticator… under ⋯, asked first, signs her out everywhere.
  let asked = ''
  page.once('dialog', (d) => {
    asked = d.message()
    void d.accept()
  })
  await row.getByRole('button', { name: `More actions for ${pia.name}` }).click()
  await page.getByRole('menuitem', { name: 'Reset authenticator…' }).click()
  await expect(page.getByText(`${pia.name}’s authenticator was reset. They set up a new one at their next sign-in.`)).toBeVisible()
  expect(asked).toContain(`Reset ${pia.name}’s authenticator?`)
  await expect(row).toContainText('Not set up yet')
  await other.reload()
  await expect(other.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await other.context().close()
  // Her next sign-in sets up a new one (signInWith meets the setup step again).
  other = await signInElsewhere(browser, pia.email, pia.password)
  await expect(other.getByRole('heading', { name: 'Sign in' })).toBeHidden()
  await other.context().close()
  // One's own is never offered.
  await page.getByRole('row', { name: new RegExp(admin.name) }).getByRole('button', { name: `More actions for ${admin.name}` }).click()
  await expect(page.getByRole('menuitem', { name: 'Reset password…' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Reset authenticator…' })).toHaveCount(0)
  await page.getByRole('menu').press('Escape')
  await expect(page.getByRole('menu')).toBeHidden()

  // Roles says whose holders are asked for a code.
  await openTab('Roles & permissions')
  await expect(page.getByRole('row', { name: /^Administrator/ })).toContainText('Second factor')
  await expect(page.getByRole('row', { name: /^Personnel Documents/ })).toContainText('Second factor')
  await expect(page.getByRole('row', { name: /^Manager/ })).not.toContainText('Second factor')

  // The Administrator's Account says it is on, and how many recovery codes are left.
  await page.goto(webURL + '/account')
  const card = page.getByText('On: you sign in with your authenticator app’s code after the password.')
  await expect(card).toBeVisible()
  await expect(page.getByText(/^\d+ recovery codes? left\.$/)).toBeVisible()
})

test('offline: a page that cannot be loaded shows the offline screen, which opens it again once back online', async ({ browser }) => {
  test.skip(!caddyMode, "the offline screen's service worker is a production build's (E2E_WEB_SERVER=caddy)")
  const context = await browser.newContext({ baseURL: webURL, serviceWorkers: 'allow' })
  context.on('console', (msg) => {
    if (/Content Security Policy/i.test(msg.text())) cspViolations.push(`${msg.location().url}: ${msg.text()}`)
  })
  const tab = await context.newPage()
  await tab.goto('/')
  await expect(tab.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  // Registered once the page has loaded, it keeps the offline screen alone.
  const cached = await tab.evaluate(async () => {
    await navigator.serviceWorker.ready
    const names = (await caches.keys()).filter((k) => k.startsWith('ppe-offline-'))
    return Promise.all(names.map(async (n) => (await (await caches.open(n)).keys()).map((r) => new URL(r.url).pathname).sort()))
  })
  expect(cached).toEqual([['/favicon.svg', '/offline.css', '/offline.html', '/offline.js']])

  await context.setOffline(true)
  await tab.goto('/orders')
  await expect(tab.getByRole('heading', { name: 'The server cannot be reached' })).toBeVisible()
  await expect(tab).toHaveURL(/\/orders$/)
  // Its own files come from the worker too (Caddy sends them no-cache): styled, a 44px button, and its emblem.
  await expect(tab.getByRole('button', { name: 'Retry' })).toHaveCSS('min-height', '44px')
  await expect(tab.locator('main img')).toHaveJSProperty('complete', true)
  expect(await tab.locator('main img').evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  // Back online, it loads the page it stood in for by itself (Retry does the same).
  await context.setOffline(false)
  await expect(tab.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await context.close()
})

test('no screen broke the Content-Security-Policy', async () => {
  // Behind Caddy (E2E_WEB_SERVER=caddy, as in CI) every step above ran under the policy.
  if (process.env['E2E_WEB_SERVER'] === 'caddy') {
    for (const path of ['/', '/admin/', '/admin/users', '/apps/']) {
      const res = await page.request.get(path)
      expect(res.status(), path).toBe(200)
      const policies = res.headersArray().filter((h) => h.name.toLowerCase() === 'content-security-policy')
      expect(policies, path).toHaveLength(1)
      expect(policies[0]!.value, path).toContain("default-src 'self'")
      // Only a published app on the apps origin may compile WebAssembly (ADR 0005).
      expect(policies[0]!.value, path).not.toContain("'wasm-unsafe-eval'")
    }
  }
  // Scan SIMs' page and files on the apps origin (the API's, in both modes; Caddy adds none), each with the
  // device profile's policy, and one policy each: the camera for its own origin, no framing, the API to call.
  if (runsApp('sim-scan')) {
    const worker = `${appsURL}/files/sim-scan/2027.01.01-e2e/readers/worker.min.js`
    for (const url of [`${appsURL}/sim-scan/`, `${appsURL}/sim-scan/find`, worker]) {
      const res = await page.request.get(url)
      expect(res.status(), url).toBe(200)
      const policies = res.headersArray().filter((h) => h.name.toLowerCase() === 'content-security-policy')
      expect(policies, url).toHaveLength(1)
      expect(policies[0]!.value, url).toContain("'wasm-unsafe-eval'")
      expect(policies[0]!.value, url).toContain("frame-ancestors 'none'")
      expect(policies[0]!.value, url).toContain(`connect-src 'self' ${webURL}`)
      expect(res.headers()['permissions-policy'], url).toContain('camera=(self)')
    }
  }
  expect(cspViolations).toEqual([])
})
