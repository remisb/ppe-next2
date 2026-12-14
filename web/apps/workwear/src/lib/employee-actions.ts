/**
 * The record actions of an employee and of a catalogue item, as their action
 * bars and ⋯ show them (record-actions.md §6).
 */
import type { EmployeeStatus, HeldAsset } from '@ppe/api-client'
import type { RecordAction } from '@ppe/ui/lib/record-actions'

import { t } from '@/i18n'

/**
 * New order with its words; Edit details and, beside the list, Open page as
 * tools (employee-page.md); Merge with… and Delete employee… in ⋯, each by
 * permission.
 */
export function employeeActions(
  can: { editDetails: boolean; merge: boolean; remove: boolean },
  run: { newOrder: () => void; editDetails: () => void; merge: () => void; remove: () => void; openPage?: (() => void) | undefined },
): RecordAction[] {
  return [
    { id: 'newOrder', label: t.employees.newOrder, icon: 'add', place: 'main', run: run.newOrder },
    ...(can.editDetails ? [{ id: 'editDetails', label: t.employees.editDetails, icon: 'edit', place: 'tool', run: run.editDetails } as const] : []),
    ...(run.openPage ? [{ id: 'openPage', label: t.employees.openPage, icon: 'page', place: 'tool', run: run.openPage } as const] : []),
    ...(can.merge ? [{ id: 'merge', label: t.employees.merge.action, place: 'menu', asks: true, run: run.merge } as const] : []),
    ...(can.remove ? [{ id: 'delete', label: t.employees.deleteEmployee, place: 'menu', destructive: true, asks: true, run: run.remove } as const] : []),
  ]
}

/** Edit with its words; Deactivate item… (or Activate item) in ⋯. For whoever manages the catalogue. */
export function itemActions(item: { active: boolean }, run: { edit: () => void; toggle: () => void }): RecordAction[] {
  return [
    { id: 'edit', label: t.common.edit, icon: 'edit', place: 'main', run: run.edit },
    item.active
      ? { id: 'deactivate', label: t.catalogue.deactivateItem, place: 'menu', destructive: true, asks: true, run: run.toggle }
      : { id: 'activate', label: t.catalogue.activateItem, place: 'menu', run: run.toggle },
  ]
}

/** What the employee's record knows that decides its actions (WARE-66). */
export interface EmployeeState {
  status: EmployeeStatus
  /** The assets held now (not returned, not written off) of the kinds the viewer sees. */
  held: readonly Pick<HeldAsset, 'id' | 'asset'>[]
  /** Orders placed and not yet given. */
  waiting: readonly { id: string; record: string }[]
  /** Items due for replacement within 30 days or overdue, not on an order yet. */
  replace: number
  /** A default photo to edit. */
  hasPhoto: boolean
  /** Submitted for Migris (WARE-70): Update Migris… then. */
  migrisSubmitted: boolean
}

/** What the viewer may do, by permission (never by role). */
export interface EmployeeCan {
  /** Employ…, Move…, End… (employee.profile.write). */
  employ: boolean
  editDetails: boolean
  /** Add Photo, Edit Photo (employee.profile.write). */
  photos: boolean
  /** Edit Sizes (employee.size.write). */
  sizes: boolean
  /** Import Document (personnel.document.write). */
  importDocument: boolean
  /** Submit for Migris…, Update Migris… (employee.profile.write, and reading the profile, of which Migris is part). */
  migris: boolean
  merge: boolean
  remove: boolean
  /** Give SIM and returning a SIM (asset.sim.write); Give Asset and returning one (asset.equipment.write). */
  sim: boolean
  equipment: boolean
}

export interface EmployeeRun {
  newOrder: () => void
  reorder: () => void
  editSizes: () => void
  employ: () => void
  move: () => void
  end: () => void
  giveSim: () => void
  giveAsset: () => void
  /** Return one held asset (its Return sheet). */
  returnAsset: (held: EmployeeState['held'][number]) => void
  /** Return…, the main action, with several held: to where they are listed. */
  returnAll: () => void
  openAsset: (held: EmployeeState['held'][number]) => void
  openOrder: (id: string) => void
  editDetails: () => void
  addPhoto: () => void
  editPhoto: () => void
  importDocument: () => void
  submitMigris: () => void
  updateMigris: () => void
  copyLink: () => void
  /** Beside the list only: the record as its page. */
  openPage?: (() => void) | undefined
  merge: () => void
  remove: () => void
}

/** The held assets the viewer may take back: those of a kind they manage. */
export function returnable(state: Pick<EmployeeState, 'held'>, can: Pick<EmployeeCan, 'sim' | 'equipment'>) {
  return state.held.filter((h) => (h.asset.kind === 'SIM' ? can.sim : can.equipment))
}

/**
 * The main action follows where the person stands (WARE-66): Employ… for a
 * candidate, to whoever may employ (anyone else orders); New Order for an
 * employee; for a former employee, Return… while they hold something the
 * viewer may take back, else Employ… again, else nothing.
 */
export function mainAction(state: Pick<EmployeeState, 'status' | 'held'>, can: Pick<EmployeeCan, 'employ' | 'sim' | 'equipment'>): 'employ' | 'newOrder' | 'return' | null {
  switch (state.status) {
    case 'candidate':
      return can.employ ? 'employ' : 'newOrder'
    case 'employee':
      return 'newOrder'
    case 'former':
      if (returnable(state, can).length > 0) return 'return'
      return can.employ ? 'employ' : null
  }
}

