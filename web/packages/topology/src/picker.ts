import type { Topology, TopologyGroup, TopologyHolding, TopologyTag } from '@ppe/api-client'

import { buildCard, type GroupNode, removeRecord, type Suggestion, suggest, toggle } from './card-model.ts'
import { POSITIONS_GROUP } from './check.ts'
import { type Lang, labelIn } from './labels.ts'

/**
 * Edit Qualifications as one box to type tags in (the qualification picker,
 * December 2026): the card drawn as cards (each held position, each record of
 * a record group, each other top-level group with choices), one part of it the
 * context the box adds to, and what the box offers there. Pure, over buildCard
 * and toggle: the rules stay the card's (ADR 0011 decisions 7, 11, 14).
 */

/** The picker's draft: the choices, and the held positions in order, the first Main (decision 7: exactly one Main). */
export interface PickerDraft {
  holdings: TopologyHolding[]
  order: string[]
}

/** Where the box adds: a held position, a record, a top-level group (Positions: a position; a record group: a new record; another: its card), or anywhere (All tags). */
export type PickerContext =
  | { kind: 'position'; tag: string }
  | { kind: 'record'; group: string; record: string }
  | { kind: 'group'; group: string }
  | { kind: 'all' }

/** A held tag on a card, under the group it is held in. */
export interface PickerChip {
  path: string
  record?: string
  tag: TopologyTag
  group: TopologyGroup
}

/** A part of the card as the picker draws it. */
export interface PickerCard {
  key: string
  kind: 'position' | 'record' | 'group'
  context: PickerContext
  /** The top-level group the card is in. */
  top: TopologyGroup
  /** The position, or a record's heading (the tag held in its first required group of one: Process); none for a group's card. */
  tag?: TopologyTag
  title: string
  role?: 'main' | 'additional'
  chips: PickerChip[]
}

/** A tag the box offers: a suggestion, and what choosing it does besides holding it. */
export interface PickerOption extends Suggestion {
  /** It adds a position. */
  position?: true
  /** It starts a new record of its record group (the group's heading, Process). */
  startsRecord?: true
}

const groupOf = (t: Topology, code: string) => t.groups.find((g) => g.code === code)
const positionsHeld = (hs: readonly TopologyHolding[]) => hs.filter((h) => h.path === POSITIONS_GROUP).map((h) => h.tag)

/**
 * The draft with its order and roles in step: the order lists exactly the held
 * positions (new ones last), the first is Main, the rest Additional.
 */
export function normalize(d: PickerDraft): PickerDraft {
  const held = positionsHeld(d.holdings)
  const order = [...d.order.filter((x) => held.includes(x)), ...held.filter((x) => !d.order.includes(x))]
  const holdings = d.holdings.map((h) => {
    if (h.path !== POSITIONS_GROUP) return h
    const role: 'main' | 'additional' = h.tag === order[0] ? 'main' : 'additional'
    return h.role === role ? h : { ...h, role }
  })
  return { holdings, order }
}

/** A saved card as a draft: Main first, the Additional ones in the topology's order. */
export function draftOf(t: Topology, hs: readonly TopologyHolding[]): PickerDraft {
  const held = positionsHeld(hs)
  const inTopology = groupOf(t, POSITIONS_GROUP)?.tags ?? []
  const rank = (x: string) => {
    const i = inTopology.indexOf(x)
    return i < 0 ? inTopology.length : i
  }
  const main = hs.find((h) => h.path === POSITIONS_GROUP && h.role === 'main')?.tag
  const order = [...held].sort((a, b) => (a === main ? -1 : b === main ? 1 : rank(a) - rank(b)))
  return normalize({ holdings: [...hs], order })
}

/** A record group's heading: its first live child group of one that is required (Welding Capability's Process); a record starts with its choice. */
export function headingGroup(t: Topology, g: TopologyGroup): TopologyGroup | undefined {
  return g.groups.map((c) => groupOf(t, c)).find((c): c is TopologyGroup => !!c && !c.retired && c.choice === 'one' && c.min > 0)
}

function chipsOf(nodes: readonly GroupNode[], skip?: GroupNode): PickerChip[] {
  const out: PickerChip[] = []
  const walk = (n: GroupNode) => {
    for (const o of n.options) {
      if (!o.held) continue
      if (n !== skip) {
        const c: PickerChip = { path: n.path, tag: o.tag, group: n.group }
        if (n.record) c.record = n.record
        out.push(c)
      }
      for (const g of o.opens) walk(g)
    }
    for (const c of n.children) walk(c)
  }
  for (const n of nodes) walk(n)
  return out
}

interface Part {
  card: PickerCard
  /** The groups the card's suggestions come from. */
  nodes: GroupNode[]
  /** The card's title as the first step of its suggestions' trails (none for a group's card, whose own group is the first). */
  prefix: string[]
}

