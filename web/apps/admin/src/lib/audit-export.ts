import { isoDay } from '@ppe/ui/lib/dates'

/**
 * The days the Audit log's Export offers at first: the filter's own, else the
 * last 30 ending today. Days are the organisation's calendar (its timezone),
 * as the API reads them; the browser's own would be a day off around midnight
 * wherever the two differ (a browser on UTC, the organisation in Vilnius).
 */
export function exportDays(filter: { from?: string; to?: string }, now: Date, timeZone: string | undefined): { from: string; to: string } {
  return {
    from: filter.from ?? isoDay(new Date(now.getTime() - 29 * 86_400_000), timeZone),
    to: filter.to ?? isoDay(now, timeZone),
  }
}
