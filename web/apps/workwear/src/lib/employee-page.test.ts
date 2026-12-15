import type { DocumentValidity, HeldAsset, Permission } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { type AttentionInput, needsAttention, openTab, tabAttention, visibleTabs } from './employee-page'
import type { Due, EmployeeItem } from './employee-items'

const item = (over: Partial<EmployeeItem> = {}): EmployeeItem => ({
  key: 'l1',
  orderId: 'o1',
  catalogueItemId: 'c1',
  recordNumber: 'WE-000001',
  status: 'GIVEN',
  at: '2026-01-01T09:00:00Z',
  itemName: 'Safety boots',
  itemDetails: '',
  sizeGroup: 'SHOES',
  size: '42',
  quantity: 1,
  servicePeriodMonths: 12,
  usageMonths: null,
  ...over,
})

const due = (over: Partial<Due> = {}): Due => ({ item: item(), dueAt: new Date('2027-01-01'), overdue: false, dueSoon: true, used: 0.95, reordered: false, ...over })

const held = (over: Partial<HeldAsset> = {}): HeldAsset =>
  ({
    id: 'as1',
    asset_id: 'a1',
    employee_id: 'e1',
    returned_date: null,
    not_returned_at: null,
    paper_form_signed: false,
    signed_copy_uploaded: false,
    asset: { id: 'a1', kind: 'EQUIPMENT', inventory_no: 'PC-000001' },
    ...over,
  }) as HeldAsset

const input = (over: Partial<AttentionInput> = {}): AttentionInput => ({
  status: 'employee',
  due: [],
  ordered: [],
  missing: { clothing: false, shoes: false },
  today: '2026-12-11',
  ...over,
})

const kinds = (i: AttentionInput) => needsAttention(i).map((r) => `${r.kind}:${r.tone}`)

describe('visibleTabs', () => {
  const can = (...granted: Permission[]) => (p: Permission) => granted.includes(p)

  it('shows Employment, Workwear and Changes to anyone, the rest by permission', () => {
    expect(visibleTabs(can())).toEqual(['overview', 'employment', 'workwear', 'changes'])
    expect(visibleTabs(can('employee.profile.read', 'asset.sim.read', 'vault.document.read'))).toEqual([
      'overview',
      'person',
      'employment',
      'workwear',
      'assets',
      'documents',
      'changes',
    ])
    // Personnel Documents alone: Identity is in Person; Equipment alone: Company assets.
    expect(visibleTabs(can('personnel.document.read', 'asset.equipment.read'))).toContain('person')
    expect(visibleTabs(can('asset.equipment.read'))).toContain('assets')
    // Qualifications after Employment, for See qualifications (ADR 0011).
    expect(visibleTabs(can('competence.qualification.read'))).toEqual(['overview', 'employment', 'qualifications', 'workwear', 'changes'])
  })

  it('opens the tab asked for only when the viewer sees it', () => {
    expect(openTab('assets', ['overview', 'workwear'])).toBe('overview')
    expect(openTab('workwear', ['overview', 'workwear'])).toBe('workwear')
    expect(openTab(undefined, ['overview'])).toBe('overview')
  })
})

