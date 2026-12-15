import type { Topology, TopologyGroup, TopologyHolding } from '@ppe/api-client'

import { MAX_DEPTH, POSITIONS_GROUP, WELDER_TAG, WELDING_GROUP } from './check.ts'

/** validate's finding codes, as Go's (docs/specs/qualification-topology-service.md, "A person's choices"). */
export type FindingCode =
  | 'unknown_path'
  | 'unknown_tag'
  | 'retired'
  | 'not_opened'
  | 'duplicate'
  | 'record_missing'
  | 'record_unexpected'
  | 'role_missing'
  | 'role_unexpected'
  | 'main_missing'
  | 'main_twice'
  | 'too_many'
  | 'too_few'
  // Warnings.
  | 'no_position'
  | 'welder_without_welding'

/** A problem (saving is refused) or a warning (saving goes ahead) about a person's choices. */
export interface Finding {
  code: FindingCode
  path?: string
  tag?: string
  record?: string
}

export interface Result {
  problems: Finding[]
  warnings: Finding[]
}

const groupOf = (t: Topology, code: string): TopologyGroup | undefined => t.groups.find((g) => g.code === code)
const tagOf = (t: Topology, code: string) => t.tags.find((g) => g.code === code)
const key = (path: string, record: string | undefined, tag: string) => `${path}\u0000${record ?? ''}\u0000${tag}`
const at = (path: string, record: string | undefined) => `${path}\u0000${record ?? ''}`

interface Resolved {
  group: TopologyGroup
  /** The held tags the path goes through: the group path each is held at, and the tag. */
  via: { path: string; tag: string }[]
  retired: boolean
  inRecord: boolean
}

/** Walks path from its top-level group, as Go's resolve does; undefined for a path the topology has not. */
export function resolvePath(t: Topology, path: string): Resolved | undefined {
  const segs = path.split('/')
  let g = groupOf(t, segs[0] ?? '')
  if (!g || !g.top) return undefined
  const inRecord = g.record
  let retired = g.retired
  let here = segs[0] ?? ''
  const via: Resolved['via'] = []
  for (let i = 1; i < segs.length; i++) {
    let s = segs[i] ?? ''
    if (g.groups.includes(s)) {
      here += `/${s}`
    } else if (g.tags.includes(s) && i + 1 < segs.length) {
      const tg = tagOf(t, s)
      const opened = segs[i + 1] ?? ''
      if (!tg || !tg.opens.includes(opened)) return undefined
      via.push({ path: here, tag: s })
      retired = retired || tg.retired
      i++
      here += `/${s}/${opened}`
      s = opened
    } else {
      return undefined
    }
    g = groupOf(t, s)
    if (!g || via.length > MAX_DEPTH * 2) return undefined
    retired = retired || g.retired
  }
  return { group: g, via, retired, inRecord }
}

/**
 * Checks a person's choices against t, as Go's Validate does (ADR 0011
 * decisions 7, 10, 11, 14): kept are the choices as last saved, so a retired
 * tag may stay held only if it was held before.
 */
export function validate(t: Topology, hs: readonly TopologyHolding[], kept: readonly TopologyHolding[] = []): Result {
  const r: Result = { problems: [], warnings: [] }
  const finding = (code: FindingCode, h: Partial<TopologyHolding>): Finding => {
    const f: Finding = { code }
    if (h.path) f.path = h.path
    if (h.tag) f.tag = h.tag
    if (h.record) f.record = h.record
    return f
  }
  const problem = (code: FindingCode, h: TopologyHolding) => r.problems.push(finding(code, h))
  const wasKept = new Set(kept.map((h) => key(h.path, h.record, h.tag)))
  const holding = new Set(hs.map((h) => key(h.path, h.record, h.tag)))

  const seen = new Set<string>()
  const counts = new Map<string, number>()
  let mains = 0
  let positions = 0
  let welder = false
  let records = false
  for (const h of hs) {
    const k = key(h.path, h.record, h.tag)
    if (seen.has(k)) {
      problem('duplicate', h)
      continue
    }
    seen.add(k)
    const res = resolvePath(t, h.path)
    if (!res) {
      problem('unknown_path', h)
      continue
    }
    if (!res.group.tags.includes(h.tag)) {
      problem('unknown_tag', h)
      continue
    }
    const tg = tagOf(t, h.tag)
    if ((res.retired || tg?.retired) && !wasKept.has(k)) problem('retired', h)
    if (res.inRecord && !h.record) problem('record_missing', h)
    else if (!res.inRecord && h.record) problem('record_unexpected', h)
    if (res.via.some((v) => !holding.has(key(v.path, h.record, v.tag)))) problem('not_opened', h)
    if (h.path === POSITIONS_GROUP) {
      positions++
      if (h.role === 'main') mains++
      else if (h.role !== 'additional') problem('role_missing', h)
      if (h.tag === WELDER_TAG && !tg?.retired) welder = true
    } else if (h.role) {
      problem('role_unexpected', h)
    }
    if (res.inRecord && h.path.split('/')[0] === WELDING_GROUP) records = true
    counts.set(at(h.path, h.record), (counts.get(at(h.path, h.record)) ?? 0) + 1)
  }

  if (mains > 1) r.problems.push({ code: 'main_twice', path: POSITIONS_GROUP })
  if (positions > 0 && mains === 0) r.problems.push({ code: 'main_missing', path: POSITIONS_GROUP })

  // Each group shown on the card, with each record of a record group.
  const recordsOf = new Map<string, string[]>()
  for (const h of hs) {
    if (!h.record) continue
    const top = h.path.split('/')[0] ?? ''
    const list = recordsOf.get(top) ?? []
    if (!list.includes(h.record)) list.push(h.record)
    recordsOf.set(top, list)
  }
  const walk = (g: TopologyGroup, path: string, record: string | undefined, depth: number) => {
    if (g.retired || depth > MAX_DEPTH) return
    const n = counts.get(at(path, record)) ?? 0
    if (g.choice === 'one' && n > 1) r.problems.push(finding('too_many', { path, ...(record ? { record } : {}) }))
    if (n < g.min) r.problems.push(finding('too_few', { path, ...(record ? { record } : {}) }))
    for (const code of g.groups) {
      const child = groupOf(t, code)
      if (child) walk(child, `${path}/${code}`, record, depth + 1)
    }
    for (const tc of g.tags) {
      if (!holding.has(key(path, record, tc))) continue
      for (const code of tagOf(t, tc)?.opens ?? []) {
        const opened = groupOf(t, code)
        if (opened) walk(opened, `${path}/${tc}/${code}`, record, depth + 1)
      }
    }
  }
  for (const g of t.groups) {
    if (!g.top) continue
    if (g.record) for (const rec of recordsOf.get(g.code) ?? []) walk(g, g.code, rec, 1)
    else walk(g, g.code, undefined, 1)
  }

  if (positions === 0) r.warnings.push({ code: 'no_position', path: POSITIONS_GROUP })
  if (welder && !records) r.warnings.push({ code: 'welder_without_welding', path: POSITIONS_GROUP, tag: WELDER_TAG })
  return r
}
