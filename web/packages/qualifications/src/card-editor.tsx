import type { Topology, TopologyFinding, TopologyHolding, TopologyTag } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import { buildCard, findingsAt, type GroupNode, labelIn, type OptionNode, removeRecord, resolvePath, type Suggestion, setRole, suggest, toggle } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { Segmented } from '@ppe/ui/components/segmented'
import { HelpTooltip } from '@ppe/ui/components/tooltip'
import { useLongPress } from '@ppe/ui/lib/long-press'
import { cn } from '@ppe/ui/lib/utils'
import { Info, Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'

import { TagFinder } from './tag-finder.tsx'
import { cardText, findingText } from './text.ts'

const lang = () => currentLang()

/** A group's rule after its name: "choose one", "any", "at least one". */
function ruleText(n: GroupNode): string {
  const w = cardText()
  if (n.group.choice === 'one') return w.one
  return n.group.min > 0 ? w.atLeast(n.group.min) : w.many
}

/** The amber notes: warnings never stop a save (no position, a Welder without Welding Capability). */
export function Warnings({ warnings }: { warnings: readonly TopologyFinding[] }) {
  if (warnings.length === 0) return null
  return (
    <ul role="note" className="grid gap-1 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
      {warnings.map((w) => (
        <li key={`${w.code}:${w.tag ?? ''}`}>{findingText(w)}</li>
      ))}
    </ul>
  )
}

/** One tag to choose: a toggle chip; its description on hover, by its ⓘ, or by a long press, which does not toggle it. */
function TagChip({
  tag,
  held,
  invalid,
  infoOpen,
  onToggle,
  onInfo,
}: {
  tag: TopologyTag
  held: boolean
  invalid: boolean
  infoOpen: boolean
  onToggle: () => void
  onInfo: () => void
}) {
  const label = labelIn(tag.labels, lang())
  const about = labelIn(tag.description, lang())
  const press = useLongPress(() => about && onInfo())
  const chip = (
    <button
      type="button"
      aria-pressed={held}
      {...press.handlers}
      onClick={() => {
        if (!press.takeClick()) onToggle()
      }}
      className={cn(
        'inline-flex min-h-11 select-none items-center gap-1.5 rounded-full border px-3 text-sm [-webkit-touch-callout:none] md:min-h-8',
        held ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-background hover:bg-muted',
        invalid && 'border-destructive',
      )}
    >
      {label}
      {tag.retired ? (
        <Badge variant="outline" className={cn(held && 'border-primary-foreground/50 text-primary-foreground')}>
          {cardText().retired}
        </Badge>
      ) : null}
    </button>
  )
  return (
    <span className="inline-flex items-center">
      {about ? (
        <HelpTooltip title={label} help={{ body: about }}>
          {chip}
        </HelpTooltip>
      ) : (
        chip
      )}
      {about ? (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={cardText().aboutTag(label)}
          aria-expanded={infoOpen}
          onClick={onInfo}
          className="rounded-full text-muted-foreground"
        >
          <Info aria-hidden className="size-4" />
        </Button>
      ) : null}
    </span>
  )
}

interface DraftProps {
  topology: Topology
  holdings: readonly TopologyHolding[]
  problems: readonly TopologyFinding[]
  shown: boolean
  info: string | null
  setInfo: (key: string | null) => void
  onChange: (hs: TopologyHolding[]) => void
}

/** A group on the card: its name and rule, its chips, the description asked for, its problems, and the groups its held tags open. */
function GroupView({ node, depth, ...p }: DraftProps & { node: GroupNode; depth: number }) {
  const headingId = useId()
  const here = findingsAt(p.problems, node.path, node.record).filter((f) => !f.tag)
  const infoKey = (o: OptionNode) => `${node.path}|${node.record ?? ''}|${o.tag.code}`
  const open = node.options.find((o) => p.info === infoKey(o))
  return (
    <div role="group" aria-labelledby={headingId} className={cn('grid gap-2', depth > 0 && 'border-l-2 border-border pl-3')}>
      <p id={headingId} className="text-sm font-medium">
        {labelIn(node.group.labels, lang())} <span className="font-normal text-muted-foreground">· {ruleText(node)}</span>
      </p>
      {node.options.length > 0 ? (
        <div className="flex flex-wrap gap-2">
          {node.options.map((o) => (
            <TagChip
              key={o.tag.code}
              tag={o.tag}
              held={o.held}
              invalid={p.shown && findingsAt(p.problems, node.path, node.record, o.tag.code).length > 0}
              infoOpen={p.info === infoKey(o)}
              onInfo={() => p.setInfo(p.info === infoKey(o) ? null : infoKey(o))}
              onToggle={() => p.onChange(toggle(p.topology, p.holdings, node.path, o.tag.code, node.record))}
            />
          ))}
        </div>
      ) : null}
      {open ? (
        <div role="note" className="flex items-start gap-2 rounded-md bg-muted px-3 py-2 text-sm">
          <span className="flex-1">
            <b className="font-medium">{labelIn(open.tag.labels, lang())}:</b> {labelIn(open.tag.description, lang())}
          </span>
          <button type="button" aria-label={cardText().closeAbout} onClick={() => p.setInfo(null)} className="min-h-6 px-1 text-muted-foreground">
            ×
          </button>
        </div>
      ) : null}
      {p.shown
        ? [...here, ...node.options.flatMap((o) => findingsAt(p.problems, node.path, node.record, o.tag.code))].map((f) => (
            <p key={`${f.code}:${f.tag ?? ''}`} role="alert" className="text-sm text-destructive">
              {f.tag ? `${labelIn(p.topology.tags.find((x) => x.code === f.tag)?.labels ?? { en: f.tag }, lang())}: ` : null}
              {findingText(f)}
            </p>
          ))
        : null}
      {node.options
        .filter((o) => o.held)
        .flatMap((o) => o.opens)
        .map((g) => (
          <GroupView key={g.path} node={g} depth={depth + 1} {...p} />
        ))}
      {node.children.map((c) => (
        <GroupView key={c.path} node={c} depth={depth + (node.options.length > 0 ? 1 : 0)} {...p} />
      ))}
    </div>
  )
}

/** The findings of a choice the card cannot draw: its place or tag is gone, or what opened it is no longer held. */
const STALE: readonly TopologyFinding['code'][] = ['unknown_path', 'unknown_tag', 'not_opened']

/** A stale choice in words: its path's groups and tags by their labels where the version still has them, then the tag. */
function staleText(t: Topology, h: TopologyHolding): string {
  const name = (code: string) => {
    const g = t.groups.find((x) => x.code === code)
    const x = t.tags.find((y) => y.code === code)
    return g ? labelIn(g.labels, lang()) : x ? labelIn(x.labels, lang()) : code
  }
  return [...h.path.split('/'), h.tag].map(name).join(' › ')
}

export interface CardEditorProps {
  /** The version the card is built from. */
  topology: Topology
  holdings: readonly TopologyHolding[]
  /** Records added and not yet holding a choice (their ids), so an empty one shows. */
  records: readonly string[]
  /** What stops a save, shown where it is once shown is true. */
  problems: readonly TopologyFinding[]
  /** What never stops a save: the amber notes at the foot. */
  warnings: readonly TopologyFinding[]
  shown: boolean
  onChange: (hs: TopologyHolding[]) => void
  onRecordsChange: (records: string[]) => void
}

/**
 * A person's qualifications to choose, built from a topology version (ADR
 * 0011): Positions with Not held, Main or Additional each, a held one's groups
 * under it; a record group's records, added and removed; the other top-level
 * groups. A change takes the choices under it with it (decision 14). The
 * staff app's Edit Qualifications saves it; Administration's card preview
 * never does.
 */
export function CardEditor({ topology, holdings, records, problems, warnings, shown, onChange, onRecordsChange }: CardEditorProps) {
  const [info, setInfo] = useState<string | null>(null)
  const draft: DraftProps = { topology, holdings, problems, shown, info, setInfo, onChange }
  const w = cardText()
  const card = buildCard(topology, holdings, records)
  // Add a tag: a part's suggestion is chosen where it sits, its own path and record (two records, two Levels, never mixed).
  const pick = (s: Suggestion) => onChange(toggle(topology, holdings, s.path, s.tag.code, s.record))
  const finder = (part: string, nodes: readonly GroupNode[]) => <TagFinder part={part} suggestions={suggest(nodes, lang())} onPick={pick} />
  const positionProblems = shown ? findingsAt(problems, 'positions').filter((f) => !f.tag) : []
  // Choices a newer version took away: drawn nowhere else, so listed here, whether or not problems are shown yet.
  // A choice newly made in a group the newer version retired (or under one) is drawn nowhere either (buildCard leaves
  // retired groups out; a retired tag held before still shows with its groups): listed too.
  const inRetiredGroup = (path: string) => {
    const segs = path.split('/')
    return segs.some((_, i) => resolvePath(topology, segs.slice(0, i + 1).join('/'))?.group.retired === true)
  }
  const undrawn = (f: TopologyFinding) => STALE.includes(f.code) || (f.code === 'retired' && f.path !== undefined && inRetiredGroup(f.path))
  const stale = holdings.filter((h) =>
    problems.some((f) => undrawn(f) && f.path === h.path && f.tag === h.tag && (f.record ?? '') === (h.record ?? '')),
  )
  return (
    <>
      {stale.length > 0 ? (
        <section aria-label={w.staleTitle} className="grid gap-2 rounded-lg border border-destructive/50 p-3">
          <h3 className="text-base font-semibold">{w.staleTitle}</h3>
          <p className="text-sm text-muted-foreground">{w.staleHint}</p>
          <ul className="grid gap-2">
            {stale.map((h) => {
              const choice = staleText(topology, h)
              return (
                <li key={`${h.path}|${h.record ?? ''}|${h.tag}`} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                  <span>{choice}</span>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    aria-label={w.takeAwayOf(choice)}
                    onClick={() => onChange(holdings.filter((x) => x !== h))}
                  >
                    {w.takeAway}
                  </Button>
                </li>
              )
            })}
          </ul>
        </section>
      ) : null}
      {card.map((top) => {
        const name = labelIn(top.group.labels, lang())
        if (top.group.code === 'positions' && top.node) {
          const node = top.node
          return (
            <section key={top.group.code} aria-label={name} className="grid gap-3">
              <h3 className="text-base font-semibold">{name}</h3>
              {node.options.map((o) => (
                <div key={o.tag.code} className="grid gap-3 rounded-lg border border-border p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="font-medium">
                      {labelIn(o.tag.labels, lang())}
                      {o.tag.retired ? (
                        <Badge variant="outline" className="ml-2">
                          {w.retired}
                        </Badge>
                      ) : null}
                    </span>
                    <Segmented
                      label={w.roleOf(labelIn(o.tag.labels, lang()))}
                      layout="fit"
                      value={o.held ? (o.role ?? 'additional') : 'none'}
                      options={[
                        { value: 'none', label: w.notHeld },
                        { value: 'main', label: w.main },
                        { value: 'additional', label: w.additional },
                      ]}
                      onChange={(v) => onChange(setRole(holdings, o.tag.code, v === 'none' ? null : v))}
                    />
                  </div>
                  {o.held ? finder(labelIn(o.tag.labels, lang()), o.opens) : null}
                  {o.opens.map((g) => (
                    <GroupView key={g.path} node={g} depth={0} {...draft} />
                  ))}
                </div>
              ))}
              {positionProblems.map((f) => (
                <p key={f.code} role="alert" className="text-sm text-destructive">
                  {findingText(f)}
                </p>
              ))}
            </section>
          )
        }
        if (top.records) {
          return (
            <section key={top.group.code} aria-label={name} className="grid gap-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-base font-semibold">{name}</h3>
                <Button type="button" size="sm" variant="outline" onClick={() => onRecordsChange([...records, crypto.randomUUID()])}>
                  <Plus aria-hidden /> {w.add(name)}
                </Button>
              </div>
              {top.records.length === 0 ? <p className="text-sm text-muted-foreground">{w.noRecords}</p> : null}
              {top.records.map((r, i) => (
                <div key={r.id} className="grid gap-3 rounded-lg border border-border p-3">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-medium">{w.recordN(i + 1)}</span>
                    <Button
                      type="button"
                      size="icon-sm"
                      variant="ghost"
                      aria-label={w.removeRecord(i + 1)}
                      onClick={() => {
                        onChange(removeRecord(holdings, r.id))
                        onRecordsChange(records.filter((x) => x !== r.id))
                      }}
                    >
                      <Trash2 aria-hidden />
                    </Button>
                  </div>
                  {finder(`${name} · ${w.recordN(i + 1)}`, r.node.children)}
                  {r.node.children.map((c) => (
                    <GroupView key={c.path} node={c} depth={0} {...draft} />
                  ))}
                </div>
              ))}
            </section>
          )
        }
        return top.node ? (
          <section key={top.group.code} aria-label={name} className="grid gap-3">
            <h3 className="text-base font-semibold">{name}</h3>
            {finder(name, top.node.options.length > 0 ? [top.node] : top.node.children)}
            {top.node.options.length > 0 ? <GroupView node={top.node} depth={0} {...draft} /> : top.node.children.map((c) => <GroupView key={c.path} node={c} depth={0} {...draft} />)}
          </section>
        ) : null
      })}
      <Warnings warnings={warnings} />
      {shown && problems.length > 0 ? (
        <p role="alert" className="text-sm text-destructive">
          {w.fixBeforeSaving}
        </p>
      ) : null}
    </>
  )
}
