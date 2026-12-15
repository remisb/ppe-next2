import type { Topology, TopologyGroup, TopologyHolding, TopologyTag } from '@ppe/api-client'

/**
 * The Employees list's qualifications filter (ADR 0011 decision 17, the
 * handoff's 21 and 22): tags chosen anywhere combine with OR; the tags chosen
 * under a record group (Welding Capability) form one condition, met by one
 * record holding them all, OR'd with the rest. When every one of those is a
 * shared tag (MMA, MIG/MAG, TIG, also in Tack Welding's Methods), holding them
 * anywhere meets it too: TIG alone finds tack welders, TIG + Stainless does not.
 */
export interface QualificationFilter {
  /** Tags matched wherever they are held. */
  tags: readonly string[]
  /** Tags matched together inside one record of a record group. */
  welding: readonly string[]
}

export const noFilter: QualificationFilter = { tags: [], welding: [] }

export function isFiltering(f: QualificationFilter): boolean {
  return f.tags.length > 0 || f.welding.length > 0
}

/** The groups under the record groups (Process, Scope, Material), at any depth. */
function recordGroups(t: Topology): Set<string> {
  const out = new Set<string>()
  const visit = (code: string, depth: number) => {
    if (out.has(code) || depth > 5) return
    out.add(code)
    const g = t.groups.find((x) => x.code === code)
    for (const c of g?.groups ?? []) visit(c, depth + 1)
    for (const tc of g?.tags ?? []) for (const o of t.tags.find((x) => x.code === tc)?.opens ?? []) visit(o, depth + 1)
  }
  for (const g of t.groups) if (g.top && g.record) for (const c of g.groups) visit(c, 2)
  return out
}

/** Whether tag sits in a group outside every record group too (a shared tag, decision 3). */
export function sharedOutsideRecords(t: Topology, tag: string): boolean {
  const inRecords = recordGroups(t)
  return t.groups.some((g) => !g.top && !inRecords.has(g.code) && g.tags.includes(tag))
}

/** Whether a person holding hs passes f. No filter passes everyone. */
export function matchesFilter(t: Topology, hs: readonly TopologyHolding[], f: QualificationFilter): boolean {
  if (!isFiltering(f)) return true
  if (f.tags.some((tag) => hs.some((h) => h.tag === tag))) return true
  if (f.welding.length === 0) return false
  const records = new Map<string, Set<string>>()
  for (const h of hs) {
    if (!h.record) continue
    const held = records.get(h.record) ?? new Set<string>()
    held.add(h.tag)
    records.set(h.record, held)
  }
  for (const held of records.values()) if (f.welding.every((tag) => held.has(tag))) return true
  return f.welding.every((tag) => sharedOutsideRecords(t, tag) && hs.some((h) => h.tag === tag))
}

/** One group's tags in the filter, retired ones kept (decision 11: they stay in the filters, marked). */
export interface FilterGroup {
  group: TopologyGroup
  tags: TopologyTag[]
}

/** A top-level group's part of the filter: its groups at any depth, once each, in card order. */
export interface FilterSection {
  group: TopologyGroup
  /** True for a record group: its tags are matched inside one record. */
  record: boolean
  groups: FilterGroup[]
}

/** The filter's sections: a top-level group's own tags and every group under it (child groups and groups its tags open). */
export function filterSections(t: Topology): FilterSection[] {
  const tagOf = (code: string) => t.tags.find((x) => x.code === code)
  return t.groups
    .filter((g) => g.top)
    .map((top) => {
      const seen = new Set<string>()
      const groups: FilterGroup[] = []
      const visit = (code: string, depth: number) => {
        if (seen.has(code) || depth > 5) return
        seen.add(code)
        const g = t.groups.find((x) => x.code === code)
        if (!g) return
        const tags = g.tags.map(tagOf).filter((x): x is TopologyTag => !!x)
        if (tags.length > 0 && g.code !== top.code) groups.push({ group: g, tags })
        for (const c of g.groups) visit(c, depth + 1)
        for (const tg of tags) for (const o of tg.opens) visit(o, depth + 1)
      }
      visit(top.code, 1)
      const own = top.tags.map(tagOf).filter((x): x is TopologyTag => !!x)
      if (own.length > 0) groups.unshift({ group: top, tags: own })
      return { group: top, record: top.record, groups }
    })
}
