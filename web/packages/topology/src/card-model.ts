import type { Topology, TopologyGroup, TopologyHolding, TopologyTag } from '@ppe/api-client'

import { type Finding, validate } from './card.ts'
import { POSITIONS_GROUP } from './check.ts'
import { type Lang, labelIn } from './labels.ts'

/**
 * A person's card as the topology builds it (ADR 0011 decisions 14–16): each
 * top-level group, the groups each held tag opens nested under it, and each
 * record of a record group. Pure: the staff app draws it and changes the
 * choices with toggle, setRole and removeRecord.
 */

/** One choice in a group: its tag, whether it is held (and as Main or Additional), and the groups it opens while held. */
export interface OptionNode {
  tag: TopologyTag
  held: boolean
  role?: 'main' | 'additional'
  opens: GroupNode[]
}

/** A group as shown on the card, at its path and record. */
export interface GroupNode {
  group: TopologyGroup
  path: string
  record?: string
  options: OptionNode[]
  children: GroupNode[]
}

/** A top-level group: one node, or one per record for a record group. */
export interface TopNode {
  group: TopologyGroup
  node?: GroupNode
  records?: { id: string; node: GroupNode }[]
}

const groupOf = (t: Topology, code: string) => t.groups.find((g) => g.code === code)
const tagOf = (t: Topology, code: string) => t.tags.find((g) => g.code === code)
const same = (a: string | undefined, b: string | undefined) => (a ?? '') === (b ?? '')
const holdingAt = (hs: readonly TopologyHolding[], path: string, tag: string, record?: string) =>
  hs.find((h) => h.path === path && h.tag === tag && same(h.record, record))

function node(t: Topology, hs: readonly TopologyHolding[], g: TopologyGroup, path: string, record: string | undefined, depth: number): GroupNode {
  const n: GroupNode = { group: g, path, options: [], children: [] }
  if (record) n.record = record
  if (depth > 5) return n
  for (const code of g.tags) {
    const tag = tagOf(t, code)
    if (!tag) continue
    const h = holdingAt(hs, path, code, record)
    // A retired tag leaves the choices; one held before stays, shown retired.
    if (tag.retired && !h) continue
    const o: OptionNode = { tag, held: !!h, opens: [] }
    if (h?.role) o.role = h.role
    if (h) {
      for (const opened of tag.opens) {
        const og = groupOf(t, opened)
        if (og && !og.retired) o.opens.push(node(t, hs, og, `${path}/${code}/${opened}`, record, depth + 1))
      }
    }
    n.options.push(o)
  }
  for (const code of g.groups) {
    const child = groupOf(t, code)
    if (child && !child.retired) n.children.push(node(t, hs, child, `${path}/${code}`, record, depth + 1))
  }
  return n
}

/**
 * The card's tree. records are the record ids the card shows besides those
 * the choices hold: a record just added, with nothing chosen yet.
 */
export function buildCard(t: Topology, hs: readonly TopologyHolding[], records: readonly string[] = []): TopNode[] {
  return t.groups
    .filter((g) => g.top && !g.retired)
    .map((g) => {
      if (!g.record) return { group: g, node: node(t, hs, g, g.code, undefined, 1) }
      const ids: string[] = []
      for (const h of hs) if (h.record && h.path.split('/')[0] === g.code && !ids.includes(h.record)) ids.push(h.record)
      for (const r of records) if (!ids.includes(r)) ids.push(r)
      return { group: g, records: ids.map((id) => ({ id, node: node(t, hs, g, g.code, id, 1) })) }
    })
}

/** hs without the choices under the tag held at path (and their own), in that record. */
function withoutUnder(hs: readonly TopologyHolding[], path: string, tag: string, record?: string): TopologyHolding[] {
  const prefix = `${path}/${tag}/`
  return hs.filter((h) => !(same(h.record, record) && h.path.startsWith(prefix)))
}

/**
 * Chooses or unchooses tag at path (and record). Unchoosing takes the
 * choices under it with it (decision 14); choosing in a group of one replaces
 * the choice there, and what was under it. A position comes in as Additional,
 * or Main when it is the first.
 */
