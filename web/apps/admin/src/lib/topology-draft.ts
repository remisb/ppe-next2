import type { Topology, TopologyDraft, TopologyGroup, TopologyTag } from '@ppe/api-client'

/**
 * The qualifications topology's draft as its editor works on it (slice Q5a,
 * ADR 0011 decision 13): items by "group:<code>" / "tag:<code>", what marks
 * each in the outline, and the small list edits of the inspector. The rules
 * are the server's: it answers each save with the draft, its problems and its
 * changes.
 */

export type ItemKind = 'group' | 'tag'

export function itemKey(kind: ItemKind, code: string): string {
  return `${kind}:${code}`
}

export function parseItem(item: string): { kind: ItemKind; code: string } | null {
  const [kind, code] = item.split(':', 2)
  return (kind === 'group' || kind === 'tag') && code ? { kind, code } : null
}

/** The group or tag an item names in t, or undefined. */
export function findItem(t: Topology, item: string): { kind: 'group'; group: TopologyGroup } | { kind: 'tag'; tag: TopologyTag } | undefined {
  const p = parseItem(item)
  if (!p) return undefined
  if (p.kind === 'group') {
    const group = t.groups.find((g) => g.code === p.code)
    return group ? { kind: 'group', group } : undefined
  }
  const tag = t.tags.find((x) => x.code === p.code)
  return tag ? { kind: 'tag', tag } : undefined
}

/** Whether the item is new in the draft: only such an item may be deleted; a published one is retired. */
export function isNew(d: TopologyDraft, item: string): boolean {
  return d.changes.some((c) => c.kind === 'new' && c.item === item)
}

/**
 * What the outline marks beside each item: new, restored, changed, problem when Check draft finds one
 * there, and locked while another editor is changing it. A retired item says so itself (its Retired badge), so its retiring is not marked again.
 */
export function marks(d: TopologyDraft): Map<string, string[]> {
  const out = new Map<string, string[]>()
  const add = (item: string, mark: string) => {
    const list = out.get(item) ?? []
    if (!list.includes(mark)) out.set(item, [...list, mark])
  }
  for (const c of d.changes) if (c.kind !== 'retired') add(c.item, c.kind === 'new' ? 'new' : c.kind === 'restored' ? 'restored' : 'changed')
  for (const p of d.problems) if (p.item) add(p.item, 'problem')
  // Another editor is changing it (Q6).
  for (const l of d.locks ?? []) if (!l.mine) add(l.item, 'locked')
  return out
}

/** Tags no group lists: a new tag whose group was not saved yet, out of the outline's reach. */
export function looseTags(t: Topology): TopologyTag[] {
  const listed = new Set(t.groups.flatMap((g) => g.tags))
  return t.tags.filter((x) => !listed.has(x.code))
}

/** list with the entry at i moved by delta places, within its ends. */
export function moved<T>(list: readonly T[], i: number, delta: number): T[] {
  const j = i + delta
  if (i < 0 || i >= list.length || j < 0 || j >= list.length) return [...list]
  const out = [...list]
  const [x] = out.splice(i, 1)
  out.splice(j, 0, x as T)
  return out
}

/** Whether two items are the same, as saved (the inspector's form against the draft's). */
export function sameItem(a: TopologyGroup | TopologyTag, b: TopologyGroup | TopologyTag): boolean {
  return JSON.stringify(a) === JSON.stringify(b)
}

/** A code as the server takes one: lowercase letters, digits and _, a letter first, at most 40. */
export const CODE_FORMAT = /^[a-z][a-z0-9_]{0,39}$/

/** A code made from an English label: what the new-item form offers until the code is typed. */
export function codeFrom(label: string): string {
  const code = label
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .replace(/^[^a-z]+/, '')
  return code.slice(0, 40)
}
