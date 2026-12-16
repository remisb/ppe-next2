import type { OrderStatus, Permission } from '@ppe/api-client'
import { type Router, linkWith, useAddressRouter } from '@ppe/app-shell'
import { adminHref, basePath } from '@ppe/routing'
import type { MouseEvent } from 'react'
import { type EmployeeTab, isEmployeeTab } from './employee-page'
import type { ItemStatus } from './records'
import { seesVault } from './vault'

export type Route =
  /** The root: the signed-in user's start screen (see startRoute). */
  | { name: 'home' }
  /** The administrator's dashboard. */
  | { name: 'dashboard' }
  /** The manager's dashboard. */
  | { name: 'managerDashboard' }
  /** The employee role's dashboard: the user's own orders and what to order next. */
  | { name: 'employeeDashboard' }
  /** Create Order; prefill starts it for an employee with these items (a reorder from a dashboard). */
  | { name: 'createOrder'; prefill?: Prefill }
  /**
   * History; order opens one order beside the list, or on its own on a narrow
   * screen; status opens it on that tab (a dashboard's Awaiting confirmation tile).
   */
  | { name: 'history'; order?: string; status?: OrderStatus }
  /** Employees; missing opens it filtered to those missing a size (a dashboard's Missing sizes tile). */
  | { name: 'employees'; missing?: boolean }
  /** One employee beside the Employees list (or instead of it on a narrow screen): details, sizes and the items issued to them. */
  | { name: 'employee'; id: string }
  /**
   * The employee's page: the same record the width of the screen, opened from
   * anywhere but the Employees list. from names where the link was (an order's
   * record number), which its way back says; kept with the history entry, not
   * in the address (cameFrom). tab opens it on a tab (WARE-65), Overview when
   * none; section 'identity' on Person at Identity (#identity); edit 'sizes'
   * on Workwear with Sizes in their fields (the Employee Dashboard's Add sizes).
   */
  | { name: 'employeePage'; id: string; from?: string; tab?: EmployeeTab; section?: 'identity'; edit?: 'sizes' }
  /**
   * Company Assets' two screens: the SIM card register and the Equipment
   * one; tile opens it on a tile (a dashboard's Company Assets card). asset
   * opens one SIM or item beside its register, or on its own on a narrow
   * screen, as Orders opens an order.
   */
  | { name: 'simCards'; tile?: AssetTile; asset?: string }
  | { name: 'equipment'; tile?: AssetTile; asset?: string }
  /** One asset: where it is, who holds it, its assignments and Changes, and its actions. */
  | { name: 'asset'; id: string }
  /**
   * An assignment form to print: a stored one (assignment), or, while Give SIM
   * Card is open, the form it would store (draft); print opens the print dialog once loaded.
   */
  | { name: 'assetForm'; id: string; assignment?: string; draft?: FormDraft; print?: boolean }
  /**
   * Item Catalogue; item opens one item (its values, price history, orders,
   * item sets and Changes) beside the list, or on its own on a narrow screen,
   * as Orders opens an order.
   */
  | { name: 'catalogue'; item?: string; status?: ItemStatus }
  | { name: 'itemSets' }
  /**
   * Document Vault (ADR 0008); document opens one document beside the list,
   * or on its own on a narrow screen, as Orders opens an order.
   */
  | { name: 'vault'; document?: string }
  /**
   * A screen in Administration, at path there (a link or G then U): the app
   * sends the browser on to it.
   */
  | { name: 'administration'; path: string }
  /** Replacements due: every item due for replacement, reached from a dashboard's tile. */
  | { name: 'replacements' }
  | { name: 'account' }
  /** The user guide, for the user's roles; /help#<section> opens it at a section. */
  | { name: 'help' }
  /** View Record; print opens the browser's print dialog once loaded (Print Record). */
  | { name: 'record'; id: string; print?: boolean }
  /** The employee's public confirmation page; the token is its only credential. */
  | { name: 'confirm'; token: string }
  /** Shared Links (WARE-51): the user's own open links, each to revoke. */
  | { name: 'sharedLinks' }
  /** A shared link's public page; the token is its only credential. */
  | { name: 'shared'; token: string }

/** A Company Assets tile the register can open on, besides Total. */
export type AssetTile = 'inOffice' | 'withEmployees' | 'notReturned'
const assetTiles: Record<AssetTile, string> = { inOffice: 'in-office', withEmployees: 'with-employees', notReturned: 'not-returned' }

