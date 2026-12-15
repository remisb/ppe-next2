import type { Topology, TopologyGroup, TopologyTag } from '@ppe/api-client'

/**
 * The qualifications topology as the canvas draws it (slice Q5b, WARE-81):
 * each group a box with its tags in card order; an edge from a tag to each
 * group it opens (from every group the tag sits in), and from a group to each
 * group inside it. Where each box sits is the body's layout, by group code;
 * a group with no place yet gets Tidy layout's.
 */

export interface Place {
  x: number
  y: number
}

export interface CanvasGroup {
  group: TopologyGroup
  tags: TopologyTag[]
  place: Place
}

export interface CanvasLink {
  id: string
  /** The group the edge leaves. */
  from: string
  /** The tag it leaves from, or null for a group inside a group. */
  tag: string | null
  to: string
}

/** The box's width and the heights Tidy layout reckons with (the canvas draws to them). */
export const BOX = { width: 220, header: 52, row: 30, foot: 12, gapX: 90, gapY: 36 } as const

export function boxHeight(tags: number): number {
  return BOX.header + tags * BOX.row + BOX.foot
}

/** The edges: tags to the groups they open, groups to the groups inside them; to groups the topology has. */
export function links(t: Topology): CanvasLink[] {
  const groups = new Set(t.groups.map((g) => g.code))
  const tags = new Map(t.tags.map((x) => [x.code, x]))
  const out: CanvasLink[] = []
  for (const g of t.groups) {
    for (const code of g.tags) {
      for (const to of tags.get(code)?.opens ?? []) {
        if (groups.has(to)) out.push({ id: `open:${g.code}:${code}:${to}`, from: g.code, tag: code, to })
      }
    }
    for (const to of g.groups) if (groups.has(to)) out.push({ id: `child:${g.code}:${to}`, from: g.code, tag: null, to })
  }
  return out
}

/**
 * Tidy layout: each top-level group's tree in a band of its own, the bands
 * side by side in card order; in a band, each group in a column by how far it
 * is from the top-level group (what its tags open or it holds, and so on),
 * stacked in the order they are reached. A group a band reached first stays
 * there; one nothing reaches goes in a last band.
 */
export function tidyLayout(t: Topology): Record<string, Place> {
  const byCode = new Map(t.groups.map((g) => [g.code, g]))
  const tags = new Map(t.tags.map((x) => [x.code, x]))
  const placed = new Set<string>()
  const bands: { code: string; depth: number }[][] = []
  const reach = (start: string[]) => {
    const band: { code: string; depth: number }[] = []
    const queue = start.filter((c) => !placed.has(c)).map((code) => ({ code, depth: 0 }))
    for (const q of queue) placed.add(q.code)
    while (queue.length > 0) {
      const cur = queue.shift() as { code: string; depth: number }
      band.push(cur)
      const g = byCode.get(cur.code)
      if (!g) continue
      for (const c of [...g.tags.flatMap((x) => tags.get(x)?.opens ?? []), ...g.groups]) {
        if (!byCode.has(c) || placed.has(c)) continue
        placed.add(c)
        queue.push({ code: c, depth: cur.depth + 1 })
      }
    }
    if (band.length > 0) bands.push(band)
  }
  for (const g of t.groups) if (g.top) reach([g.code])
  reach(t.groups.map((g) => g.code))
  const out: Record<string, Place> = {}
  const column = BOX.width + BOX.gapX
  let x0 = 0
  for (const band of bands) {
    const columnY = new Map<number, number>()
    for (const { code, depth } of band) {
      const y = columnY.get(depth) ?? 0
      out[code] = { x: x0 + depth * column, y }
      columnY.set(depth, y + boxHeight(byCode.get(code)?.tags.length ?? 0) + BOX.gapY)
    }
    x0 += (Math.max(...columnY.keys()) + 1) * column + BOX.gapX
  }
  return out
}

/** Every group with its tags and its place: the layout's, else Tidy layout's. */
export function canvasGroups(t: Topology): CanvasGroup[] {
  const tidy = tidyLayout(t)
  const tags = new Map(t.tags.map((x) => [x.code, x]))
  return t.groups.map((group) => ({
    group,
    tags: group.tags.flatMap((c) => tags.get(c) ?? []),
    place: t.layout[group.code] ?? tidy[group.code] ?? { x: 0, y: 0 },
  }))
}

/** What Find matches: the items whose label (any language) or code holds the words, as "group:<code>" / "tag:<code>". */
export function findItems(t: Topology, query: string): string[] {
  const q = query.trim().toLowerCase()
  if (!q) return []
  const hit = (code: string, l: { en?: string | undefined; lt?: string | undefined; ru?: string | undefined }) =>
    code.includes(q) || [l.en, l.lt, l.ru].some((x) => x?.toLowerCase().includes(q))
  return [
    ...t.groups.filter((g) => hit(g.code, g.labels)).map((g) => `group:${g.code}`),
    ...t.tags.filter((x) => hit(x.code, x.labels)).map((x) => `tag:${x.code}`),
  ]
}

/** The groups a found item is drawn in: a group itself, a tag in every group listing it. */
export function groupsOf(t: Topology, items: readonly string[]): string[] {
  const out = new Set<string>()
  for (const item of items) {
    const [kind, code] = item.split(':', 2)
    if (kind === 'group' && code) out.add(code)
    if (kind === 'tag') for (const g of t.groups) if (g.tags.includes(code ?? '')) out.add(g.code)
  }
  return [...out]
}

/**
 * Whether a link may be drawn in the draft: to a group that is not top level
 * (decision 1: a top-level group is always on the card), not the group it
 * leaves, and not one already linked so.
 */
export function canLink(t: Topology, from: string, tag: string | null, to: string): boolean {
  const target = t.groups.find((g) => g.code === to)
  if (!target || target.top || from === to) return false
  if (tag) return !(t.tags.find((x) => x.code === tag)?.opens ?? []).includes(to)
  return !(t.groups.find((g) => g.code === from)?.groups ?? []).includes(to)
}
