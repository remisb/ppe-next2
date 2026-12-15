import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { buildCard, compactLines, draftFindings, removeRecord, setRole, toggle } from './card-model.ts'

const seed = seedJSON as Topology
const words = { main: 'Main', additional: 'Additional' }
const keys = (hs: readonly TopologyHolding[]) => hs.map((h) => `${h.path}:${h.tag}${h.record ? `@${h.record}` : ''}${h.role ? `(${h.role})` : ''}`).sort()

describe('choosing', () => {
  test('a Level per position; removing Steel Fitter takes only its Level, Work Type and Skills', () => {
    let hs = toggle(seed, [], 'positions', 'pipefitter')
    hs = toggle(seed, hs, 'positions', 'steel_fitter')
    hs = toggle(seed, hs, 'positions/pipefitter/level', 'l1')
    hs = toggle(seed, hs, 'positions/steel_fitter/level', 'l2')
    hs = toggle(seed, hs, 'positions/steel_fitter/work_type', 'construction')
    hs = toggle(seed, hs, 'positions/steel_fitter/sf_skills', 'drawings')
    expect(keys(hs)).toEqual(
      keys([
        { path: 'positions', tag: 'pipefitter', role: 'main' },
        { path: 'positions', tag: 'steel_fitter', role: 'additional' },
        { path: 'positions/pipefitter/level', tag: 'l1' },
        { path: 'positions/steel_fitter/level', tag: 'l2' },
        { path: 'positions/steel_fitter/work_type', tag: 'construction' },
        { path: 'positions/steel_fitter/sf_skills', tag: 'drawings' },
      ]),
    )
    expect(keys(setRole(hs, 'steel_fitter', null))).toEqual(
      keys([
        { path: 'positions', tag: 'pipefitter', role: 'main' },
        { path: 'positions/pipefitter/level', tag: 'l1' },
      ]),
    )
  })

  test('removing Tack Welding takes its Methods', () => {
    let hs = toggle(seed, [], 'positions', 'pipefitter')
    hs = toggle(seed, hs, 'positions/pipefitter/pf_skills', 'tack_welding')
    hs = toggle(seed, hs, 'positions/pipefitter/pf_skills/tack_welding/methods', 'mma')
    hs = toggle(seed, hs, 'positions/pipefitter/pf_skills', 'isometric')
    hs = toggle(seed, hs, 'positions/pipefitter/pf_skills', 'tack_welding')
    expect(keys(hs)).toEqual(keys([{ path: 'positions', tag: 'pipefitter', role: 'main' }, { path: 'positions/pipefitter/pf_skills', tag: 'isometric' }]))
  })

  test('a group of one replaces its choice; Main moves and the earlier one becomes Additional', () => {
    let hs = toggle(seed, [], 'positions', 'pipefitter')
    hs = toggle(seed, hs, 'positions/pipefitter/level', 'l1')
    hs = toggle(seed, hs, 'positions/pipefitter/level', 'l2')
    expect(hs.filter((h) => h.path === 'positions/pipefitter/level').map((h) => h.tag)).toEqual(['l2'])
    hs = setRole(hs, 'welder', 'main')
    expect(keys(hs.filter((h) => h.path === 'positions'))).toEqual(keys([{ path: 'positions', tag: 'pipefitter', role: 'additional' }, { path: 'positions', tag: 'welder', role: 'main' }]))
  })

  test('a record: its choices together, removed together, and a new empty one asks for Process and Scope', () => {
    let hs = toggle(seed, [], 'welding/process', 'tig', 'r1')
    hs = toggle(seed, hs, 'welding/scope', 'plate', 'r1')
    hs = toggle(seed, hs, 'welding/process', 'mma', 'r1')
    expect(hs.filter((h) => h.path === 'welding/process').map((h) => h.tag)).toEqual(['mma'])
    const draft = draftFindings(seed, hs, [], ['r1', 'r2'])
    expect(draft.problems).toEqual(
      expect.arrayContaining([
        { code: 'too_few', path: 'welding/process', record: 'r2' },
        { code: 'too_few', path: 'welding/scope', record: 'r2' },
      ]),
    )
    expect(removeRecord(hs, 'r1')).toEqual([])
  })
})

describe('the card', () => {
  test('a position shows only the groups it opens, Work Type before Level; a retired tag only where held', () => {
    const hs: TopologyHolding[] = [
      { path: 'positions', tag: 'steel_fitter', role: 'main' },
      { path: 'welding/material', tag: 'plastic', record: 'r1' },
    ]
    const retired: Topology = { ...seed, tags: seed.tags.map((tg) => (tg.code === 'plastic' || tg.code === 'black' ? { ...tg, retired: true } : tg)) }
    const card = buildCard(retired, hs, ['r2'])
    expect(card.map((c) => c.group.code)).toEqual(['positions', 'welding', 'other'])
    const steel = card[0]?.node?.options.find((o) => o.tag.code === 'steel_fitter')
    expect(steel?.opens.map((g) => g.group.code)).toEqual(['work_type', 'level', 'sf_skills'])
    expect(card[0]?.node?.options.find((o) => o.tag.code === 'pipefitter')?.opens).toEqual([])
    const records = card[1]?.records ?? []
    expect(records.map((r) => r.id)).toEqual(['r1', 'r2'])
    const material = (id: string) => records.find((r) => r.id === id)?.node.children.find((c) => c.group.code === 'material')
    expect(material('r1')?.options.map((o) => o.tag.code)).toContain('plastic')
    expect(material('r2')?.options.map((o) => o.tag.code)).not.toContain('plastic')
    expect(material('r1')?.options.map((o) => o.tag.code)).not.toContain('black')
  })

  test('the compact line, as the handoff writes it', () => {
    const hs: TopologyHolding[] = [
      { path: 'positions', tag: 'steel_fitter', role: 'additional' },
      { path: 'positions', tag: 'pipefitter', role: 'main' },
      { path: 'positions/pipefitter/pf_skills', tag: 'tack_welding' },
      { path: 'positions/pipefitter/pf_skills/tack_welding/methods', tag: 'mma' },
      { path: 'positions/steel_fitter/work_type', tag: 'construction' },
      { path: 'positions/steel_fitter/level', tag: 'l1' },
      { path: 'welding/process', tag: 'mig_mag', record: 'r1' },
      { path: 'welding/scope', tag: 'pipe', record: 'r1' },
      { path: 'welding/material', tag: 'black', record: 'r1' },
      { path: 'other/cutting', tag: 'gas_torch' },
      { path: 'other/systems', tag: 'hydraulics' },
      { path: 'other/driving', tag: 'driving' },
    ]
    expect(compactLines(seed, hs, 'en', words)).toEqual([
      'Pipefitter · Main — Tack Welding: MMA',
      'Steel Fitter · Additional — Construction · Level 1st',
      'Welding Capability — MIG/MAG · Pipe · Black',
      'Other Skills — Gas Torch · Hydraulics · Driving',
    ])
    expect(compactLines(seed, [], 'en', words)).toEqual([])
  })
})