/** The form Give would store: its employee, date, and the plan or value the card lacks. */
export interface FormDraft {
  employeeId: string
  givenDate: string
  plan?: string
  valueCents?: number
}

/**
 * Items to start an order with: a reorder (for the employee, each at the
 * quantity given last time) or an item set's items (Use in new order, for
 * whoever the order is for).
 */
export interface Prefill {
  employeeId?: string
  items: { id: string; quantity: number }[]
}

const fixed = {
  home: '/',
  dashboard: '/dashboard',
  managerDashboard: '/manager',
  employeeDashboard: '/my-orders',
  createOrder: '/orders/new',
  history: '/orders',
  employees: '/people',
  simCards: '/assets/sim-cards',
  equipment: '/assets/equipment',
  catalogue: '/catalogue',
  itemSets: '/item-sets',
  vault: '/vault',
  replacements: '/replacements',
  sharedLinks: '/shared-links',
  account: '/account',
  help: '/help',
} as const

/** Unknown paths (stale bookmarks) land on the start screen, as the root does. */
export function parsePath(pathname: string, search = ''): Route {
  // People was Employees (WARE-83): its old addresses, in links sent and bookmarks, open the same screens.
  const path = (pathname.replace(/\/+$/, '') || '/').replace(/^\/employees(?=\/|$)/, fixed.employees)
  const query = new URLSearchParams(search)
  if (path === fixed.createOrder) {
    const prefill = parsePrefill(query)
    return prefill ? { name: 'createOrder', prefill } : { name: 'createOrder' }
  }
  if (path === fixed.history) {
    const status = query.get('status')
    return status === 'ORDERED' || status === 'GIVEN' ? { name: 'history', status } : { name: 'history' }
  }
  if (path === fixed.simCards || path === fixed.equipment) {
    const tile = (Object.keys(assetTiles) as AssetTile[]).find((k) => assetTiles[k] === query.get('show'))
    return { name: path === fixed.equipment ? 'equipment' : 'simCards', ...(tile ? { tile } : {}) }
  }
  if (path === fixed.employees) return query.get('missing') === '1' ? { name: 'employees', missing: true } : { name: 'employees' }
  // The catalogue opens on a status tab from a link (the Manager Dashboard's readiness: Incomplete).
  if (path === fixed.catalogue) {
    const status = query.get('status')
    return status === 'active' || status === 'incomplete' || status === 'inactive' ? { name: 'catalogue', status } : { name: 'catalogue' }
  }
  for (const [name, p] of Object.entries(fixed)) {
    if (p === path) return { name } as Route
  }
  const order = /^\/orders\/([^/]+)$/.exec(path)
  if (order?.[1]) return { name: 'history', order: decodeURIComponent(order[1]) }
  const employee = /^\/people\/([^/]+)$/.exec(path)
  if (employee?.[1]) return { name: 'employee', id: decodeURIComponent(employee[1]) }
  const employeePage = /^\/people\/([^/]+)\/page$/.exec(path)
  if (employeePage?.[1]) {
    const tab = query.get('tab')
    return {
      name: 'employeePage',
      id: decodeURIComponent(employeePage[1]),
      ...(isEmployeeTab(tab) && tab !== 'overview' ? { tab } : {}),
      ...(query.get('edit') === 'sizes' ? { edit: 'sizes' as const } : {}),
    }
  }
  const document = /^\/vault\/([^/]+)$/.exec(path)
  if (document?.[1]) return { name: 'vault', document: decodeURIComponent(document[1]) }
  const item = /^\/catalogue\/([^/]+)$/.exec(path)
  if (item?.[1]) return { name: 'catalogue', item: decodeURIComponent(item[1]) }
  const opened = /^\/assets\/(sim-cards|equipment)\/([^/]+)$/.exec(path)
  if (opened?.[1] && opened[2]) {
    const tile = (Object.keys(assetTiles) as AssetTile[]).find((k) => assetTiles[k] === query.get('show'))
    return { name: opened[1] === 'equipment' ? 'equipment' : 'simCards', asset: decodeURIComponent(opened[2]), ...(tile ? { tile } : {}) }
  }
  const asset = /^\/assets\/([^/]+)$/.exec(path)
  if (asset?.[1]) return { name: 'asset', id: decodeURIComponent(asset[1]) }
  const storedForm = /^\/assets\/([^/]+)\/assignments\/([^/]+)\/form$/.exec(path)
  if (storedForm?.[1] && storedForm[2]) {
    return { name: 'assetForm', id: decodeURIComponent(storedForm[1]), assignment: decodeURIComponent(storedForm[2]), ...(query.has('print') ? { print: true } : {}) }
  }
  const draftForm = /^\/assets\/([^/]+)\/form$/.exec(path)
  if (draftForm?.[1]) {
    const draft = parseFormDraft(query)
    return { name: 'assetForm', id: decodeURIComponent(draftForm[1]), ...(draft ? { draft } : {}), ...(query.has('print') ? { print: true } : {}) }
  }
  const record = /^\/orders\/([^/]+)\/record$/.exec(path)
  if (record?.[1]) return { name: 'record', id: decodeURIComponent(record[1]) }
  const confirm = /^\/confirm\/([^/]+)$/.exec(path)
  if (confirm?.[1]) return { name: 'confirm', token: decodeURIComponent(confirm[1]) }
  const shared = /^\/shared\/([^/]+)$/.exec(path)
  if (shared?.[1]) return { name: 'shared', token: decodeURIComponent(shared[1]) }
  return { name: 'home' }
}

