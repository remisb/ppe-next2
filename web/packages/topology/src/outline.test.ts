import type { Topology } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { outline } from './outline.ts'

const seed = seedJSON as Topology
const codes = (gs: readonly { code: string }[]) => gs.map((g) => g.code)

describe('outline', () => {
  const entries = outline(seed)
  const entry = (code: string) => {
    const e = entries.find((x) => x.group.code === code)
    if (!e) throw new Error(`no entry ${code}`)
    return e
  }

  it('lists each top-level group, then depth first the groups its tags open, each once', () => {
    expect(entries.map((e) => e.group.code)).toEqual(['positions', 'level', 'pf_skills', 'methods', 'work_type', 'sf_skills', 'welding', 'other'])
    expect(entries.every((e) => e.reached)).toBe(true)
  })

  it('names the tags that open a group, several for one filled in per tag', () => {
    expect(codes(entry('level').openedBy)).toEqual(['pipefitter', 'steel_fitter'])
    expect(codes(entry('methods').openedBy)).toEqual(['tack_welding'])
    expect(entry('positions').openedBy).toEqual([])
  })

  it('shows what a tag opens, in card order, and where a shared tag also sits', () => {
    const sf = entry('positions').tags.find((x) => x.tag.code === 'steel_fitter')
    expect(codes(sf?.opens ?? [])).toEqual(['work_type', 'level', 'sf_skills'])
    const tig = entry('methods').tags.find((x) => x.tag.code === 'tig')
    expect(codes(tig?.alsoIn ?? [])).toEqual(['process'])
    expect(entry('level').tags.every((x) => x.alsoIn.length === 0)).toBe(true)
  })

  it('nests child groups under their parent rather than listing them apart', () => {
    expect(codes(entry('welding').children.map((c) => c.group))).toEqual(['process', 'scope', 'material'])
    expect(codes(entry('other').children.map((c) => c.group))).toEqual(['cutting', 'systems', 'pipes', 'driving', 'leadership'])
    expect(entries.some((e) => e.group.code === 'process')).toBe(false)
    const process = entry('welding').children[0]
    expect(codes(process?.tags.find((x) => x.tag.code === 'mma')?.alsoIn ?? [])).toEqual(['methods'])
  })

  it('lists a group nothing reaches at the end, and follows a loop once', () => {
    const draft: Topology = {
      ...seed,
      groups: [
        ...seed.groups.map((g) => (g.code === 'methods' ? { ...g, tags: [...g.tags, 'looping'] } : g)),
        { code: 'stray', labels: { en: 'Stray' }, description: {}, choice: 'many', min: 0, top: false, record: false, groups: [], tags: ['repair'], retired: false },
      ],
      tags: [...seed.tags, { code: 'looping', labels: { en: 'Looping' }, description: {}, opens: ['pf_skills'], retired: false }],
    }
    const out = outline(draft)
    expect(out.filter((e) => e.group.code === 'pf_skills')).toHaveLength(1)
    expect(out.at(-1)).toMatchObject({ group: { code: 'stray' }, reached: false })
    expect(out.filter((e) => !e.reached).map((e) => e.group.code)).toEqual(['stray'])
  })
})
