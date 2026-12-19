import type { EmployeeStatus } from '@ppe/api-client'
import { sortActions } from '@ppe/ui/lib/record-actions'
import { describe, expect, it } from 'vitest'

import { type EmployeeCan, type EmployeeRun, type EmployeeState, employeeRecordActions, mainAction, returnable } from './employee-actions'

const sim = { id: 'as1', asset: { id: 'a1', kind: 'SIM', inventory_no: 'SIM-000051' } } as EmployeeState['held'][number]
const laptop = { id: 'as2', asset: { id: 'a2', kind: 'EQUIPMENT', inventory_no: 'PC-000001' } } as EmployeeState['held'][number]

const all: EmployeeCan = { employ: true, editDetails: true, photos: true, sizes: true, importDocument: true, migris: true, merge: true, remove: true, sim: true, equipment: true }
const none: EmployeeCan = { employ: false, editDetails: false, photos: false, sizes: false, importDocument: false, migris: false, merge: false, remove: false, sim: false, equipment: false }
const state = (status: EmployeeStatus, more: Partial<EmployeeState> = {}): EmployeeState => ({ status, held: [], waiting: [], replace: 0, hasPhoto: false, migrisSubmitted: false, ...more })

const ran: string[] = []
const run: EmployeeRun = new Proxy({} as EmployeeRun, {
  get: (_, key: string) => (key === 'openPage' ? undefined : (arg?: { asset?: { inventory_no: string } } | string) => ran.push(`${key}${typeof arg === 'object' && arg?.asset ? `:${arg.asset.inventory_no}` : typeof arg === 'string' ? `:${arg}` : ''}`)),
})
const ids = (s: EmployeeState, can: EmployeeCan, r: EmployeeRun = run) => employeeRecordActions(s, can, r).map((a) => a.id)

describe('mainAction', () => {
  it('follows where the person stands, and what the viewer may do', () => {
    expect(mainAction(state('candidate'), all)).toBe('employ')
    expect(mainAction(state('candidate'), none)).toBe('newOrder')
    expect(mainAction(state('employee'), all)).toBe('newOrder')
    expect(mainAction(state('employee'), none)).toBe('newOrder')
    // A former employee: Return… while holding what the viewer may take back, else Employ… again, else nothing.
    expect(mainAction(state('former', { held: [sim] }), all)).toBe('return')
    expect(mainAction(state('former', { held: [sim] }), { ...all, sim: false })).toBe('employ')
    expect(mainAction(state('former', { held: [sim] }), { ...none, sim: true })).toBe('return')
    expect(mainAction(state('former'), all)).toBe('employ')
    expect(mainAction(state('former'), none)).toBeNull()
  })

  it('takes back only the kinds the viewer manages', () => {
    expect(returnable(state('former', { held: [sim, laptop] }), { sim: true, equipment: false })).toEqual([sim])
  })
})

describe('employeeRecordActions', () => {
  it('has one main action at most, which sortActions accepts', () => {
    for (const status of ['candidate', 'employee', 'former'] as const) {
      for (const can of [all, none]) {
        for (const held of [[], [sim], [sim, laptop]]) {
          const actions = employeeRecordActions(state(status, { held }), can, run)
          expect(actions.filter((a) => a.place === 'main').length).toBeLessThanOrEqual(1)
          expect(() => sortActions(actions)).not.toThrow()
        }
      }
    }
  })

  it("an employee's: New Order first; Employ… by another company (WARE-88), Move and End; giving; the tools; Merge and Delete last, each in its area", () => {
    const actions = employeeRecordActions(state('employee', { replace: 2, waiting: [{ id: 'o1', record: 'WE-000245' }], held: [laptop], hasPhoto: true }), all, run)
    const main = actions.find((a) => a.place === 'main')
    expect(main?.id).toBe('newOrder')
    expect(actions.filter((a) => a.place === 'tool').map((a) => a.id)).toEqual(['editDetails', 'addPhoto', 'copyLink'])
    expect(actions.map((a) => a.id)).toEqual([
      'employ',
      'move',
      'end',
      'newOrder',
      'reorder',
      'editSizes',
      'order-o1',
      'giveSim',
      'giveAsset',
      'return-as2',
      'asset-as2',
      'editDetails',
      'addPhoto',
      'editPhoto',
      'importDocument',
      'submitMigris',
      'copyLink',
      'merge',
      'delete',
    ])
    expect(actions.find((a) => a.id === 'employ')).toMatchObject({ place: 'menu', asks: true, group: 'Employment' })
    expect(actions.find((a) => a.id === 'reorder')?.label).toBe('Reorder all 2')
    expect(actions.find((a) => a.id === 'order-o1')?.label).toBe('Open WE-000245')
    expect(actions.find((a) => a.id === 'delete')).toMatchObject({ destructive: true, group: 'Record' })
    expect(new Set(actions.map((a) => a.group))).toEqual(new Set(['Employment', 'Workwear', 'Company assets', 'Person', 'Record']))
  })

  it('Migris: Submit for Migris… in Person, Update Migris… once submitted, both to whoever may, for anyone (WARE-72)', () => {
    const person = (s: EmployeeState, can: EmployeeCan) => employeeRecordActions(s, can, run).filter((a) => a.id.endsWith('Migris'))
    expect(person(state('candidate'), all).map((a) => [a.id, a.label, a.group, a.place])).toEqual([['submitMigris', 'Submit for Migris…', 'Person', 'menu']])
    expect(person(state('candidate', { migrisSubmitted: true }), all).map((a) => a.id)).toEqual(['submitMigris', 'updateMigris'])
    expect(person(state('candidate', { migrisSubmitted: true }), none)).toEqual([])
    expect(person(state('employee', { migrisSubmitted: true }), all).map((a) => a.id)).toEqual(['submitMigris', 'updateMigris'])
    expect(person(state('former'), all).map((a) => a.id)).toEqual(['submitMigris'])
  })

  it('a candidate for whoever may employ: Employ… the main action, New Order beside it in Workwear', () => {
    const actions = employeeRecordActions(state('candidate'), all, run)
    expect(actions.find((a) => a.place === 'main')?.id).toBe('employ')
    expect(actions.find((a) => a.id === 'newOrder')?.place).toBe('menu')
    expect(ids(state('candidate'), none)).toEqual(['newOrder', 'copyLink'])
  })

  it("a former employee's: Return… for the one held, each held to return and open; no ordering, giving or sizes", () => {
    ran.length = 0
    const one = employeeRecordActions(state('former', { held: [sim], replace: 3 }), all, run)
    const main = one.find((a) => a.place === 'main')!
    expect(main.id).toBe('return')
    main.run()
    expect(ran).toEqual(['returnAsset:SIM-000051'])
    expect(one.map((a) => a.id)).not.toContain('newOrder')
    expect(one.map((a) => a.id)).not.toContain('reorder')
    expect(one.map((a) => a.id)).not.toContain('giveSim')
    expect(one.map((a) => a.id)).not.toContain('editSizes')
    expect(one.map((a) => a.id)).toContain('employ')
    // Several held: Return… goes to where they are listed.
    ran.length = 0
    employeeRecordActions(state('former', { held: [sim, laptop] }), all, run)
      .find((a) => a.place === 'main')!
      .run()
    expect(ran).toEqual(['returnAll'])
  })

  it("beside the list it adds Open page as a tool, within the bar's first three", () => {
    const actions = employeeRecordActions(state('employee'), all, { ...run, openPage: () => {} })
    expect(actions.filter((a) => a.place === 'tool').map((a) => a.id)).toEqual(['editDetails', 'addPhoto', 'openPage', 'copyLink'])
  })
})
