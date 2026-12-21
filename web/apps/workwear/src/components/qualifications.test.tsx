import type { QualificationsView, Topology } from '@ppe/api-client'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, describe, expect, it } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }
import { setLanguage } from '@/i18n'

import { type QualificationsEdit, QualificationsSection } from './qualifications'

const topology = seedJSON as Topology
const card = (over: Partial<QualificationsView> = {}): QualificationsView => ({
  employee_id: 'e1',
  holdings: [],
  topology_version: 1,
  updated_at: null,
  updated_by_user_id: null,
  latest_version: 1,
  problems: [],
  warnings: [],
  ...over,
})

/** A manager's edit, not started. */
const notEditing: QualificationsEdit = {
  editing: false,
  start: () => {},
  cancel: () => {},
  topology,
  draft: { holdings: [], order: [] },
  saved: { holdings: [], order: [] },
  setDraft: () => {},
  problems: [],
  warnings: [],
  shown: false,
  changedTo: undefined,
  failure: undefined,
  busy: false,
  save: async () => {},
}

afterAll(() => setLanguage('en'))

describe('QualificationsSection', () => {
  it('shows the compact lines, Main first, and the amber warning', () => {
    const html = renderToStaticMarkup(
      <QualificationsSection
        data={{
          topology,
          card: card({
            holdings: [
              { path: 'positions', tag: 'welder', role: 'additional' },
              { path: 'positions', tag: 'pipefitter', role: 'main' },
              { path: 'positions/pipefitter/level', tag: 'l1' },
            ],
            warnings: [{ code: 'welder_without_welding', path: 'positions', tag: 'welder' }],
          }),
        }}
        error={undefined}
      />,
    )
    expect(html.indexOf('Pipefitter · Main — Level 1st')).toBeLessThan(html.indexOf('Welder · Additional'))
    expect(html).toContain('A Welder has no Welding Capability recorded. You can still save.')
    expect(html).not.toContain('Edit Qualifications')
  })

  it('says when nothing is recorded, offers Edit to a manager, and asks to fix a card a newer rule breaks', () => {
    const html = renderToStaticMarkup(
      <QualificationsSection data={{ topology, card: card({ problems: [{ code: 'too_many', path: 'welding/material', record: 'r1' }] }) }} error={undefined} edit={notEditing} />,
    )
    expect(html).toContain('No qualifications recorded.')
    expect(html).toContain('aria-label="Edit Qualifications…"')
    expect(html).toContain('The qualifications break a rule changed since they were saved.')
  })

  it('speaks Lithuanian, a missing label in English', () => {
    setLanguage('lt')
    const html = renderToStaticMarkup(
      <QualificationsSection data={{ topology, card: card({ holdings: [{ path: 'positions', tag: 'hvac', role: 'main' }] }) }} error={undefined} />,
    )
    expect(html).toContain('HVAC · Pagrindinė')
    expect(html).toContain('Kvalifikacijos')
  })
})
