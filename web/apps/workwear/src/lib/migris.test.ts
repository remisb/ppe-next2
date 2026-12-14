import type { Migris } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { addDays, halfWeeks, migrisAnswered, migrisView, mostUrgentFirst, onMigrisList, waitTone } from './migris'

const sent = (submitted_on: string, more: Partial<Migris> = {}): Migris => ({ submitted_on, status: 'waiting', responded_on: null, notes: '', valid_until: null, ...more })
const approved = (valid_until: string | null): Migris => sent('2025-01-10', { status: 'approved', responded_on: '2025-02-01', valid_until })

describe('halfWeeks and waitTone (Dormantas, WARE-73)', () => {
  it('counts whole half weeks, rounded down, with no upper limit', () => {
    expect([0, 3, 4, 6, 7, 10, 11, 27, 28, 34, 35, 400].map(halfWeeks)).toEqual([0, 0, 0.5, 0.5, 1, 1, 1.5, 3.5, 4, 4.5, 5, 57])
    expect(halfWeeks(-3)).toBe(0)
  })
  it('is green under 4 weeks shown, yellow at 4 and 4.5, red from 5', () => {
    expect([3.5, 4, 4.5, 5, 9].map(waitTone)).toEqual(['green', 'yellow', 'yellow', 'red', 'red'])
  })
})

describe('migrisView', () => {
  const today = '2026-12-14'
  it('shows a candidate not submitted grey, anyone else not submitted nothing', () => {
    expect(migrisView({ status: 'candidate', migris: null }, today)).toEqual({ kind: 'notSubmitted' })
    expect(migrisView({ status: 'employee', migris: null }, today)).toBeNull()
  })
  it('counts the weeks waiting from the submission, and the indicative decision 28 days after it', () => {
    expect(migrisView({ status: 'employee', migris: sent('2026-11-23') }, today)).toEqual({ kind: 'waiting', weeks: 3, tone: 'green', decisionOn: '2026-12-21', lateWeeks: null })
    // Day 28: the decision day itself, not late yet; yellow.
    expect(migrisView({ status: 'candidate', migris: sent('2026-11-16') }, today)).toMatchObject({ weeks: 4, tone: 'yellow', decisionOn: '2026-12-14', lateWeeks: null })
    // Days 29–31 are late by less than half a week; day 35 by 1 week, red.
    expect(migrisView({ status: 'candidate', migris: sent('2026-11-15') }, today)).toMatchObject({ weeks: 4, lateWeeks: 0 })
    expect(migrisView({ status: 'candidate', migris: sent('2026-11-09') }, today)).toMatchObject({ weeks: 5, tone: 'red', lateWeeks: 1 })
  })
  it('keeps waiting until the answer and its day are in; an approved answer with neither shows no tag', () => {
    expect(migrisView({ status: 'employee', migris: sent('2026-12-01', { status: 'approved' }) }, today)?.kind).toBe('waiting')
    expect(migrisView({ status: 'employee', migris: approved(null) }, today)).toBeNull()
    expect(migrisAnswered(approved(null))).toBe(true)
  })
  it('shows a permit ending within 60 days, or ended, until submitted again; never for a former employee', () => {
    expect(migrisView({ status: 'employee', migris: approved('2027-02-13') }, today)).toBeNull()
    expect(migrisView({ status: 'employee', migris: approved('2027-02-12') }, today)).toEqual({ kind: 'ending', validUntil: '2027-02-12', ended: false })
    expect(migrisView({ status: 'employee', migris: approved('2026-12-14') }, today)).toMatchObject({ ended: false })
    expect(migrisView({ status: 'employee', migris: approved('2026-12-13') }, today)).toMatchObject({ ended: true })
    expect(migrisView({ status: 'former', migris: approved('2026-12-13') }, today)).toBeNull()
    // Submitted again for the extension: waiting, the old permit's day kept but not shown as ending.
    expect(migrisView({ status: 'employee', migris: sent('2026-12-10', { valid_until: '2026-12-20' }) }, today)?.kind).toBe('waiting')
  })
})

describe('the Migris tab', () => {
  const today = '2026-12-14'
  it('lists those waiting and the permits ending, the most urgent first', () => {
    const rows = [
      { id: 'waitingLong', status: 'candidate' as const, migris: sent('2026-10-01') },
      { id: 'ending', status: 'employee' as const, migris: approved('2027-01-20') },
      { id: 'waitingNew', status: 'employee' as const, migris: sent('2026-12-10') },
      { id: 'ended', status: 'employee' as const, migris: approved('2026-12-01') },
      { id: 'answered', status: 'employee' as const, migris: approved('2028-01-01') },
    ]
    expect(rows.filter((r) => onMigrisList(r, today)).map((r) => r.id)).toEqual(['waitingLong', 'ending', 'waitingNew', 'ended'])
    expect(mostUrgentFirst(rows.filter((r) => onMigrisList(r, today)), today).map((r) => r.id)).toEqual(['ended', 'ending', 'waitingLong', 'waitingNew'])
  })
  it('adds days on the calendar', () => {
    expect(addDays('2026-02-20', 28)).toBe('2026-03-20')
  })
})
