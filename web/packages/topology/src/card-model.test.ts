import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { buildCard, compactLines, draftFindings, matchSuggestions, removeRecord, setRole, suggest, toggle } from './card-model.ts'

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

describe('suggestions', () => {
  const positionPart = (hs: readonly TopologyHolding[], tag: string) => buildCard(seed, hs)[0]?.node?.options.find((o) => o.tag.code === tag)?.opens ?? []
  const listed = (s: ReturnType<typeof suggest>) => s.choices.map((c) => `${c.trail.join(' › ')}: ${c.tag.code}${c.record ? `@${c.record}` : ''}${c.required ? '!' : ''}`)

  test("each position offers only its own groups' tags, at its own paths", () => {
    let hs = toggle(seed, [], 'positions', 'pipefitter')
    hs = toggle(seed, hs, 'positions', 'steel_fitter')
    const pipe = suggest(positionPart(hs, 'pipefitter'), 'en')
    expect(listed(pipe)).toEqual(['Level: l1', 'Level: l15', 'Level: l2', 'Pipefitter Skills: isometric', 'Pipefitter Skills: tack_welding'])
    expect(new Set(pipe.choices.map((c) => c.path))).toEqual(new Set(['positions/pipefitter/level', 'positions/pipefitter/pf_skills']))
    const steel = suggest(positionPart(hs, 'steel_fitter'), 'en')
    expect(steel.choices.map((c) => c.tag.code)).toEqual(['repair', 'newbuild', 'construction', 'l1', 'l15', 'l2', 'drawings'])
    expect(steel.choices.every((c) => c.path.startsWith('positions/steel_fitter/'))).toBe(true)
    // A position that opens nothing offers nothing.
    expect(suggest(positionPart(toggle(seed, hs, 'positions', 'welder'), 'welder'), 'en')).toEqual({ choices: [], needed: [] })
  })

  test("a held tag's required group comes first and is needed; a group of one offers its other tags as replacements", () => {
    let hs = toggle(seed, [], 'positions', 'pipefitter')
    hs = toggle(seed, hs, 'positions/pipefitter/pf_skills', 'tack_welding')
    hs = toggle(seed, hs, 'positions/pipefitter/level', 'l1')
    const s = suggest(positionPart(hs, 'pipefitter'), 'en')
    expect(listed(s)).toEqual([
      'Pipefitter Skills › Tack Welding › Methods: mma!',
      'Pipefitter Skills › Tack Welding › Methods: mig_mag!',
      'Pipefitter Skills › Tack Welding › Methods: tig!',
      'Level: l15',
      'Level: l2',
      'Pipefitter Skills: isometric',
    ])
    expect(s.needed).toEqual([['Pipefitter Skills', 'Tack Welding', 'Methods']])
    const done = suggest(positionPart(toggle(seed, hs, 'positions/pipefitter/pf_skills/tack_welding/methods', 'tig'), 'pipefitter'), 'en')
    expect(done.needed).toEqual([])
    expect(done.choices.map((c) => `${c.tag.code}${c.replaces ? ` for ${c.replaces.code}` : ''}`)).toEqual(['l15 for l1', 'l2 for l1', 'isometric', 'mma', 'mig_mag'])
  })

  test('each Welding Capability record offers its own, by record; retired tags are never offered', () => {
    const retired: Topology = { ...seed, tags: seed.tags.map((tg) => (tg.code === 'plastic' ? { ...tg, retired: true } : tg)) }
    const hs = [
      { path: 'welding/process', tag: 'tig', record: 'r1' },
      { path: 'welding/material', tag: 'plastic', record: 'r1' },
    ]
    const records = buildCard(retired, hs, ['r2'])[1]?.records ?? []
    const r1 = suggest(records[0]?.node.children ?? [], 'en')
    const r2 = suggest(records[1]?.node.children ?? [], 'en')
    expect(listed(r1)).toEqual([
      'Scope: plate@r1!',
      'Scope: pipe@r1!',
      'Process: mig_mag@r1',
      'Process: mma@r1',
      'Material: black@r1',
      'Material: stainless@r1',
      'Material: cunife@r1',
      'Material: aluminum@r1',
    ])
    expect(r2.needed).toEqual([['Process'], ['Scope']])
    expect(r2.choices.slice(0, 3).map((c) => `${c.path}:${c.tag.code}@${c.record}`)).toEqual(['welding/process:mig_mag@r2', 'welding/process:tig@r2', 'welding/process:mma@r2'])
    expect(r2.choices.some((c) => c.tag.code === 'plastic')).toBe(false)
  })

  test('typing matches a label in any language, the code, or a group on the way', () => {
    const hs = toggle(seed, [], 'positions', 'steel_fitter')
    const s = suggest(positionPart(hs, 'steel_fitter'), 'en').choices
    expect(matchSuggestions(s, '').length).toBe(s.length)
    expect(matchSuggestions(s, ' LEVEL ').map((c) => c.tag.code)).toEqual(['l1', 'l15', 'l2'])
    expect(matchSuggestions(s, 'constr').map((c) => c.tag.code)).toEqual(['construction'])
    expect(matchSuggestions(s, 'newbuild').map((c) => c.tag.code)).toEqual(['newbuild'])
    expect(matchSuggestions(s, 'zzz')).toEqual([])
  })
})
