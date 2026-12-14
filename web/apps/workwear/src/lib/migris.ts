/**
 * Migris's rules for the staff app (WARE-70, WARE-72, WARE-73; spec
 * employee-service.md, "Migris"): what the Migris tag says, who is on the
 * Employees list's Migris tab and in what order, and when a permit is ending.
 * They read what a reader of the profile sees (without it Migris is null) and
 * today, YYYY-MM-DD in the organisation's time zone, so the weeks change at
 * its midnight.
 */
import type { Employee, Migris } from '@ppe/api-client'

/** Dormantas's indicative decision: the submission day + 28 calendar days. */
export const DECISION_DAYS = 28
/** How long before the permit's valid until day it is shown as ending. */
export const ENDING_DAYS = 60

/** The colour of a waiting submission's tag: under 4 weeks shown green, 4 and 4.5 yellow, from 5 red. */
export type WaitTone = 'green' | 'yellow' | 'red'

/** What the Migris tag says about a person, or null for no tag. */
export type MigrisView =
  /** A candidate not submitted: the grey tag. */
  | { kind: 'notSubmitted' }
  /**
   * Submitted, the answer not in: the weeks waiting in 0.5 steps, rounded down;
   * the indicative decision day; once past it, the weeks late in the same steps.
   */
  | { kind: 'waiting'; weeks: number; tone: WaitTone; decisionOn: string; lateWeeks: number | null }
  /** Answered, and the permit ends within ENDING_DAYS or has ended, not submitted again since. */
  | { kind: 'ending'; validUntil: string; ended: boolean }

/** Days from a to b (YYYY-MM-DD), counted on the calendar. */
export function daysBetween(a: string, b: string): number {
  return Math.round((Date.parse(`${b}T00:00:00Z`) - Date.parse(`${a}T00:00:00Z`)) / 86_400_000)
}

/** day + n calendar days, YYYY-MM-DD. */
export function addDays(day: string, n: number): string {
  return new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10)
}

/** Whole half weeks in days, rounded down: 0, 0.5, 1, 1.5, … with no upper limit; a day ahead counts as 0. */
export function halfWeeks(days: number): number {
  return Math.floor((Math.max(0, days) * 2) / 7) / 2
}

/** The tag's colour by the weeks shown (WARE-73). */
export function waitTone(weeks: number): WaitTone {
  return weeks < 4 ? 'green' : weeks < 5 ? 'yellow' : 'red'
}

/**
 * Whether Migris's answer is in: approved or rejected, with the day it came.
 * Until both are recorded the person is waiting.
 */
export function migrisAnswered(m: Migris): boolean {
  return m.status !== 'waiting' && m.responded_on !== null
}

/**
 * The person's Migris as the tag shows it: a candidate not submitted grey;
 * waiting, its weeks; answered, nothing, unless the permit ends within
 * ENDING_DAYS or has ended (not for a former employee).
 */
export function migrisView(e: Pick<Employee, 'status' | 'migris'>, today: string): MigrisView | null {
  const m = e.migris
  if (!m) return e.status === 'candidate' ? { kind: 'notSubmitted' } : null
  if (!migrisAnswered(m)) {
    const weeks = halfWeeks(daysBetween(m.submitted_on, today))
    const decisionOn = addDays(m.submitted_on, DECISION_DAYS)
    const late = daysBetween(decisionOn, today)
    return { kind: 'waiting', weeks, tone: waitTone(weeks), decisionOn, lateWeeks: late > 0 ? halfWeeks(late) : null }
  }
  if (m.valid_until && e.status !== 'former' && daysBetween(today, m.valid_until) <= ENDING_DAYS) {
    return { kind: 'ending', validUntil: m.valid_until, ended: today > m.valid_until }
  }
  return null
}

/** Whether the person is on the Migris tab: waiting for the answer, or their permit ending. */
export function onMigrisList(e: Pick<Employee, 'status' | 'migris'>, today: string): boolean {
  const v = migrisView(e, today)
  return v?.kind === 'waiting' || v?.kind === 'ending'
}

/**
 * The Migris tab's order, the most urgent first: permits ending, the soonest
 * end first, then those waiting, the oldest submission first.
 */
export function mostUrgentFirst<T extends Pick<Employee, 'status' | 'migris'>>(rows: readonly T[], today: string): T[] {
  const key = (e: T): string => {
    const v = migrisView(e, today)
    return v?.kind === 'ending' ? `0${v.validUntil}` : `1${e.migris?.submitted_on ?? ''}`
  }
  return [...rows].sort((a, b) => key(a).localeCompare(key(b)))
}