function parts(t: Topology, d: PickerDraft, lang: Lang): Part[] {
  const out: Part[] = []
  for (const top of buildCard(t, d.holdings)) {
    if (top.group.code === POSITIONS_GROUP && top.node) {
      for (const code of d.order) {
        const o = top.node.options.find((x) => x.held && x.tag.code === code)
        if (!o) continue
        const title = labelIn(o.tag.labels, lang)
        out.push({
          card: { key: `position:${code}`, kind: 'position', context: { kind: 'position', tag: code }, top: top.group, tag: o.tag, title, role: o.role ?? 'additional', chips: chipsOf(o.opens) },
          nodes: o.opens,
          prefix: [title],
        })
      }
    } else if (top.records) {
      const heading = headingGroup(t, top.group)
      for (const r of top.records) {
        const head = r.node.children.find((c) => c.group.code === heading?.code)
        const tag = head?.options.find((o) => o.held)?.tag
        const title = tag ? labelIn(tag.labels, lang) : labelIn(top.group.labels, lang)
        const card: PickerCard = {
          key: `record:${r.id}`,
          kind: 'record',
          context: { kind: 'record', group: top.group.code, record: r.id },
          top: top.group,
          title,
          chips: chipsOf(r.node.children, head),
        }
        if (tag) card.tag = tag
        out.push({ card, nodes: r.node.children, prefix: [title] })
      }
    } else if (top.node) {
      const chips = chipsOf([top.node])
      if (chips.length === 0) continue
      out.push({
        card: { key: `group:${top.group.code}`, kind: 'group', context: { kind: 'group', group: top.group.code }, top: top.group, title: labelIn(top.group.labels, lang), chips },
        nodes: [top.node],
        prefix: [],
      })
    }
  }
  return out
}

/** The cards, in the card's order: each held position, Main first, then each record, then each other top-level group with choices. */
export function pickerCards(t: Topology, d: PickerDraft, lang: Lang): PickerCard[] {
  return parts(t, d, lang).map((p) => p.card)
}

const prefixed = (s: Suggestion, prefix: string[]): PickerOption => ({ ...s, trail: [...prefix, ...s.trail] })

/** What a top-level group offers as a context of its own: a position to add, a record to start, or its card's tags. */
function groupOptions(t: Topology, d: PickerDraft, g: TopologyGroup, lang: Lang): PickerOption[] {
  const name = labelIn(g.labels, lang)
  if (g.code === POSITIONS_GROUP) {
    const held = positionsHeld(d.holdings)
    return g.tags
      .map((c) => t.tags.find((x) => x.code === c))
      .filter((x): x is TopologyTag => !!x && !x.retired && !held.includes(x.code))
      .map((tag) => ({ path: g.code, tag, trail: [name], required: false, position: true }))
  }
  if (g.record) {
    const heading = headingGroup(t, g)
    const starts = heading ? [heading] : g.groups.map((c) => groupOf(t, c)).filter((c): c is TopologyGroup => !!c && !c.retired)
    return starts.flatMap((c) =>
      c.tags
        .map((code) => t.tags.find((x) => x.code === code))
        .filter((x): x is TopologyTag => !!x && !x.retired)
        .map((tag) => ({ path: `${g.code}/${c.code}`, tag, trail: [name, labelIn(c.labels, lang)], required: false, startsRecord: true as const })),
    )
  }
  const top = buildCard(t, d.holdings).find((x) => x.group.code === g.code)
  return top?.node ? suggest([top.node], lang).choices : []
}

/**
 * What the box offers in a context, required first, then card order: a
 * position's or a record's tags still to choose (suggest, a group of one's
 * other tags replacing its choice); a top-level group's (a position to add, a
 * record to start with its heading, another group's tags); or all of them.
 */
export function pickerOptions(t: Topology, d: PickerDraft, ctx: PickerContext, lang: Lang): PickerOption[] {
  const all = parts(t, d, lang)
  const ofPart = (p: Part) => suggest(p.nodes, lang).choices.map((s) => prefixed(s, p.prefix))
  let list: PickerOption[]
  if (ctx.kind === 'position') list = all.filter((p) => p.card.kind === 'position' && p.card.tag?.code === ctx.tag).flatMap(ofPart)
  else if (ctx.kind === 'record') list = all.filter((p) => p.card.context.kind === 'record' && p.card.context.record === ctx.record).flatMap(ofPart)
  else if (ctx.kind === 'group') {
    const g = groupOf(t, ctx.group)
    list = g ? groupOptions(t, d, g, lang) : []
  } else {
    const tops = t.groups.filter((g) => g.top && !g.retired)
    list = [
      ...all.filter((p) => p.card.kind !== 'group').flatMap(ofPart),
      ...tops.flatMap((g) => groupOptions(t, d, g, lang)),
    ]
  }
  return [...list.filter((o) => o.required), ...list.filter((o) => !o.required)]
}