export function toggle(t: Topology, hs: readonly TopologyHolding[], path: string, tag: string, record?: string): TopologyHolding[] {
  const held = holdingAt(hs, path, tag, record)
  if (held) return withoutUnder(hs, path, tag, record).filter((h) => h !== held)
  let out = [...hs]
  const res = path.split('/')
  const g = groupOf(t, res.at(-1) ?? '')
  if (g?.choice === 'one') {
    for (const other of out.filter((h) => h.path === path && same(h.record, record))) {
      out = withoutUnder(out, path, other.tag, record).filter((h) => h !== other)
    }
  }
  const h: TopologyHolding = { path, tag }
  if (record) h.record = record
  if (path === POSITIONS_GROUP) h.role = out.some((x) => x.path === POSITIONS_GROUP) ? 'additional' : 'main'
  out.push(h)
  return out
}

/**
 * A position's role: Main makes the earlier Main Additional (exactly one
 * Main); null takes the position away, with everything under it.
 */
export function setRole(hs: readonly TopologyHolding[], tag: string, role: 'main' | 'additional' | null): TopologyHolding[] {
  const held = holdingAt(hs, POSITIONS_GROUP, tag)
  if (role === null) return held ? withoutUnder(hs, POSITIONS_GROUP, tag).filter((h) => h !== held) : [...hs]
  const out = hs.map((h) => {
    if (h.path !== POSITIONS_GROUP) return h
    if (h.tag === tag) return { ...h, role }
    return role === 'main' && h.role === 'main' ? { ...h, role: 'additional' as const } : h
  })
  if (!held) out.push({ path: POSITIONS_GROUP, tag, role })
  return out
}

/** hs without a record's choices. */
export function removeRecord(hs: readonly TopologyHolding[], record: string): TopologyHolding[] {
  return hs.filter((h) => h.record !== record)
}

/**
 * The card's findings while it is edited: validate's, and a record just
 * added with nothing chosen, as the rules would find it once a choice is made
 * (too_few for each of its required groups).
 */
export function draftFindings(t: Topology, hs: readonly TopologyHolding[], kept: readonly TopologyHolding[], records: readonly string[]) {
  const r = validate(t, hs, kept)
  for (const g of t.groups.filter((x) => x.top && x.record && !x.retired)) {
    for (const rec of records) {
      if (hs.some((h) => h.record === rec)) continue
      for (const code of g.groups) {
        const child = groupOf(t, code)
        if (child && !child.retired && child.min > 0) r.problems.push({ code: 'too_few', path: `${g.code}/${code}`, record: rec })
      }
    }
  }
  return r
}

/** The findings about one group at path (and record), or one choice there. */
export function findingsAt(fs: readonly Finding[], path: string, record?: string, tag?: string): Finding[] {
  return fs.filter((f) => f.path === path && same(f.record, record) && (tag === undefined || f.tag === tag))
}

/** What a group's held tags say on one line, nested choices after a colon: "Tack Welding: MMA". */
function heldText(n: GroupNode, lang: Lang): string[] {
  const out: string[] = []
  for (const o of n.options) {
    if (!o.held) continue
    const label = labelIn(o.tag.labels, lang)
    const nested = o.opens.flatMap((g) => heldText(g, lang))
    if (n.group.choice === 'one' && nested.length === 0) out.push(`${labelIn(n.group.labels, lang)} ${label}`)
    else out.push(nested.length > 0 ? `${label}: ${nested.join(', ')}` : label)
  }
  for (const c of n.children) out.push(...heldText(c, lang))
  return out
}

/**
 * The compact line under a person's name (decision 19 of the handoff), one
 * line per held position, Main first, then one per Welding Capability record
 * and one for each other top-level group that has choices:
 * "Pipefitter · Main — Tack Welding: MMA", "Steel Fitter · Additional —
 * Construction · Level 1st", "Welding Capability — MIG/MAG · Pipe · Black",
 * "Other Skills — Gas Torch · Hydraulics · Driving".
 */
