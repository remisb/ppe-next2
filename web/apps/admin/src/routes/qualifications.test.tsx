import type { Topology } from '@ppe/api-client'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, describe, expect, it } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }
import { setLanguage } from '@/i18n'

import { Outline, Preview } from './qualifications'

const seed = seedJSON as Topology
const text = (html: string) => html.replace(/<[^>]+>/g, '').replace(/&gt;/g, '>').replace(/&#x27;/g, "'")

afterAll(() => setLanguage('en'))

describe('the qualifications topology screen', () => {
  it('lists each group with its rule, what opens it, what its tags open and where a shared tag also sits', () => {
    const out = text(renderToStaticMarkup(<Outline topology={seed} />))
    expect(out).toContain('Positions· Many · top levelpositions')
    expect(out).toContain('Opened by Pipefitter, Steel Fitter: filled in separately under each')
    expect(out).toContain('→ Work Type, Level, Steel Fitter Skills')
    expect(out).toContain('(also in Process)')
    expect(out).toContain('(also in Methods)')
    expect(out).toContain('Welding Capability· Many · top level · record, added any number of times')
    expect(out).toContain('Process· One, required')
    expect(out).toContain('Methods· Many, at least 1')
    expect(out).toContain('Reads isometric drawings.')
  })

  it('previews an empty card, saving nothing', () => {
    const out = text(renderToStaticMarkup(<Preview topology={seed} />))
    expect(out).toContain('Card preview')
    expect(out).toContain('No position recorded. You can still save.')
    expect(out).toContain('No qualifications recorded.')
  })

  it('speaks Russian, a label with no translation in English', () => {
    setLanguage('ru')
    const out = text(renderToStaticMarkup(<Outline topology={seed} />))
    expect(out).toContain('Открывают:')
    expect(out).toContain('HVAC')
  })
})
