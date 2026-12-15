import type { Topology, TopologyGroup, TopologyTag } from '@ppe/api-client'

/** A tag as the outline lists it: the groups it opens, and the other groups it also sits in (a shared tag). */
export interface OutlineTag {
  tag: TopologyTag
  opens: TopologyGroup[]
  alsoIn: TopologyGroup[]
}

/** A group with its tags and its child groups, nested as the card nests them. */
export interface OutlineGroup {
  group: TopologyGroup
  tags: OutlineTag[]
  children: OutlineGroup[]
}

/**
 * One entry of the outline: a top-level group, or a group a tag opens, each
 * with its child groups nested. openedBy lists the tags that open it: more
 * than one is a group filled in separately under each (Level). reached is
 * false for a group no top-level group reaches (a draft's, which Check
 * refuses), listed at the end.
 */
export interface OutlineEntry extends OutlineGroup {
  openedBy: TopologyTag[]
  reached: boolean
}

/**
 * The topology as a list (ADR 0011, Administration's outline): each top-level
 * group in order, and after it, depth first, each group its tags open, the
 * first time it is reached; child groups stay nested under their parent. A
 * loop (a draft's) is listed once and never followed again.
 */
export function outline(t: Topology): OutlineEntry[] {
  const groups = new Map(t.groups.map((g) => [g.code, g]))
  const tags = new Map(t.tags.map((x) => [x.code, x]))
  const holders = new Map<string, TopologyGroup[]>()
  for (const g of t.groups) for (const code of g.tags) holders.set(code, [...(holders.get(code) ?? []), g])
  const openers = new Map<string, TopologyTag[]>()
  for (const x of t.tags) for (const code of x.opens) openers.set(code, [...(openers.get(code) ?? []), x])
  const childOf = new Set(t.groups.flatMap((g) => g.groups))

  const listed = new Set<string>()
  const out: OutlineEntry[] = []

  const known = (codes: readonly string[]) => codes.flatMap((c) => groups.get(c) ?? [])
  const nest = (g: TopologyGroup, seen: Set<string>): OutlineGroup => {
    seen.add(g.code)
    return {
      group: g,
      tags: g.tags.flatMap((code) => {
        const tag = tags.get(code)
        return tag ? [{ tag, opens: known(tag.opens), alsoIn: (holders.get(code) ?? []).filter((h) => h.code !== g.code) }] : []
      }),
      children: known(g.groups)
        .filter((c) => !seen.has(c.code))
        .map((c) => nest(c, seen)),
    }
  }
  const opened = (n: OutlineGroup): TopologyGroup[] => [...n.tags.flatMap((x) => x.opens), ...n.children.flatMap(opened)]
  const visit = (g: TopologyGroup, reached: boolean) => {
    if (listed.has(g.code)) return
    const seen = new Set<string>()
    const entry: OutlineEntry = { ...nest(g, seen), openedBy: openers.get(g.code) ?? [], reached }
    for (const c of seen) listed.add(c)
    out.push(entry)
    for (const next of opened(entry)) visit(next, reached)
  }

  for (const g of t.groups) if (g.top) visit(g, true)
  // What nothing reaches: a group no group holds and no listed tag opened, then whatever is left.
  for (const g of t.groups) if (!childOf.has(g.code)) visit(g, false)
  for (const g of t.groups) visit(g, false)
  return out
}
