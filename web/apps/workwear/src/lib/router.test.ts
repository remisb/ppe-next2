import { describe, expect, it } from 'vitest'

import { employeePageTab, parsePath, pathOf, startRoute } from './router'

describe('router', () => {
  it('round-trips every route', () => {
    for (const name of [
      'home',
      'dashboard',
      'managerDashboard',
      'employeeDashboard',
      'createOrder',
      'employees',
      'simCards',
      'equipment',
      'catalogue',
      'itemSets',
      'vault',
      'history',
      'account',
      'replacements',
    ] as const) {
      expect(parsePath(pathOf({ name }))).toEqual({ name })
    }
    expect(pathOf({ name: 'simCards' })).toBe('/assets/sim-cards')
    expect(pathOf({ name: 'simCards', tile: 'notReturned' })).toBe('/assets/sim-cards?show=not-returned')
    expect(parsePath('/assets/sim-cards', '?show=in-office')).toEqual({ name: 'simCards', tile: 'inOffice' })
    expect(parsePath('/assets/sim-cards', '?show=everything')).toEqual({ name: 'simCards' })
    // A SIM open beside the register keeps the tile the register was opened on.
    expect(pathOf({ name: 'simCards', asset: 'a/1' })).toBe('/assets/sim-cards/a%2F1')
    expect(parsePath(pathOf({ name: 'simCards', asset: 'a/1' }))).toEqual({ name: 'simCards', asset: 'a/1' })
    expect(parsePath('/assets/sim-cards/a1', '?show=in-office')).toEqual({ name: 'simCards', asset: 'a1', tile: 'inOffice' })
    // An item open beside Equipment, likewise.
    expect(pathOf({ name: 'equipment', asset: 'e1', tile: 'withEmployees' })).toBe('/assets/equipment/e1?show=with-employees')
    expect(parsePath(pathOf({ name: 'equipment', asset: 'e/1' }))).toEqual({ name: 'equipment', asset: 'e/1' })
    expect(pathOf({ name: 'equipment', tile: 'inOffice' })).toBe('/assets/equipment?show=in-office')
    expect(parsePath('/assets/equipment', '?show=in-office')).toEqual({ name: 'equipment', tile: 'inOffice' })
    expect(parsePath(pathOf({ name: 'asset', id: 'a/1' }))).toEqual({ name: 'asset', id: 'a/1' })
    const draft = { name: 'assetForm', id: 'a1', draft: { employeeId: 'e1', givenDate: '2026-10-09', plan: 'Biz 10 GB', valueCents: 2500 }, print: true } as const
    expect(pathOf(draft)).toBe('/assets/a1/form?employee=e1&date=2026-10-09&plan=Biz+10+GB&value=2500&print=1')
    expect(parsePath('/assets/a1/form', '?employee=e1&date=2026-10-09&plan=Biz+10+GB&value=2500&print=1')).toEqual(draft)
    expect(parsePath(pathOf({ name: 'assetForm', id: 'a1', assignment: 's1' }))).toEqual({ name: 'assetForm', id: 'a1', assignment: 's1' })
    expect(parsePath('/assets/a1/form', '?employee=e1&date=9.10.2026')).toEqual({ name: 'assetForm', id: 'a1' })
    expect(parsePath(pathOf({ name: 'employee', id: 'a/b' }))).toEqual({ name: 'employee', id: 'a/b' })
    // The employee's page: its own address; where the link was is not in it.
    expect(pathOf({ name: 'employeePage', id: 'e1', from: 'WE-000010' })).toBe('/people/e1/page')
    expect(parsePath('/employees/e1/page')).toEqual({ name: 'employeePage', id: 'e1' })
    expect(parsePath(pathOf({ name: 'employeePage', id: 'a/b' }))).toEqual({ name: 'employeePage', id: 'a/b' })
    // An ID document from the Document Vault opens the page on Person, at its Identity section.
    expect(pathOf({ name: 'employeePage', id: 'e1', section: 'identity' })).toBe('/people/e1/page?tab=person#identity')
    expect(parsePath('/employees/e1/page', '?tab=person')).toEqual({ name: 'employeePage', id: 'e1', tab: 'person' })
    // A tab is in the address, Overview by none; one it does not know opens Overview.
    expect(pathOf({ name: 'employeePage', id: 'e1', tab: 'workwear', from: 'WE-000010' })).toBe('/people/e1/page?tab=workwear')
    expect(pathOf({ name: 'employeePage', id: 'e1', tab: 'overview' })).toBe('/people/e1/page')
    expect(parsePath('/employees/e1/page', '?tab=assets')).toEqual({ name: 'employeePage', id: 'e1', tab: 'assets' })
    expect(parsePath('/employees/e1/page', '?tab=overview')).toEqual({ name: 'employeePage', id: 'e1' })
    expect(parsePath('/employees/e1/page', '?tab=nope')).toEqual({ name: 'employeePage', id: 'e1' })
    // A route naming Identity or Sizes opens their tab, as its address says.
    expect(employeePageTab({ name: 'employeePage', id: 'e1', section: 'identity' })).toBe('person')
    expect(employeePageTab({ name: 'employeePage', id: 'e1', edit: 'sizes' })).toBe('workwear')
    expect(employeePageTab({ name: 'employeePage', id: 'e1', tab: 'assets', section: 'identity' })).toBe('assets')
    expect(employeePageTab({ name: 'employeePage', id: 'e1' })).toBeUndefined()
    // Add sizes: Workwear, Sizes in their fields.
    expect(pathOf({ name: 'employeePage', id: 'e1', edit: 'sizes' })).toBe('/people/e1/page?tab=workwear&edit=sizes')
    expect(parsePath('/employees/e1/page', '?tab=workwear&edit=sizes')).toEqual({ name: 'employeePage', id: 'e1', tab: 'workwear', edit: 'sizes' })
    // An item open beside the Item Catalogue, at the address its own page had.
    expect(pathOf({ name: 'catalogue', item: 'x/y' })).toBe('/catalogue/x%2Fy')
    expect(parsePath(pathOf({ name: 'catalogue', item: 'x/y' }))).toEqual({ name: 'catalogue', item: 'x/y' })
    expect(parsePath(pathOf({ name: 'record', id: 'a b' }))).toEqual({ name: 'record', id: 'a b' })
    expect(parsePath(pathOf({ name: 'confirm', token: 'Ab-_9' }))).toEqual({ name: 'confirm', token: 'Ab-_9' })
    // Shared links (WARE-51): the screen, and a link's public page by its token.
    expect(pathOf({ name: 'sharedLinks' })).toBe('/shared-links')
    expect(parsePath('/shared-links')).toEqual({ name: 'sharedLinks' })
    expect(parsePath(pathOf({ name: 'shared', token: 'Ab-_9' }))).toEqual({ name: 'shared', token: 'Ab-_9' })
    expect(parsePath('/shared/')).toEqual({ name: 'home' })
    expect(parsePath(pathOf({ name: 'history', order: 'o 1' }))).toEqual({ name: 'history', order: 'o 1' })
    // A document open beside Document Vault.
    expect(pathOf({ name: 'vault', document: 'd/1' })).toBe('/vault/d%2F1')
    expect(parsePath(pathOf({ name: 'vault', document: 'd/1' }))).toEqual({ name: 'vault', document: 'd/1' })
  })
  it('opens retired addresses at the start screen, as any unknown one', () => {
    for (const [path, search] of [['/history', ''], ['/history/o1', ''], ['/assets', '?kind=equipment'], ['/users', ''], ['/settings/', ''], ['/backups', '']] as const)
      expect(parsePath(path, search)).toEqual({ name: 'home' })
  })
  it('tells an order from a new one and a record', () => {
    expect(pathOf({ name: 'history' })).toBe('/orders')
    expect(pathOf({ name: 'history', order: 'o1' })).toBe('/orders/o1')
    expect(parsePath('/orders', '?status=GIVEN')).toEqual({ name: 'history', status: 'GIVEN' })
    expect(parsePath('/orders/o1')).toEqual({ name: 'history', order: 'o1' })
    expect(parsePath('/orders/new')).toEqual({ name: 'createOrder' })
    expect(parsePath('/orders/o1/record')).toEqual({ name: 'record', id: 'o1' })
  })
  it('opens Orders on a status tab and Employees on the missing-size filter', () => {
    expect(pathOf({ name: 'history', status: 'ORDERED' })).toBe('/orders?status=ORDERED')
    expect(parsePath('/orders', '?status=ORDERED')).toEqual({ name: 'history', status: 'ORDERED' })
    expect(parsePath('/orders', '?status=DRAFT')).toEqual({ name: 'history' })
    expect(pathOf({ name: 'employees', missing: true })).toBe('/people?missing=1')
    expect(parsePath('/employees', '?missing=1')).toEqual({ name: 'employees', missing: true })
    expect(parsePath('/employees', '?missing=yes')).toEqual({ name: 'employees' })
  })
  it('opens the Item Catalogue on a status tab', () => {
    expect(pathOf({ name: 'catalogue', status: 'incomplete' })).toBe('/catalogue?status=incomplete')
    expect(parsePath('/catalogue', '?status=incomplete')).toEqual({ name: 'catalogue', status: 'incomplete' })
    expect(parsePath('/catalogue', '?status=draft')).toEqual({ name: 'catalogue' })
    // An open item's address wins over a tab.
    expect(pathOf({ name: 'catalogue', item: 'i1', status: 'inactive' })).toBe('/catalogue/i1')
  })
  it('carries a reorder in the Create Order address', () => {
    const prefill = { employeeId: 'e1', items: [{ id: 'gloves', quantity: 10 }, { id: 'shoes', quantity: 1 }] }
    const path = pathOf({ name: 'createOrder', prefill })
    expect(path).toBe('/orders/new?employee=e1&item=gloves%3A10&item=shoes%3A1')
    const [pathname, search] = path.split('?')
    expect(parsePath(pathname!, `?${search}`)).toEqual({ name: 'createOrder', prefill })
    // Only the employee: a new order for them, with no items yet.
    expect(parsePath('/orders/new', '?employee=e1')).toEqual({ name: 'createOrder', prefill: { employeeId: 'e1', items: [] } })
    // Malformed: an ordinary new order.
    expect(parsePath('/orders/new', '?employee=e1&item=gloves:0')).toEqual({ name: 'createOrder' })
    expect(parsePath('/orders/new', '?item=gloves:0')).toEqual({ name: 'createOrder' })
  })
  it('carries an item set\'s items without an employee', () => {
    const prefill = { items: [{ id: 'shoes', quantity: 1 }, { id: 'gloves', quantity: 10 }] }
    const path = pathOf({ name: 'createOrder', prefill })
    expect(path).toBe('/orders/new?item=shoes%3A1&item=gloves%3A10')
    const [pathname, search] = path.split('?')
    expect(parsePath(pathname!, `?${search}`)).toEqual({ name: 'createOrder', prefill })
    expect(parsePath('/orders/new', '?other=1')).toEqual({ name: 'createOrder' })
  })
  it('opens People at /people, and its old /employees addresses still (WARE-83)', () => {
    expect(pathOf({ name: 'employees' })).toBe('/people')
    expect(parsePath('/people')).toEqual({ name: 'employees' })
    expect(parsePath('/employees')).toEqual({ name: 'employees' })
    expect(parsePath('/people/e1')).toEqual({ name: 'employee', id: 'e1' })
    expect(parsePath('/employees/e1')).toEqual({ name: 'employee', id: 'e1' })
    expect(parsePath('/people/e1/page', '?tab=person')).toEqual({ name: 'employeePage', id: 'e1', tab: 'person' })
    expect(parsePath('/employees/e1/page', '?tab=person')).toEqual({ name: 'employeePage', id: 'e1', tab: 'person' })
    // Only the whole first segment: a path that merely starts with the word is not it.
    expect(parsePath('/employeesx')).toEqual({ name: 'home' })
  })
  it('sends unknown paths and the root to the start screen', () => {
    expect(parsePath('/')).toEqual({ name: 'home' })
    expect(parsePath('/nope')).toEqual({ name: 'home' })
    expect(parsePath('/employees/')).toEqual({ name: 'employees' })
    expect(parsePath('/confirm/')).toEqual({ name: 'home' })
  })
  it('starts each role on its own dashboard, and keeps each dashboard to its permission', () => {
    const holding = (...perms: string[]) => (p: string) => perms.includes(p)
    const admin = holding('identity.user.write', 'settings.setting.write', 'workwear.backup.read', 'dashboard.overview.read')
    const manager = holding('order.order.delete', 'dashboard.manager.read')
    const employee = holding('dashboard.employee.read')
    const both = holding('dashboard.overview.read', 'settings.setting.write', 'workwear.backup.read', 'dashboard.manager.read')
    const managerEmployee = holding('dashboard.manager.read', 'dashboard.employee.read')
    const none = holding('catalogue.item.write')
    expect(startRoute({ name: 'home' }, admin)).toEqual({ name: 'dashboard' })
    expect(startRoute({ name: 'home' }, manager)).toEqual({ name: 'managerDashboard' })
    expect(startRoute({ name: 'home' }, employee)).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'home' }, both)).toEqual({ name: 'dashboard' })
    expect(startRoute({ name: 'home' }, managerEmployee)).toEqual({ name: 'managerDashboard' })
    expect(startRoute({ name: 'home' }, none)).toEqual({ name: 'createOrder' })

    expect(startRoute({ name: 'dashboard' }, manager)).toEqual({ name: 'managerDashboard' })
    expect(startRoute({ name: 'dashboard' }, employee)).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'managerDashboard' }, admin)).toEqual({ name: 'dashboard' })
    expect(startRoute({ name: 'managerDashboard' }, employee)).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'managerDashboard' }, both)).toEqual({ name: 'managerDashboard' })
    expect(startRoute({ name: 'employeeDashboard' }, admin)).toEqual({ name: 'dashboard' })
    expect(startRoute({ name: 'employeeDashboard' }, manager)).toEqual({ name: 'managerDashboard' })
    expect(startRoute({ name: 'employeeDashboard' }, managerEmployee)).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'history' }, employee)).toEqual({ name: 'history' })
  })
  it('keeps Item Sets to See Item Sets: anyone else gets their start screen', () => {
    const holding = (...perms: string[]) => (p: string) => perms.includes(p)
    expect(startRoute({ name: 'itemSets' }, holding('catalogue.item_set.read', 'dashboard.employee.read'))).toEqual({ name: 'itemSets' })
    expect(startRoute({ name: 'itemSets' }, holding('dashboard.employee.read'))).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'itemSets' }, holding())).toEqual({ name: 'createOrder' })
    expect(startRoute({ name: 'vault' }, holding('vault.document.read'))).toEqual({ name: 'vault' })
    expect(startRoute({ name: 'vault', document: 'd1' }, holding('dashboard.manager.read'))).toEqual({ name: 'managerDashboard' })
  })
  it('keeps Equipment to the Equipment Assignments role: anyone else gets the SIM cards, on the same tile', () => {
    const admin = (p: string) => p !== 'asset.equipment.read'
    const assignments = (p: string) => p === 'asset.equipment.read'
    expect(startRoute({ name: 'equipment', tile: 'inOffice' }, admin)).toEqual({ name: 'simCards', tile: 'inOffice' })
    expect(startRoute({ name: 'equipment' }, admin)).toEqual({ name: 'simCards' })
    expect(startRoute({ name: 'equipment' }, assignments)).toEqual({ name: 'equipment' })
  })
  it('keeps SIM Cards to See SIM Cards: anyone else gets Equipment, on the same tile, or their start screen', () => {
    const holding = (...perms: string[]) => (p: string) => perms.includes(p)
    expect(startRoute({ name: 'simCards' }, holding('asset.sim.read'))).toEqual({ name: 'simCards' })
    expect(startRoute({ name: 'simCards', tile: 'inOffice' }, holding('asset.equipment.read'))).toEqual({ name: 'equipment', tile: 'inOffice' })
    expect(startRoute({ name: 'simCards' }, holding('dashboard.employee.read'))).toEqual({ name: 'employeeDashboard' })
    expect(startRoute({ name: 'equipment' }, holding('dashboard.employee.read'))).toEqual({ name: 'employeeDashboard' })
  })
})
