import type { Topology } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { BOX, canLink, canvasGroups, findItems, groupsOf, links, tidyLayout } from './topology-canvas'

const seed = seedJSON as Topology
const column = (n: number) => n * (BOX.width + BOX.gapX)

describe('the topology canvas', () => {
  it('draws an edge from each tag to the groups it opens, and from a group to the groups inside it', () => {
    const ids = links(seed).map((l) => l.id)
    expect(ids).toContain('open:positions:pipefitter:level')
    expect(ids).toContain('open:positions:steel_fitter:level')
    expect(ids).toContain('open:pf_skills:tack_welding:methods')
    expect(ids).toContain('child:welding:process')
    expect(ids).toContain('child:other:leadership')
    expect(ids.filter((id) => id.endsWith(':level'))).toHaveLength(2)
  })

  it(`tidies each top-level group's tree in a band of its own, in columns by how far each group is`, () => {
    const tidy = tidyLayout(seed)
    expect(tidy.positions).toEqual({ x: column(0), y: 0 })
    expect(tidy.level?.x).toBe(column(1))
    expect(tidy.methods?.x).toBe(column(2))
    // Welding Capability's band starts after Positions' three columns, Other Skills' after Welding's two.
    const welding = tidy.welding as { x: number; y: number }
    expect(welding).toEqual({ x: column(3) + BOX.gapX, y: 0 })
    expect(tidy.process?.x).toBe(welding.x + column(1))
    expect(tidy.other?.x).toBe(welding.x + column(2) + BOX.gapX)
    expect(Object.keys(tidy)).toHaveLength(seed.groups.length)
    // A column stacks its groups without overlap.
    const level = tidy.level as { y: number }
    const pf = tidy.pf_skills as { y: number }
    expect(pf.y).toBeGreaterThanOrEqual(level.y + BOX.header + 3 * BOX.row)
  })

  it('places a group where the layout says, else where Tidy layout would', () => {
    const t = { ...seed, layout: { level: { x: 999, y: 7 } } }
    const groups = canvasGroups(t)
    expect(groups.find((g) => g.group.code === 'level')?.place).toEqual({ x: 999, y: 7 })
    expect(groups.find((g) => g.group.code === 'positions')?.place).toEqual({ x: 0, y: 0 })
    expect(groups.find((g) => g.group.code === 'positions')?.tags.map((x) => x.code)).toEqual(['pipefitter', 'steel_fitter', 'welder', 'hvac', 'electrician'])
  })

  it('finds tags and groups by label or code, and the groups they are drawn in', () => {
    expect(findItems(seed, '  ')).toEqual([])
    const tig = findItems(seed, 'TIG')
    expect(tig).toEqual(['tag:tig'])
    expect(groupsOf(seed, tig).sort()).toEqual(['methods', 'process'])
    expect(findItems(seed, 'level')).toContain('group:level')
  })

  it('links only to a group that is not top level, not itself, not already linked', () => {
    expect(canLink(seed, 'positions', 'welder', 'level')).toBe(true)
    expect(canLink(seed, 'positions', 'pipefitter', 'level')).toBe(false)
    expect(canLink(seed, 'pf_skills', 'isometric', 'positions')).toBe(false)
    expect(canLink(seed, 'level', null, 'level')).toBe(false)
    expect(canLink(seed, 'other', null, 'systems')).toBe(false)
    expect(canLink(seed, 'other', null, 'methods')).toBe(true)
  })
})
