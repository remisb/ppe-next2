import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { validate } from './card.ts'
import { draftOf, matchGroups, movePosition, pick, placePosition, type PickerContext, type PickerDraft, type PickerOption, pickerCards, pickerNeeded, pickerOptions, removeCard, removeChip } from './picker.ts'

const seed = seedJSON as Topology
const empty: PickerDraft = { holdings: [], order: [] }
const keys = (hs: readonly TopologyHolding[]) => hs.map((h) => `${h.path}:${h.tag}${h.record ? `@${h.record}` : ''}${h.role ? `(${h.role})` : ''}`).sort()
const listed = (os: readonly PickerOption[]) => os.map((o) => `${o.trail.join(' › ')}: ${o.tag.code}${o.required ? '!' : ''}${o.replaces ? ` (for ${o.replaces.code})` : ''}`)

/** Chooses the option for tag in ctx, as the box would. */
function choose(d: PickerDraft, ctx: PickerContext, tag: string, record = 'r-new') {
  const o = pickerOptions(seed, d, ctx, 'en').find((x) => x.tag.code === tag)
  if (!o) throw new Error(`${tag} not offered in ${JSON.stringify(ctx)}`)
  return pick(seed, d, o, ctx, record)
}

describe('the picker', () => {
  test('positions: the first is Main; each card offers only its own tags; removing one keeps the others and promotes the next', () => {
    let r = choose(empty, { kind: 'group', group: 'positions' }, 'pipefitter')
    expect(r.context).toEqual({ kind: 'position', tag: 'pipefitter' })
    expect(listed(pickerOptions(seed, r.draft, r.context, 'en'))).toEqual([
      'Pipefitter › Level: l1',
      'Pipefitter › Level: l15',
      'Pipefitter › Level: l2',
      'Pipefitter › Pipefitter Skills: isometric',
      'Pipefitter › Pipefitter Skills: tack_welding',
    ])
    let d = choose(r.draft, r.context, 'l1').draft
    r = choose(d, { kind: 'group', group: 'positions' }, 'steel_fitter')
    d = choose(r.draft, r.context, 'construction').draft
    expect(keys(d.holdings)).toEqual(
      keys([
        { path: 'positions', tag: 'pipefitter', role: 'main' },
        { path: 'positions', tag: 'steel_fitter', role: 'additional' },
        { path: 'positions/pipefitter/level', tag: 'l1' },
        { path: 'positions/steel_fitter/work_type', tag: 'construction' },
      ]),
    )
    expect(pickerOptions(seed, d, { kind: 'position', tag: 'steel_fitter' }, 'en').every((o) => o.path.startsWith('positions/steel_fitter/'))).toBe(true)
    // Moving Steel Fitter up makes it Main, Pipefitter Additional.
    d = movePosition(d, 'steel_fitter', -1)
    expect(d.order).toEqual(['steel_fitter', 'pipefitter'])
    expect(pickerCards(seed, d, 'en').map((c) => `${c.title} ${c.role}`)).toEqual(['Steel Fitter main', 'Pipefitter additional'])
    expect(movePosition(d, 'steel_fitter', -1)).toBe(d)
    // Dragged onto the first, Pipefitter is Main again; dropped back, Steel Fitter.
    expect(placePosition(d, 'pipefitter', 'steel_fitter').order).toEqual(['pipefitter', 'steel_fitter'])
    expect(placePosition(placePosition(d, 'pipefitter', 'steel_fitter'), 'pipefitter', 'steel_fitter').order).toEqual(['steel_fitter', 'pipefitter'])
    // Removing Main takes only its own choices; Pipefitter becomes Main.
    const steel = pickerCards(seed, d, 'en')[0]
    if (!steel) throw new Error('no card')
    d = removeCard(d, steel)
    expect(keys(d.holdings)).toEqual(keys([{ path: 'positions', tag: 'pipefitter', role: 'main' }, { path: 'positions/pipefitter/level', tag: 'l1' }]))
    expect(validate(seed, d.holdings).problems).toEqual([])
  })

  test('a group of one offers its other tags as replacements; a chip taken away takes what is under it', () => {
    let d = choose(empty, { kind: 'group', group: 'positions' }, 'pipefitter').draft
    const ctx: PickerContext = { kind: 'position', tag: 'pipefitter' }
    d = choose(d, ctx, 'l1').draft
    d = choose(d, ctx, 'tack_welding').draft
    expect(pickerNeeded(seed, d, 'en')).toEqual([['Pipefitter', 'Pipefitter Skills', 'Tack Welding', 'Methods']])
    expect(listed(pickerOptions(seed, d, ctx, 'en')).slice(0, 3)).toEqual([
      'Pipefitter › Pipefitter Skills › Tack Welding › Methods: mma!',
      'Pipefitter › Pipefitter Skills › Tack Welding › Methods: mig_mag!',
      'Pipefitter › Pipefitter Skills › Tack Welding › Methods: tig!',
    ])
    expect(listed(pickerOptions(seed, d, ctx, 'en'))).toContain('Pipefitter › Level: l2 (for l1)')
    d = choose(d, ctx, 'l2').draft
    d = choose(d, ctx, 'mma').draft
    expect(keys(d.holdings)).toContain('positions/pipefitter/level:l2')
    expect(keys(d.holdings)).not.toContain('positions/pipefitter/level:l1')
    const card = pickerCards(seed, d, 'en')[0]
    expect(card?.chips.map((c) => `${c.group.code}:${c.tag.code}`)).toEqual(['level:l2', 'pf_skills:tack_welding', 'methods:mma'])
    const tack = card?.chips.find((c) => c.tag.code === 'tack_welding')
    if (!tack) throw new Error('no chip')
    d = removeChip(seed, d, tack)
    expect(keys(d.holdings)).toEqual(keys([{ path: 'positions', tag: 'pipefitter', role: 'main' }, { path: 'positions/pipefitter/level', tag: 'l2' }]))
  })

  test('Welding Capability: a Process starts a record, titled by it; changing it keeps the record\'s Scope and Material; two records stay apart', () => {
    const welding: PickerContext = { kind: 'group', group: 'welding' }
    expect(listed(pickerOptions(seed, empty, welding, 'en'))).toEqual(['Welding Capability › Process: mig_mag', 'Welding Capability › Process: tig', 'Welding Capability › Process: mma'])
    let r = choose(empty, welding, 'tig', 'r1')
    expect(r.context).toEqual({ kind: 'record', group: 'welding', record: 'r1' })
    expect(pickerNeeded(seed, r.draft, 'en')).toEqual([['TIG', 'Scope']])
    let d = choose(r.draft, r.context, 'pipe').draft
    d = choose(d, r.context, 'stainless').draft
    r = choose(d, welding, 'mma', 'r2')
    d = choose(r.draft, r.context, 'plate').draft
    expect(pickerCards(seed, d, 'en').map((c) => `${c.title}: ${c.chips.map((x) => x.tag.code).join(', ')}`)).toEqual(['TIG: pipe, stainless', 'MMA: plate'])
    // TIG to MIG/MAG in record 1: its Pipe and Stainless stay; record 2 is untouched.
    const before2 = d.holdings.filter((h) => h.record === 'r2')
    d = choose(d, { kind: 'record', group: 'welding', record: 'r1' }, 'mig_mag').draft
    expect(keys(d.holdings.filter((h) => h.record === 'r1'))).toEqual(keys([
      { path: 'welding/process', tag: 'mig_mag', record: 'r1' },
      { path: 'welding/scope', tag: 'pipe', record: 'r1' },
      { path: 'welding/material', tag: 'stainless', record: 'r1' },
    ]))
    expect(d.holdings.filter((h) => h.record === 'r2')).toEqual(before2)
    const second = pickerCards(seed, d, 'en')[1]
    if (!second) throw new Error('no card')
    expect(keys(removeCard(d, second).holdings).some((k) => k.includes('@r2'))).toBe(false)
  })

  test('Other Skills is one card, shown once it holds a tag; All tags offers every part; a group is found by its name', () => {
    const other: PickerContext = { kind: 'group', group: 'other' }
    expect(pickerCards(seed, empty, 'en')).toEqual([])
    const d = choose(empty, other, 'hydraulics').draft
    expect(pickerCards(seed, d, 'en').map((c) => [c.kind, c.title, c.chips.map((x) => x.tag.code)])).toEqual([['group', 'Other Skills', ['hydraulics']]])
    const all = pickerOptions(seed, choose(d, { kind: 'group', group: 'positions' }, 'pipefitter').draft, { kind: 'all' }, 'en')
    expect(all.some((o) => o.tag.code === 'l1' && o.path === 'positions/pipefitter/level')).toBe(true)
    expect(all.some((o) => o.position && o.tag.code === 'welder')).toBe(true)
    expect(all.some((o) => o.startsRecord && o.tag.code === 'tig')).toBe(true)
    expect(all.some((o) => o.tag.code === 'gas_torch')).toBe(true)
    expect(all.some((o) => o.tag.code === 'hydraulics')).toBe(false)
    expect(matchGroups(seed, 'weld').map((g) => g.code)).toEqual(['welding'])
    expect(matchGroups(seed, ' SKILLS').map((g) => g.code)).toEqual(['other'])
    // The start of a word, not anywhere in it.
    expect(matchGroups(seed, 'kills')).toEqual([])
    expect(matchGroups(seed, '')).toEqual([])
  })

  test('a saved card opens Main first, then the topology order; a retired tag is never offered', () => {
    const saved: TopologyHolding[] = [
      { path: 'positions', tag: 'hvac', role: 'additional' },
      { path: 'positions', tag: 'welder', role: 'main' },
      { path: 'positions', tag: 'pipefitter', role: 'additional' },
    ]
    expect(draftOf(seed, saved).order).toEqual(['welder', 'pipefitter', 'hvac'])
    const retired: Topology = { ...seed, tags: seed.tags.map((x) => (x.code === 'electrician' ? { ...x, retired: true } : x)) }
    expect(pickerOptions(retired, empty, { kind: 'group', group: 'positions' }, 'en').map((o) => o.tag.code)).not.toContain('electrician')
  })
})