export function compactLines(t: Topology, hs: readonly TopologyHolding[], lang: Lang, words: { main: string; additional: string }): string[] {
  const lines: string[] = []
  for (const top of buildCard(t, hs)) {
    if (top.group.code === POSITIONS_GROUP && top.node) {
      const held = top.node.options.filter((o) => o.held).sort((a, b) => (a.role === 'main' ? -1 : 0) - (b.role === 'main' ? -1 : 0))
      for (const o of held) {
        const parts = o.opens.flatMap((g) => heldText(g, lang))
        const head = `${labelIn(o.tag.labels, lang)} · ${o.role === 'main' ? words.main : words.additional}`
        lines.push(parts.length > 0 ? `${head} — ${parts.join(' · ')}` : head)
      }
    } else if (top.records) {
      for (const r of top.records) {
        // A record's groups by their choices alone: "MIG/MAG · Pipe · Black".
        const parts = r.node.children
          .map((c) => c.options.filter((o) => o.held).map((o) => labelIn(o.tag.labels, lang)).join(', '))
          .filter((p) => p !== '')
        if (parts.length > 0) lines.push(`${labelIn(top.group.labels, lang)} — ${parts.join(' · ')}`)
      }
    } else if (top.node) {
      const parts = heldText(top.node, lang)
      if (parts.length > 0) lines.push(`${labelIn(top.group.labels, lang)} — ${parts.join(' · ')}`)
    }
  }
  return lines
}

/**
 * A tag that can still be chosen under a part of the card (a held position's
 * groups, a record's, a top-level group's): where it would be held, and the
 * way down to it, as Edit Qualifications' Add a tag finds it.
 */
export interface Suggestion {
  path: string
  record?: string
  tag: TopologyTag
  /** The groups and held tags from the part down to the group the tag sits in, by label: ["Pipefitter Skills", "Tack Welding", "Methods"]. */
  trail: string[]
  /** The group holds fewer than its minimum. */
  required: boolean
  /** In a group of one that holds a choice: the tag this one replaces (the choices under it go with it, its siblings stay). */
  replaces?: TopologyTag
}

/** What suggest answers: the tags to choose, and the groups shown that still hold fewer than their minimum, each as its trail. */
export interface Suggestions {
  choices: Suggestion[]
  needed: string[][]
}

/**
 * The tags still to choose under nodes (one part of the card, as buildCard
 * draws it), in card order with the tags of a group short of its minimum
 * first: each tag not held and not retired, in every group the card shows
 * (a held tag's opened groups included); in a group of one that already holds
 * its choice, each other tag replaces it (Level 1st to 2nd, a record's Process
 * TIG to MMA with its Scope and Material kept). The same tag in two places
 * (Level under two positions, TIG in two records) is two suggestions, by path
 * and record.
 */
export function suggest(nodes: readonly GroupNode[], lang: Lang): Suggestions {
  const choices: Suggestion[] = []
  const needed: string[][] = []
  const walk = (n: GroupNode, above: string[]) => {
    const trail = [...above, labelIn(n.group.labels, lang)]
    const held = n.options.filter((o) => o.held).length
    const required = held < n.group.min
    if (required) needed.push(trail)
    const replaced = n.group.choice === 'one' ? n.options.find((o) => o.held)?.tag : undefined
    for (const o of n.options) {
      if (o.held || o.tag.retired) continue
      const s: Suggestion = { path: n.path, tag: o.tag, trail, required }
      if (n.record) s.record = n.record
      if (replaced) s.replaces = replaced
      choices.push(s)
    }
    for (const o of n.options) if (o.held) for (const g of o.opens) walk(g, [...trail, labelIn(o.tag.labels, lang)])
    for (const c of n.children) walk(c, trail)
  }
  for (const n of nodes) walk(n, [])
  // Stable: card order kept within each half.
  return { choices: [...choices.filter((c) => c.required), ...choices.filter((c) => !c.required)], needed }
}

/**
 * The suggestions that have what was typed (lower case, anywhere) in the
 * tag's label in any language, its code or a group on its trail, so "level"
 * lists every Level and "suvir" finds Lithuanian labels in an English card.
 */
export function matchSuggestions<S extends Suggestion>(list: readonly S[], typed: string): S[] {
  const term = typed.trim().toLowerCase()
  if (!term) return [...list]
  const has = (s: string | undefined) => !!s && s.toLowerCase().includes(term)
  return list.filter((s) => has(s.tag.code) || Object.values(s.tag.labels).some(has) || s.trail.some(has))
}