/** ?employee=<id>&date=YYYY-MM-DD[&plan=…][&value=<cents>]; anything missing or malformed is no draft. */
function parseFormDraft(q: URLSearchParams): FormDraft | undefined {
  const employeeId = q.get('employee')
  const givenDate = q.get('date')
  if (!employeeId || !givenDate || !/^\d{4}-\d{2}-\d{2}$/.test(givenDate)) return undefined
  const plan = q.get('plan')
  const value = q.get('value')
  const valueCents = value === null ? undefined : Number(value)
  if (valueCents !== undefined && (!Number.isInteger(valueCents) || valueCents < 0)) return undefined
  return { employeeId, givenDate, ...(plan ? { plan } : {}), ...(valueCents !== undefined ? { valueCents } : {}) }
}

/** ?employee=<id>&item=<id>:<quantity>&item=… (one of the two at least); anything malformed is no prefill. */
function parsePrefill(q: URLSearchParams): Prefill | undefined {
  const employeeId = q.get('employee')
  const items: Prefill['items'] = []
  for (const raw of q.getAll('item')) {
    const [id, qty] = raw.split(':')
    const quantity = Number(qty ?? '1')
    if (!id || !Number.isInteger(quantity) || quantity < 1) return undefined
    items.push({ id, quantity })
  }
  // No items is a new order for the employee (New order on their page);
  // no employee, items for whoever the order is for (an item set's Use in new order).
  if (!employeeId) return items.length > 0 ? { items } : undefined
  return { employeeId, items }
}

export function pathOf(route: Route): string {
  switch (route.name) {
    case 'createOrder': {
      if (!route.prefill) return fixed.createOrder
      const q = new URLSearchParams(route.prefill.employeeId ? { employee: route.prefill.employeeId } : {})
      for (const i of route.prefill.items) q.append('item', `${i.id}:${i.quantity}`)
      return `${fixed.createOrder}?${q}`
    }
    case 'history':
      if (route.order) return `${fixed.history}/${encodeURIComponent(route.order)}`
      return route.status ? `${fixed.history}?status=${route.status}` : fixed.history
    case 'employees':
      return route.missing ? `${fixed.employees}?missing=1` : fixed.employees
    case 'employee':
      return `${fixed.employees}/${encodeURIComponent(route.id)}`
    case 'employeePage': {
      const tab = employeePageTab(route)
      const q = new URLSearchParams()
      if (tab && tab !== 'overview') q.set('tab', tab)
      if (route.edit) q.set('edit', route.edit)
      const search = q.toString() ? `?${q}` : ''
      return `${fixed.employees}/${encodeURIComponent(route.id)}/page${search}${route.section ? `#${route.section}` : ''}`
    }
    case 'catalogue':
      if (route.item) return `${fixed.catalogue}/${encodeURIComponent(route.item)}`
      return route.status ? `${fixed.catalogue}?status=${route.status}` : fixed.catalogue
    case 'vault':
      return route.document ? `${fixed.vault}/${encodeURIComponent(route.document)}` : fixed.vault
    case 'simCards':
    case 'equipment': {
      const base = route.asset ? `${fixed[route.name]}/${encodeURIComponent(route.asset)}` : fixed[route.name]
      return route.tile ? `${base}?show=${assetTiles[route.tile]}` : base
    }
    case 'asset':
      return `/assets/${encodeURIComponent(route.id)}`
    case 'assetForm': {
      const base = `/assets/${encodeURIComponent(route.id)}`
      const q = new URLSearchParams()
      if (route.draft) {
        q.set('employee', route.draft.employeeId)
        q.set('date', route.draft.givenDate)
        if (route.draft.plan) q.set('plan', route.draft.plan)
        if (route.draft.valueCents !== undefined) q.set('value', String(route.draft.valueCents))
      }
      if (route.print) q.set('print', '1')
      const search = q.toString() ? `?${q}` : ''
      return route.assignment ? `${base}/assignments/${encodeURIComponent(route.assignment)}/form${search}` : `${base}/form${search}`
    }
    case 'record':
      return `/orders/${encodeURIComponent(route.id)}/record`
    case 'confirm':
      return `/confirm/${encodeURIComponent(route.token)}`
    case 'shared':
      return `/shared/${encodeURIComponent(route.token)}`
    case 'administration':
      return route.path
    default:
      return fixed[route.name]
  }
}