/** What the cards still require, each as its trail from the card ("Pipefitter › Pipefitter Skills › Tack Welding › Methods"). */
export function pickerNeeded(t: Topology, d: PickerDraft, lang: Lang): string[][] {
  return parts(t, d, lang).flatMap((p) => suggest(p.nodes, lang).needed.map((n) => [...p.prefix, ...n]))
}

/** The top-level groups a word of whose name (in any language) or whose code starts with what was typed: "Type a list name to switch groups". */
export function matchGroups(t: Topology, typed: string): TopologyGroup[] {
  const term = typed.trim().toLowerCase()
  if (!term) return []
  const starts = (s: string | undefined) => !!s && (s.toLowerCase().startsWith(term) || s.toLowerCase().split(/\s+/).some((w) => w.startsWith(term)))
  return t.groups.filter((g) => g.top && !g.retired && (g.code.startsWith(term) || Object.values(g.labels).some(starts)))
}

/**
 * Chooses an option: holds its tag (toggle: a group of one replaced, the
 * choices under what it replaced going with it); a position comes last in the
 * order (Main when it is the first); a record's heading starts the record
 * newRecord. Answers the draft and the context to go on in: the new position
 * or record, else the one given.
 */
export function pick(t: Topology, d: PickerDraft, o: PickerOption, ctx: PickerContext, newRecord: string): { draft: PickerDraft; context: PickerContext } {
  if (o.position) {
    return { draft: normalize({ holdings: toggle(t, d.holdings, o.path, o.tag.code), order: [...d.order, o.tag.code] }), context: { kind: 'position', tag: o.tag.code } }
  }
  if (o.startsRecord) {
    const group = o.path.split('/')[0] ?? ''
    return { draft: normalize({ ...d, holdings: toggle(t, d.holdings, o.path, o.tag.code, newRecord) }), context: { kind: 'record', group, record: newRecord } }
  }
  const draft = normalize({ ...d, holdings: toggle(t, d.holdings, o.path, o.tag.code, o.record) })
  // A group's own context is its card once it has one.
  return { draft, context: ctx }
}

/** Takes a chip away, and the choices under it. */
export function removeChip(t: Topology, d: PickerDraft, c: PickerChip): PickerDraft {
  return normalize({ ...d, holdings: toggle(t, d.holdings, c.path, c.tag.code, c.record) })
}

/** Takes a card away: a position with everything under it (the next becomes Main), a record, or a group's choices. */
export function removeCard(d: PickerDraft, c: PickerCard): PickerDraft {
  const ctx = c.context
  if (ctx.kind === 'position') {
    const prefix = `${POSITIONS_GROUP}/${ctx.tag}/`
    const holdings = d.holdings.filter((h) => !(h.path === POSITIONS_GROUP && h.tag === ctx.tag) && !h.path.startsWith(prefix))
    return normalize({ holdings, order: d.order.filter((x) => x !== ctx.tag) })
  }
  if (ctx.kind === 'record') return normalize({ ...d, holdings: removeRecord(d.holdings, ctx.record) })
  if (ctx.kind === 'group') return normalize({ ...d, holdings: d.holdings.filter((h) => !(h.path === ctx.group || h.path.startsWith(`${ctx.group}/`))) })
  return d
}

/** Moves a position up (-1) or down (+1) the order; the first is Main. */
export function movePosition(d: PickerDraft, tag: string, by: -1 | 1): PickerDraft {
  const i = d.order.indexOf(tag)
  const j = i + by
  if (i < 0 || j < 0 || j >= d.order.length) return d
  const order = [...d.order]
  order[i] = order[j] as string
  order[j] = tag
  return normalize({ ...d, order })
}

/** A path in words: its groups and tags by their labels where the version has them ("Welding Capability › Material"). */
export function pathLabels(t: Topology, path: string, lang: Lang): string[] {
  return path.split('/').map((code) => {
    const g = groupOf(t, code)
    const x = t.tags.find((y) => y.code === code)
    return g ? labelIn(g.labels, lang) : x ? labelIn(x.labels, lang) : code
  })
}

/** Puts a position where another one is (a drag dropped on it): before it when moving up, after it when moving down. */
export function placePosition(d: PickerDraft, tag: string, onto: string): PickerDraft {
  const from = d.order.indexOf(tag)
  const to = d.order.indexOf(onto)
  if (from < 0 || to < 0 || from === to) return d
  const order = d.order.filter((x) => x !== tag)
  order.splice(to, 0, tag)
  return normalize({ ...d, order })
}
