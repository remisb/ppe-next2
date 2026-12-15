import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { filterSections, matchesFilter, noFilter, sharedOutsideRecords } from './filter.ts'

const seed = seedJSON as Topology
const pf: TopologyHolding = { path: 'positions', tag: 'pipefitter', role: 'main' }
const tackWelder = (method: string): TopologyHolding[] => [
  pf,
  { path: 'positions/pipefitter/pf_skills', tag: 'tack_welding' },
  { path: 'positions/pipefitter/pf_skills/tack_welding/methods', tag: method },
]
const record = (id: string, process: string, scope: string, material?: string): TopologyHolding[] => [
  { path: 'welding/process', tag: process, record: id },
  { path: 'welding/scope', tag: scope, record: id },
  ...(material ? [{ path: 'welding/material', tag: material, record: id }] : []),
]
const hydraulics: TopologyHolding[] = [{ path: 'other/systems', tag: 'hydraulics' }]

describe('matchesFilter', () => {
  test('no filter passes everyone', () => {
    expect(matchesFilter(seed, [], noFilter)).toBe(true)
  })

  test('MIG/MAG finds holders under Tack Welding Methods and under any Welding Capability record', () => {
    const f = { tags: ['mig_mag'], welding: [] }
    expect(matchesFilter(seed, tackWelder('mig_mag'), f)).toBe(true)
    expect(matchesFilter(seed, record('r1', 'mig_mag', 'pipe'), f)).toBe(true)
    expect(matchesFilter(seed, tackWelder('mma'), f)).toBe(false)
  })

  test('TIG + Stainless finds only one record holding both; Hydraulics added is OR', () => {
    const f = { tags: [], welding: ['tig', 'stainless'] }
    const oneRecord = record('r1', 'tig', 'plate', 'stainless')
    const split = [...record('r1', 'tig', 'plate'), ...record('r2', 'mma', 'pipe', 'stainless')]
    const tackTigAndStainlessRecord = [...tackWelder('tig'), ...record('r2', 'mma', 'pipe', 'stainless')]
    expect(matchesFilter(seed, oneRecord, f)).toBe(true)
    expect(matchesFilter(seed, split, f)).toBe(false)
    expect(matchesFilter(seed, tackTigAndStainlessRecord, f)).toBe(false)
    expect(matchesFilter(seed, hydraulics, f)).toBe(false)
    expect(matchesFilter(seed, hydraulics, { ...f, tags: ['hydraulics'] })).toBe(true)
    expect(matchesFilter(seed, split, { ...f, tags: ['hydraulics'] })).toBe(false)
  })

  test('welding tags that are all shared also match under Methods; one that is not, only in a record', () => {
    expect(matchesFilter(seed, tackWelder('tig'), { tags: [], welding: ['tig'] })).toBe(true)
    expect(matchesFilter(seed, tackWelder('tig'), { tags: [], welding: ['tig', 'pipe'] })).toBe(false)
    expect(sharedOutsideRecords(seed, 'mma')).toBe(true)
    expect(sharedOutsideRecords(seed, 'stainless')).toBe(false)
  })

  test('a retired tag still filters the people who hold it', () => {
    const retired: Topology = { ...seed, tags: seed.tags.map((tg) => (tg.code === 'plastic' ? { ...tg, retired: true } : tg)) }
    expect(matchesFilter(retired, record('r1', 'mig_mag', 'pipe', 'plastic'), { tags: [], welding: ['plastic'] })).toBe(true)
  })
})

describe('filterSections', () => {
  test('each top-level group with its groups once, in card order; Welding Capability a record section', () => {
    const s = filterSections(seed)
    expect(s.map((x) => [x.group.code, x.record])).toEqual([
      ['positions', false],
      ['welding', true],
      ['other', false],
    ])
    expect(s[0]?.groups.map((g) => g.group.code)).toEqual(['positions', 'level', 'pf_skills', 'methods', 'work_type', 'sf_skills'])
    expect(s[1]?.groups.map((g) => g.group.code)).toEqual(['process', 'scope', 'material'])
    expect(s[2]?.groups.map((g) => g.group.code)).toEqual(['cutting', 'systems', 'pipes', 'driving', 'leadership'])
  })
})
