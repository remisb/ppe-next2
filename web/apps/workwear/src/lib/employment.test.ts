import type { Employment } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { checkEnd, checkPeriod, companyShort, companyTitle, countByStatus, defaultCompanyId, jobCompany, openEmployment, openEmployments, overlaps, periodText } from './employment'

const job = (over: Partial<Employment>): Employment => ({
  id: 'm1',
  employee_id: 'e1',
  company_id: 'a',
  company_name: 'UAB A',
  company_internal_code: 'A',
  started_on: '2026-01-10',
  ended_on: null,
  created_at: '',
  updated_at: '',
  ...over,
})

describe('the list', () => {
  it('counts each status', () => {
    expect(countByStatus([{ status: 'employee' }, { status: 'employee' }, { status: 'former' }])).toEqual({ employee: 2, candidate: 0, former: 1 })
  })

  it('chooses the default company, or the only one', () => {
    expect(defaultCompanyId([{ id: 'a', is_default: false }, { id: 'b', is_default: true }])).toBe('b')
    expect(defaultCompanyId([{ id: 'a', is_default: false }])).toBe('a')
    expect(defaultCompanyId([{ id: 'a', is_default: false }, { id: 'b', is_default: false }])).toBe('')
    expect(defaultCompanyId([])).toBe('')
  })

  it('shows a company by its internal code, its name on pointing at it, else by its name (WARE-87)', () => {
    expect(companyShort({ name: 'UAB Pavyzdys', code: 'PV' })).toBe('PV')
    expect(companyTitle({ name: 'UAB Pavyzdys', code: 'PV' })).toBe('UAB Pavyzdys')
    expect(companyShort({ name: 'UAB Pavyzdys', code: '' })).toBe('UAB Pavyzdys')
    expect(companyTitle({ name: 'UAB Pavyzdys', code: '' })).toBeUndefined()
    expect(jobCompany(job({}))).toEqual({ name: 'UAB A', code: 'A' })
  })
})

describe('periods', () => {
  it('reads a period', () => {
    expect(periodText(job({}))).toMatch(/2026/)
    expect(periodText(job({ started_on: null }))).not.toMatch(/2026/)
    expect(periodText(job({ ended_on: '2026-03-01' }))).toMatch(/–/)
  })

  it('lets the next start on the day the last ended', () => {
    expect(overlaps({ started_on: '2026-01-01', ended_on: '2026-02-01' }, { started_on: '2026-02-01', ended_on: null })).toBe(false)
    expect(overlaps({ started_on: '2026-01-01', ended_on: '2026-02-02' }, { started_on: '2026-02-01', ended_on: null })).toBe(true)
    expect(overlaps({ started_on: null, ended_on: null }, { started_on: '2030-01-01', ended_on: null })).toBe(true)
  })

  it('finds the open ones, one per company (WARE-88)', () => {
    const jobs = [job({ id: 'x', company_id: 'b' }), job({ id: 'y' }), job({ id: 'z', ended_on: '2025-01-01' })]
    expect(openEmployments(jobs).map((m) => m.id)).toEqual(['x', 'y'])
    expect(openEmployment(jobs, 'a')?.id).toBe('y')
    expect(openEmployment(jobs, 'c')).toBeUndefined()
    expect(openEmployments([job({ ended_on: '2025-01-01' })])).toEqual([])
  })
})

describe('checkPeriod', () => {
  const draft = { companyId: 'b', startedOn: '2026-05-01', endedOn: '' }

  it('needs a company', () => {
    expect(checkPeriod({ ...draft, companyId: '' }, [])).toHaveProperty('companyId')
    expect(checkPeriod(draft, [])).toEqual({})
  })

  it('refuses Employ by a company employing them now, and an overlap there', () => {
    expect(checkPeriod(draft, [job({ company_id: 'b', company_name: 'UAB B' })])).toEqual({ companyId: 'Employed by UAB B already: choose another company.' })
    expect(checkPeriod(draft, [job({ company_id: 'b', ended_on: '2026-06-01' })])).toHaveProperty('startedOn')
    expect(checkPeriod(draft, [job({ company_id: 'b', ended_on: '2026-05-01' })])).toEqual({})
  })

  it('employs by another company while employed, overlapping periods elsewhere (WARE-88)', () => {
    expect(checkPeriod(draft, [job({})])).toEqual({})
    expect(checkPeriod(draft, [job({ ended_on: '2026-06-01' }), job({ id: 'm2', started_on: null })])).toEqual({})
  })

  it('moves from the period chosen on a day no earlier than its start, to a company not employing them', () => {
    const from = job({})
    expect(checkPeriod(draft, [from], { move: from })).toEqual({})
    expect(checkPeriod({ ...draft, startedOn: '' }, [from], { move: from })).toHaveProperty('startedOn')
    expect(checkPeriod({ ...draft, startedOn: '2025-12-31' }, [from], { move: from })).toEqual({ startedOn: expect.stringContaining('UAB A') })
    expect(checkPeriod({ ...draft, companyId: 'a' }, [from], { move: from })).toHaveProperty('companyId')
    // Employed by the company it moves to already.
    expect(checkPeriod(draft, [from, job({ id: 'm2', company_id: 'b', company_name: 'UAB B' })], { move: from })).toHaveProperty('companyId')
    // From the other open period: its start is the one that counts.
    const other = job({ id: 'm2', company_id: 'c', started_on: '2026-06-01' })
    expect(checkPeriod(draft, [from, other], { move: other })).toHaveProperty('startedOn')
    expect(checkPeriod(draft, [from, other], { move: from })).toEqual({})
  })

  it('edits a period: in order, not open beside another open one at its company', () => {
    const m = job({ ended_on: '2026-03-01' })
    expect(checkPeriod({ companyId: 'a', startedOn: '2026-01-10', endedOn: '2026-02-01' }, [m], { editing: m })).toEqual({})
    expect(checkPeriod({ companyId: 'a', startedOn: '2026-03-10', endedOn: '2026-02-01' }, [m], { editing: m })).toHaveProperty('endedOn')
    expect(checkPeriod({ companyId: 'a', startedOn: '2026-01-10', endedOn: '' }, [m, job({ id: 'm2', started_on: '2026-04-01' })], { editing: m })).toHaveProperty('endedOn')
    // Open beside one at another company.
    expect(checkPeriod({ companyId: 'a', startedOn: '2026-01-10', endedOn: '' }, [m, job({ id: 'm2', company_id: 'b', started_on: '2026-04-01' })], { editing: m })).toEqual({})
  })
})

describe('checkEnd', () => {
  it('needs a day no earlier than the start', () => {
    expect(checkEnd('', job({}))).toBeTruthy()
    expect(checkEnd('2026-01-01', job({}))).toBeTruthy()
    expect(checkEnd('2026-01-10', job({}))).toBeUndefined()
    expect(checkEnd('2020-01-01', job({ started_on: null }))).toBeUndefined()
  })
})