/** The tab an employeePage route opens: its own, else the one its section or edit is on (Identity on Person, Sizes on Workwear). */
export function employeePageTab(route: Extract<Route, { name: 'employeePage' }>): EmployeeTab | undefined {
  return route.tab ?? (route.section === 'identity' ? 'person' : route.edit === 'sizes' ? 'workwear' : undefined)
}

export type { NavigateOptions } from '@ppe/app-shell'
export { cameFrom, canGoBack, kept } from '@ppe/app-shell'

/** Where a link was followed from, kept with its history entry: the employee's page names its way back by it. */
const fromOf = (route: Route) => (route.name === 'employeePage' ? route.from : undefined)

const addresses = { parse: parsePath, pathOf, fromOf }

export function useRouter(): Router<Route> {
  return useAddressRouter(addresses)
}

/**
 * Props for an <a> that navigates in the app. A real href keeps "open in new
 * tab", middle click and copy link working; a plain click stays in the app.
 */
export function linkTo(to: Route, navigate: (to: Route) => void) {
  // Another app: a plain link, a full page load.
  if (to.name === 'administration') return { href: adminHref(to.path), onClick: (_: MouseEvent) => {} }
  return linkWith(pathOf, to, navigate)
}

/**
 * A link whose address is to (for a new tab, a middle click, a copied link)
 * while a plain click does something else in place: an employee's name in the
 * Employees list opens her beside it, its address her page.
 */
export function linkOpening(to: Route, onClick: () => void) {
  return {
    href: basePath + pathOf(to),
    onClick: (e: MouseEvent) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
      e.preventDefault()
      onClick()
    },
  }
}

/**
 * The screen to show for route. The root is the start screen: the Dashboard,
 * the Manager Dashboard or the Employee Dashboard, the first the user may
 * open, in that order; Create Order for anyone else. Anyone asking for a
 * screen they may not open gets their own start screen.
 */
export function startRoute(route: Route, can: (p: Permission) => boolean): Route {
  const home: Route = can('dashboard.overview.read')
    ? { name: 'dashboard' }
    : can('dashboard.manager.read')
      ? { name: 'managerDashboard' }
      : can('dashboard.employee.read')
        ? { name: 'employeeDashboard' }
        : { name: 'createOrder' }
  if (route.name === 'home') return home
  if (route.name === 'dashboard' && !can('dashboard.overview.read')) return home
  if (route.name === 'managerDashboard' && !can('dashboard.manager.read')) return home
  if (route.name === 'employeeDashboard' && !can('dashboard.employee.read')) return home
  // Each register is for whoever may see it (SIM Cards sim_cards.read, Equipment equipment.read);
  // someone who may not gets the other one, on the same tile, or their start screen.
  if (route.name === 'equipment' && !can('asset.equipment.read'))
    return can('asset.sim.read') ? { name: 'simCards', ...(route.tile ? { tile: route.tile } : {}) } : home
  if (route.name === 'simCards' && !can('asset.sim.read'))
    return can('asset.equipment.read') ? { name: 'equipment', ...(route.tile ? { tile: route.tile } : {}) } : home
  if (route.name === 'itemSets' && !can('catalogue.item_set.read')) return home
  if (route.name === 'vault' && !seesVault(can)) return home
  return route
}
