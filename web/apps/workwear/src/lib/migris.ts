/**
 * Migris's rules for the staff app (WARE-70, WARE-72; spec employee-service.md,
 * "Migris"): when a person shows the Migris tag, and who is on the Employees
 * list's Migris tab. Both read what a reader of the profile sees: without it
 * Migris is null.
 */
import type { Employee, Migris } from '@ppe/api-client'

/**
 * Whether the person shows the Migris tag: a candidate always (grey until
 * submitted), anyone else once submitted, so the list is not full of grey tags.
 */
export function showsMigrisTag(e: Pick<Employee, 'status' | 'migris'>): boolean {
  return e.status === 'candidate' || e.migris !== null
}

/**
 * Whether Migris's answer is in: approved or rejected, with the day it came.
 * Until both are recorded the person stays on the Migris tab.
 */
export function migrisAnswered(m: Migris): boolean {
  return m.status !== 'waiting' && m.responded_on !== null
}

/** Whether the person is on the Migris tab: submitted, and the answer not in yet. */
export function onMigrisList(e: Pick<Employee, 'migris'>): boolean {
  return e.migris !== null && !migrisAnswered(e.migris)
}

/** The Migris tab's order: the oldest submission first, the longest waiting at the top. */
export function oldestSubmissionFirst<T extends Pick<Employee, 'migris'>>(rows: readonly T[]): T[] {
  return [...rows].sort((a, b) => (a.migris?.submitted_on ?? '').localeCompare(b.migris?.submitted_on ?? ''))
}
