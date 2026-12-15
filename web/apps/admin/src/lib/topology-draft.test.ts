import type { Topology, TopologyDraft } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { CODE_FORMAT, codeFrom, findItem, isNew, itemKey, looseTags, marks, moved, parseItem, sameItem } from './topology-draft'

const seed = seedJSON as Topology
const draft = (over: Partial<TopologyDraft>): TopologyDraft => ({
  number: 2,
  state: 'draft',
  note: '',
  created_at: '2026-12-15T10:00:00Z',
  created_by_user_id: null,
  updated_at: '2026-12-15T10:00:00Z',
  updated_by_user_id: null,
  published_at: null,
  published_by_user_id: null,
  body: seed,
  base: 1,
  problems: [],
  changes: [],
  cards_to_fix: 0,
  locks: [],
  ...over,
})

describe('the draft editor', () => {
  it('names items and finds them in the body', () => {
    expect(itemKey('tag', 'tig')).toBe('tag:tig')
    expect(parseItem('group:level')).toEqual({ kind: 'group', code: 'level' })
    expect(parseItem('level')).toBeNull()
    expect(findItem(seed, 'group:level')).toMatchObject({ kind: 'group', group: { code: 'level' } })
    expect(findItem(seed, 'tag:tig')).toMatchObject({ kind: 'tag', tag: { code: 'tig' } })
    expect(findItem(seed, 'tag:nope')).toBeUndefined()
  })

  it('marks new, retired and changed items and where Check draft finds a problem', () => {
    const d = draft({
      changes: [
        { kind: 'new', item: 'tag:grinding' },
        { kind: 'retired', item: 'tag:plastic', holders: 2 },
        { kind: 'rule', item: 'group:material', fields: ['choice'], affected: 1 },
        { kind: 'edited', item: 'group:material', fields: ['labels'] },
      ],
      problems: [{ code: 'unreachable', item: 'tag:grinding' }, { code: 'format' }],
      locks: [
        { item: 'group:level', lock: 'l1', user_id: 'u2', name: 'Ona', taken_at: '', renewed_at: '', expires_at: '', mine: false },
        { item: 'tag:tig', lock: 'l2', user_id: 'u1', name: 'Me', taken_at: '', renewed_at: '', expires_at: '', mine: true },
      ],
    })
    const m = marks(d)
    expect(m.get('tag:grinding')).toEqual(['new', 'problem'])
    expect(m.get('tag:plastic')).toBeUndefined()
    expect(m.get('group:material')).toEqual(['changed'])
    // Locked while another editor holds it; one's own lock is no mark.
    expect(m.get('group:level')).toEqual(['locked'])
    expect(m.get('tag:tig')).toBeUndefined()
    expect(isNew(d, 'tag:grinding')).toBe(true)
    expect(isNew(d, 'tag:plastic')).toBe(false)
  })

  it('finds a tag no group lists', () => {
    expect(looseTags(seed)).toEqual([])
    const t = { ...seed, tags: [...seed.tags, { code: 'grinding', labels: { en: 'Grinding' }, description: {}, opens: [], retired: false }] }
    expect(looseTags(t).map((x) => x.code)).toEqual(['grinding'])
  })

  it('moves a list entry within its ends', () => {
    expect(moved(['a', 'b', 'c'], 2, -1)).toEqual(['a', 'c', 'b'])
    expect(moved(['a', 'b', 'c'], 0, -1)).toEqual(['a', 'b', 'c'])
    expect(moved(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'b', 'c'])
  })

  it('makes a code from an English label, as the server takes codes', () => {
    expect(codeFrom('Gas Torch')).toBe('gas_torch')
    expect(codeFrom('PVC Pipe Installation')).toBe('pvc_pipe_installation')
    expect(codeFrom('3D Šlifavimas!')).toBe('d_slifavimas')
    expect(CODE_FORMAT.test(codeFrom('MIG/MAG'))).toBe(true)
    expect(CODE_FORMAT.test('Bad')).toBe(false)
  })

  it('tells a changed item from the same one', () => {
    const level = findItem(seed, 'group:level')
    if (level?.kind !== 'group') throw new Error('no level')
    expect(sameItem(level.group, { ...level.group })).toBe(true)
    expect(sameItem(level.group, { ...level.group, min: 1 })).toBe(false)
  })
})
