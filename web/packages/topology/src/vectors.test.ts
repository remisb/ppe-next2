/**
 * testdata/topology/vectors.json: the cases Go's engine reads too
 * (internal/competence/topology/vectors_test.go, ADR 0011 decision 20).
 * Problems and warnings compare as sets.
 */
import type { Topology, TopologyHolding } from '@ppe/api-client'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }
import vectors from '../../../../testdata/topology/vectors.json' with { type: 'json' }

import { check, validate } from './index.ts'

const seed = seedJSON as Topology
const asKeys = (xs: readonly object[]) => new Set(xs.map((x) => JSON.stringify(Object.fromEntries(Object.entries(x).sort()))))

describe('check', () => {
  for (const c of vectors.check) {
    test(c.name, () => {
      const t = c.topology === 'seed' ? seed : (c.topology as unknown as Topology)
      expect(asKeys(check(t))).toEqual(asKeys(c.problems))
    })
  }
})

describe('validate', () => {
  for (const c of vectors.validate as {
    name: string
    retire_tags?: string[]
    retire_groups?: string[]
    set_choice?: Record<string, 'one' | 'many'>
    holdings: TopologyHolding[]
    kept?: TopologyHolding[]
    problems: object[]
    warnings: object[]
  }[]) {
    test(c.name, () => {
      const t: Topology = {
        ...seed,
        tags: seed.tags.map((tg) => ({ ...tg, retired: tg.retired || (c.retire_tags ?? []).includes(tg.code) })),
        groups: seed.groups.map((g) => ({
          ...g,
          retired: g.retired || (c.retire_groups ?? []).includes(g.code),
          choice: c.set_choice?.[g.code] ?? g.choice,
        })),
      }
      const got = validate(t, c.holdings, c.kept ?? [])
      expect(asKeys(got.problems)).toEqual(asKeys(c.problems))
      expect(asKeys(got.warnings)).toEqual(asKeys(c.warnings))
    })
  }
})