/**
 * The employee's record's actions (WARE-66): the main one by status, Edit
 * Details, Add Photo and Copy Link as tools (and Open page beside the list),
 * and the rest under Actions ▾ by area. Each does what its section's button
 * does; an action done on another record's page (an asset's Mark as Not
 * Returned, an order's link) is that record's Open.
 */
export function employeeRecordActions(state: EmployeeState, can: EmployeeCan, run: EmployeeRun): RecordAction[] {
  const g = { employment: t.employees.page.tabs.employment, workwear: t.employees.page.tabs.workwear, assets: t.employees.page.tabs.assets, person: t.employees.page.tabs.person, record: t.employees.recordActions.record }
  const main = mainAction(state, can)
  const back = returnable(state, can)
  const former = state.status === 'former'
  const out: RecordAction[] = []
  const add = (a: RecordAction, show = true) => show && out.push(a)
  const place = (id: 'employ' | 'newOrder' | 'return') => (main === id ? 'main' : 'menu')

  // Employment.
  add({ id: 'employ', label: t.employment.employ, group: g.employment, icon: main === 'employ' ? 'add' : undefined, place: place('employ'), asks: main !== 'employ', run: run.employ }, can.employ && state.status !== 'employee')
  add({ id: 'move', label: t.employment.move, group: g.employment, place: 'menu', asks: true, run: run.move }, can.employ && state.status === 'employee')
  add({ id: 'end', label: t.employment.end, group: g.employment, place: 'menu', asks: true, run: run.end }, can.employ && state.status === 'employee')
  // Workwear.
  add({ id: 'newOrder', label: t.employees.newOrder, group: g.workwear, icon: 'add', place: place('newOrder'), run: run.newOrder }, !former)
  add({ id: 'reorder', label: state.replace === 1 ? t.employees.reorderIt : t.employees.reorderAll(state.replace), group: g.workwear, place: 'menu', run: run.reorder }, !former && state.replace > 0)
  add({ id: 'editSizes', label: t.employees.editSizes, group: g.workwear, place: 'menu', run: run.editSizes }, can.sizes && !former)
  for (const o of state.waiting) add({ id: `order-${o.id}`, label: t.employees.recordActions.open(o.record), group: g.workwear, place: 'menu', run: () => run.openOrder(o.id) })
  // Company assets.
  add({ id: 'giveSim', label: t.assets.giveSimCard, group: g.assets, place: 'menu', asks: true, run: run.giveSim }, can.sim && !former)
  add({ id: 'giveAsset', label: t.assets.giveAsset, group: g.assets, place: 'menu', asks: true, run: run.giveAsset }, can.equipment && !former)
  if (main === 'return') {
    add({ id: 'return', label: t.assets.takeBack, group: g.assets, icon: 'return', place: 'main', run: back.length === 1 && back[0] ? () => run.returnAsset(back[0]!) : run.returnAll })
  }
  for (const h of back) add({ id: `return-${h.id}`, label: t.employees.recordActions.returnOne(h.asset.inventory_no), group: g.assets, place: 'menu', asks: true, run: () => run.returnAsset(h) })
  for (const h of state.held) add({ id: `asset-${h.id}`, label: t.employees.recordActions.open(h.asset.inventory_no), group: g.assets, place: 'menu', run: () => run.openAsset(h) })
  // Person.
  add({ id: 'editDetails', label: t.employees.editDetails, group: g.person, icon: 'edit', place: 'tool', run: run.editDetails }, can.editDetails)
  add({ id: 'addPhoto', label: t.employees.photos.add, group: g.person, icon: 'photo', place: 'tool', run: run.addPhoto }, can.photos)
  add({ id: 'editPhoto', label: t.employees.photos.edit, group: g.person, place: 'menu', asks: true, run: run.editPhoto }, can.photos && state.hasPhoto)
  add({ id: 'importDocument', label: t.identity.importDocument, group: g.person, place: 'menu', run: run.importDocument }, can.importDocument)
  // Migris (WARE-70), for a candidate only (WARE-71): Submit for Migris… always (again after a rejection, say), Update Migris… once submitted.
  const migris = can.migris && state.status === 'candidate'
  add({ id: 'submitMigris', label: t.migris.submit, group: g.person, place: 'menu', asks: true, run: run.submitMigris }, migris)
  add({ id: 'updateMigris', label: t.migris.update, group: g.person, place: 'menu', asks: true, run: run.updateMigris }, migris && state.migrisSubmitted)
  // Record. Beside the list Open page comes before Copy Link, so it stays in the bar's three tools.
  if (run.openPage) add({ id: 'openPage', label: t.employees.openPage, group: g.record, icon: 'page', place: 'tool', run: run.openPage })
  add({ id: 'copyLink', label: t.employees.recordActions.copyLink, group: g.record, icon: 'copy', place: 'tool', run: run.copyLink })
  add({ id: 'merge', label: t.employees.merge.action, group: g.record, place: 'menu', asks: true, run: run.merge }, can.merge)
  add({ id: 'delete', label: t.employees.deleteEmployee, group: g.record, place: 'menu', destructive: true, asks: true, run: run.remove }, can.remove)
  return out
}