describe('needsAttention', () => {
  it('asks to fix qualifications a tightened rule breaks, on their tab', () => {
    const rows = needsAttention(input({ qualificationProblems: 2 }))
    expect(rows).toEqual([{ kind: 'qualifications', tone: 'warning', problems: 2 }])
    expect(tabAttention(rows, 'qualifications')).toBe('warning')
    expect(needsAttention(input({ qualificationProblems: 0 }))).toEqual([])
  })

  it('lists nothing when all is in order', () => {
    expect(needsAttention(input())).toEqual([])
  })

  it('lists items to replace, danger once one is overdue, leaving those already reordered or not due soon', () => {
    expect(kinds(input({ due: [due(), due({ reordered: true }), due({ dueSoon: false })] }))).toEqual(['replace:warning'])
    const rows = needsAttention(input({ due: [due(), due({ overdue: true })] }))
    expect(rows).toMatchObject([{ kind: 'replace', tone: 'danger' }])
    expect(rows[0]?.kind === 'replace' && rows[0].due).toHaveLength(2)
  })

  it('counts the orders waiting to be given and their items', () => {
    const ordered = [item({ orderId: 'o2', quantity: 2 }), item({ orderId: 'o2', key: 'l2' }), item({ orderId: 'o3', key: 'l3' })]
    expect(needsAttention(input({ ordered }))).toEqual([{ kind: 'ordered', tone: 'info', orders: 2, items: 4 }])
  })

  it('names the missing sizes, unless the viewer may not see sizes', () => {
    expect(needsAttention(input({ missing: { clothing: false, shoes: true } }))).toEqual([{ kind: 'sizes', tone: 'warning', clothing: false, shoes: true }])
    expect(needsAttention(input({ missing: null }))).toEqual([])
  })

  it('flags a held asset whose signed copy is missing, not a returned or written-off one', () => {
    const rows = kinds(
      input({
        held: [
          held({ paper_form_signed: true }),
          held({ paper_form_signed: true, signed_copy_uploaded: true }),
          held({ paper_form_signed: true, returned_date: '2026-10-01' }),
          held({ paper_form_signed: true, not_returned_at: '2026-10-01T00:00:00Z' }),
        ],
      }),
    )
    expect(rows).toEqual(['signedCopy:warning'])
  })

  it('for a former employee: what they still hold, not sizes or replacements', () => {
    const rows = kinds(
      input({
        status: 'former',
        due: [due({ overdue: true })],
        missing: { clothing: true, shoes: true },
        held: [held({ paper_form_signed: true }), held({ returned_date: '2026-10-01' })],
      }),
    )
    expect(rows).toEqual(['heldAfterLeaving:danger'])
  })

  it('flags an expired ID document, worst rows first', () => {
    const validity: DocumentValidity[] = [
      { kind: 'passport', issuing_state: 'LTU', expires_on: '2026-12-10' },
      { kind: 'id_card', issuing_state: 'LTU', expires_on: '2026-12-11' },
    ]
    expect(kinds(input({ validity, ordered: [item()], missing: { clothing: false, shoes: true } }))).toEqual(['idExpired:danger', 'sizes:warning', 'ordered:info'])
  })
})

describe('needsAttention: the Migris permit (WARE-73)', () => {
  const approved = (valid_until: string) => ({ submitted_on: '2025-01-10', status: 'approved' as const, responded_on: '2025-02-01', notes: '', valid_until })
  it('warns 60 days before the permit ends, danger once ended, on Person; not once submitted again, nor for a former employee', () => {
    const today = input().today
    const at = (days: number) => new Date(Date.parse(`${today}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10)
    expect(kinds(input({ migris: approved(at(61)) }))).toEqual([])
    expect(kinds(input({ migris: approved(at(60)) }))).toEqual(['migrisPermit:warning'])
    expect(kinds(input({ migris: approved(at(-1)) }))).toEqual(['migrisPermit:danger'])
    expect(kinds(input({ status: 'former', migris: approved(at(-1)) }))).toEqual([])
    expect(kinds(input({ migris: { ...approved(at(10)), status: 'waiting', responded_on: null, submitted_on: today } }))).toEqual([])
    expect(tabAttention(needsAttention(input({ migris: approved(at(-1)) })), 'person')).toBe('danger')
  })
})

describe('tabAttention', () => {
  it('is the worst row the tab puts right, and none for a note', () => {
    const rows = needsAttention(input({ ordered: [item()], missing: { clothing: true, shoes: false }, held: [held({ paper_form_signed: true })] }))
    expect(tabAttention(rows, 'workwear')).toBe('warning')
    expect(tabAttention(rows, 'assets')).toBe('warning')
    expect(tabAttention(needsAttention(input({ ordered: [item()] })), 'workwear')).toBeUndefined()
    expect(tabAttention(rows, 'person')).toBeUndefined()
  })
})
