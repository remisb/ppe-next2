import type { Topology, TopologyGroup, TopologyTag } from '@ppe/api-client'

/** The codes the rules are tied to (ADR 0011 decision 7). */
export const POSITIONS_GROUP = 'positions'
export const WELDER_TAG = 'welder'
export const WELDING_GROUP = 'welding'
/** How many groups deep a chain may go, the top-level group the first. */
export const MAX_DEPTH = 5
export const FORMAT = 'ppe.topology.v1'

/** Check's problem codes, as Go's (docs/specs/qualification-topology-service.md, "Check"). */
export type ProblemCode =
  | 'format'
  | 'bad_code'
  | 'duplicate_code'
  | 'no_label'
  | 'bad_rule'
  | 'unknown_group'
  | 'unknown_tag'
  | 'ambiguous'
  | 'top_referenced'
  | 'record_rule'
  | 'positions_required'
  | 'empty_group'
  | 'loop'
  | 'too_deep'
  | 'unreachable'

/** One reason a topology cannot be published: a code and the item, "group:<code>" or "tag:<code>". */
export interface Problem {
  code: ProblemCode
  item?: string
}

const codeFormat = /^[a-z][a-z0-9_]{0,39}$/

/**
 * What keeps t from being published (ADR 0011 decisions 1–7), as Go's Check
 * finds it, in the same order: codes, labels and rules, references, the
 * top-level and record groups, the Positions group, loops, depth and
 * reachability. None is a topology that may be published.
 */
export function check(t: Topology): Problem[] {
  const out: Problem[] = []
  const seen = new Set<string>()
  const add = (code: ProblemCode, item?: string) => {
    const key = `${code} ${item ?? ''}`
    if (seen.has(key)) return
    seen.add(key)
    out.push(item === undefined ? { code } : { code, item })
  }
  const groupItem = (code: string) => `group:${code}`
  const tagItem = (code: string) => `tag:${code}`

  if (t.format !== FORMAT) add('format')
  const groups = new Map<string, TopologyGroup>()
  const tags = new Map<string, TopologyTag>()
  for (const g of t.groups) {
    if (!codeFormat.test(g.code)) add('bad_code', groupItem(g.code))
    if (groups.has(g.code)) {
      add('duplicate_code', groupItem(g.code))
      continue
    }
    groups.set(g.code, g)
  }
  for (const tg of t.tags) {
    if (!codeFormat.test(tg.code)) add('bad_code', tagItem(tg.code))
    if (tags.has(tg.code)) {
      add('duplicate_code', tagItem(tg.code))
      continue
    }
    tags.set(tg.code, tg)
  }

  const referenced = new Set<string>()
  for (const g of t.groups) {
    const item = groupItem(g.code)
    if (!g.labels.en) add('no_label', item)
    let active = 0
    for (const code of g.tags) {
      const tg = tags.get(code)
      if (!tg) {
        add('unknown_tag', item)
        continue
      }
      if (!tg.retired) active++
      if (g.groups.includes(code)) add('ambiguous', item)
    }
    if ((g.choice !== 'one' && g.choice !== 'many') || g.min < 0 || (g.choice === 'one' && g.min > 1) || g.min > active) add('bad_rule', item)
    for (const code of g.groups) {
      if (!groups.has(code)) {
        add('unknown_group', item)
        continue
      }
      referenced.add(code)
    }
    if (g.tags.length === 0 && g.groups.length === 0) add('empty_group', item)
    if (g.record && (!g.top || g.tags.length > 0)) add('record_rule', item)
  }
  for (const tg of t.tags) {
    if (!tg.labels.en) add('no_label', tagItem(tg.code))
    for (const code of tg.opens) {
      if (!groups.has(code)) {
        add('unknown_group', tagItem(tg.code))
        continue
      }
      referenced.add(code)
    }
  }
  for (const g of t.groups) {
    if (g.top && referenced.has(g.code)) add('top_referenced', groupItem(g.code))
  }
  const positions = groups.get(POSITIONS_GROUP)
  if (!positions || !positions.top || positions.record || positions.retired) add('positions_required', groupItem(POSITIONS_GROUP))

  // A group's children in the graph: its child groups, then the groups its tags open.
  const next = (code: string): string[] => {
    const g = groups.get(code)
    if (!g) return []
    const kids = g.groups.filter((c) => groups.has(c))
    for (const tc of g.tags) for (const opened of tags.get(tc)?.opens ?? []) if (groups.has(opened)) kids.push(opened)
    return kids
  }

  // Loops, from every group in order: a child already on the path.
  const colour = new Map<string, 'grey' | 'black'>()
  const visit = (code: string) => {
    colour.set(code, 'grey')
    for (const n of next(code)) {
      const c = colour.get(n)
      if (c === 'grey') add('loop', groupItem(n))
      else if (c === undefined) visit(n)
    }
    colour.set(code, 'black')
  }
  for (const g of t.groups) if (groups.has(g.code) && !colour.has(g.code)) visit(g.code)

  // Depth and reachability, from each top-level group; a loop is not walked
  // twice, nor a group again at a depth it was walked at or below.
  const reached = new Set<string>()
  const reachedTags = new Set<string>()
  const onPath = new Set<string>()
  const deepest = new Map<string, number>()
  const walk = (code: string, depth: number) => {
    if (onPath.has(code) || depth <= (deepest.get(code) ?? 0)) return
    deepest.set(code, depth)
    reached.add(code)
    for (const tc of groups.get(code)?.tags ?? []) reachedTags.add(tc)
    if (depth > MAX_DEPTH) add('too_deep', groupItem(code))
    onPath.add(code)
    for (const n of next(code)) walk(n, depth + 1)
    onPath.delete(code)
  }
  for (const g of t.groups) if (g.top) walk(g.code, 1)
  for (const g of t.groups) if (!reached.has(g.code)) add('unreachable', groupItem(g.code))
  for (const tg of t.tags) if (!reachedTags.has(tg.code)) add('unreachable', tagItem(tg.code))
  return out
}
