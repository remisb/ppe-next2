import type { Migris } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { migrisAnswered, oldestSubmissionFirst, onMigrisList, showsMigrisTag } from './migris'

const sent = (submitted_on: string, more: Partial<Migris> = {}): Migris => ({ submitted_on, status: 'waiting', responded_on: null, notes: '', ...more })

describe('showsMigrisTag', () => {
  it('shows for a candidate always, for anyone else once submitted (WARE-72)', () => {
    expect(showsMigrisTag({ status: 'candidate', migris: null })).toBe(true)
    expect(showsMigrisTag({ status: 'employee', migris: null })).toBe(false)
    expect(showsMigrisTag({ status: 'former', migris: null })).toBe(false)
    expect(showsMigrisTag({ status: 'employee', migris: sent('2026-12-01') })).toBe(true)
    expect(showsMigrisTag({ status: 'former', migris: sent('2026-12-01', { status: 'approved', responded_on: '2026-12-10' }) })).toBe(true)
  })
})

describe('onMigrisList', () => {
  it('keeps a person until the answer is in: approved or rejected, and its day', () => {
    expect(onMigrisList({ migris: null })).toBe(false)
    expect(onMigrisList({ migris: sent('2026-12-01') })).toBe(true)
    expect(onMigrisList({ migris: sent('2026-12-01', { responded_on: '2026-12-05' }) })).toBe(true)
    expect(onMigrisList({ migris: sent('2026-12-01', { status: 'approved' }) })).toBe(true)
    expect(onMigrisList({ migris: sent('2026-12-01', { status: 'rejected', responded_on: '2026-12-05' }) })).toBe(false)
    expect(migrisAnswered(sent('2026-12-01', { status: 'approved', responded_on: '2026-12-05' }))).toBe(true)
  })
})

describe('oldestSubmissionFirst', () => {
  it('puts the longest waiting first', () => {
    const rows = [{ id: 'b', migris: sent('2026-12-05') }, { id: 'a', migris: sent('2026-11-20') }, { id: 'c', migris: sent('2026-12-10') }]
    expect(oldestSubmissionFirst(rows).map((r) => r.id)).toEqual(['a', 'b', 'c'])
  })
})
