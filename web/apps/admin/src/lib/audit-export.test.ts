import { describe, expect, it } from 'vitest'

import { exportDays } from './audit-export'

describe('exportDays', () => {
  // 22:06 UTC on 15 December is 00:06 on the 16th in Vilnius: the day the API reads events by.
  const justAfterMidnight = new Date('2026-12-15T22:06:00Z')

  it('ends on today in the organisation’s calendar, not the browser’s', () => {
    expect(exportDays({}, justAfterMidnight, 'Europe/Vilnius')).toEqual({ from: '2026-11-17', to: '2026-12-16' })
    expect(exportDays({}, justAfterMidnight, 'UTC')).toEqual({ from: '2026-11-16', to: '2026-12-15' })
  })

  it('keeps the filter’s own days', () => {
    expect(exportDays({ from: '2026-12-01', to: '2026-12-10' }, justAfterMidnight, 'Europe/Vilnius')).toEqual({ from: '2026-12-01', to: '2026-12-10' })
    expect(exportDays({ from: '2026-12-01' }, justAfterMidnight, 'Europe/Vilnius')).toEqual({ from: '2026-12-01', to: '2026-12-16' })
  })
})
