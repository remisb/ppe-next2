import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { filterSections, matchesFilter, matchesPickerFilter, noFilter, noPickerFilter, type PickerFilter, pickerConditions, sharedOutsideRecords } from './filter.ts'
import { normalize } from './picker.ts'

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

describe('the picker as a filter (WARE-90)', () => {
  const person = (...hs: TopologyHolding[]) => hs
  const pipefitter1st = person({ path: 'positions', tag: 'pipefitter', role: 'main' }, { path: 'positions/pipefitter/level', tag: 'l1' })
  const steel1st = person({ path: 'positions', tag: 'steel_fitter', role: 'main' }, { path: 'positions/steel_fitter/level', tag: 'l1' })
  const welder = person(
    { path: 'welding/process', tag: 'tig', record: 'a' },
    { path: 'welding/scope', tag: 'pipe', record: 'a' },
    { path: 'welding/process', tag: 'mma', record: 'b' },
    { path: 'welding/material', tag: 'stainless', record: 'b' },
    { path: 'other/systems', tag: 'hydraulics' },
  )
  const filter = (join: 'or' | 'and', ...holdings: TopologyHolding[]): PickerFilter => ({ join, draft: normalize({ holdings, order: [] }) })

  test('no card passes everyone', () => {
    expect(matchesPickerFilter(seed, [], noPickerFilter)).toBe(true)
  })

  test('a position card: the position with its tags at their paths, so Level 1st under Pipefitter is not Steel Fitter\'s', () => {
    const f = filter('or', { path: 'positions', tag: 'pipefitter' }, { path: 'positions/pipefitter/level', tag: 'l1' })
    expect(pickerConditions(seed, f)).toEqual([{ holdings: [{ path: 'positions', tag: 'pipefitter' }, { path: 'positions/pipefitter/level', tag: 'l1' }] }])
    expect(matchesPickerFilter(seed, pipefitter1st, f)).toBe(true)
    expect(matchesPickerFilter(seed, steel1st, f)).toBe(false)
  })

  test('a welding card: one record holding all its tags', () => {
    const tigStainless = filter('or', { path: 'welding/process', tag: 'tig', record: 'x' }, { path: 'welding/material', tag: 'stainless', record: 'x' })
    expect(matchesPickerFilter(seed, welder, tigStainless)).toBe(false)
    const mmaStainless = filter('or', { path: 'welding/process', tag: 'mma', record: 'x' }, { path: 'welding/material', tag: 'stainless', record: 'x' })
    expect(matchesPickerFilter(seed, welder, mmaStainless)).toBe(true)
  })

  test('OR passes any card; AND needs every card; each Other Skills tag is a condition of its own', () => {
    const cards: TopologyHolding[] = [
      { path: 'positions', tag: 'pipefitter' },
      { path: 'welding/process', tag: 'tig', record: 'x' },
      { path: 'other/systems', tag: 'hydraulics' },
      { path: 'other/driving', tag: 'driving' },
    ]
    expect(pickerConditions(seed, filter('or', ...cards))).toHaveLength(4)
    expect(matchesPickerFilter(seed, welder, filter('or', ...cards))).toBe(true)
    expect(matchesPickerFilter(seed, welder, filter('and', ...cards))).toBe(false)
    expect(matchesPickerFilter(seed, [...welder, { path: 'positions', tag: 'pipefitter', role: 'main' }, { path: 'other/driving', tag: 'driving' }], filter('and', ...cards))).toBe(true)
  })
})
