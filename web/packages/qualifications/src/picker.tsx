import type { Topology, TopologyFinding, TopologyHolding, TopologyTag } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import {
  findingsAt,
  labelIn,
  matchGroups,
  matchSuggestions,
  movePosition,
  normalize,
  type PickerCard,
  type PickerChip,
  type PickerContext,
  type PickerDraft,
  type PickerOption,
  pathLabels,
  pick,
  pickerCards,
  pickerNeeded,
  pickerOptions,
  placePosition,
  POSITIONS_GROUP,
  removeCard,
  removeChip,
  resolvePath,
} from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { HelpTooltip } from '@ppe/ui/components/tooltip'
import { useLongPress } from '@ppe/ui/lib/long-press'
import { cn } from '@ppe/ui/lib/utils'
import { ArrowDown, ArrowUp, Check, GripVertical, Info, Search, X } from 'lucide-react'
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react'

import { cardText, findingText } from './text.ts'

const lang = () => currentLang()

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

/** The findings of a choice the cards cannot draw: its place or tag is gone, or what opened it is no longer held. */
const STALE: readonly TopologyFinding['code'][] = ['unknown_path', 'unknown_tag', 'not_opened']

const sameContext = (a: PickerContext, b: PickerContext) => JSON.stringify(a) === JSON.stringify(b)
const sameDraft = (a: PickerDraft, b: PickerDraft) => JSON.stringify(a) === JSON.stringify(b)
const holdingKey = (h: { path: string; record?: string | undefined; tag: string }) => `${h.path}|${h.record ?? ''}|${h.tag}`

/** A chosen tag on a card: its group above it, its description on hover, by its ⓘ or a long press; × takes it (and what is under it) away. */
function Chip({ chip, from, invalid, infoOpen, onInfo, onRemove }: { chip: PickerChip; from: string; invalid: boolean; infoOpen: boolean; onInfo: () => void; onRemove: () => void }) {
  const w = cardText()
  const label = labelIn(chip.tag.labels, lang())
  const about = labelIn(chip.tag.description, lang())
  const press = useLongPress(() => about && onInfo())
  const body = (
    <span {...press.handlers} className="grid select-none leading-tight [-webkit-touch-callout:none]">
      <span className="text-[0.7rem] text-muted-foreground">{labelIn(chip.group.labels, lang())}</span>
      <span className="flex items-center gap-1.5 font-medium">
        {label}
        {chip.tag.retired ? <Badge variant="outline">{w.retired}</Badge> : null}
      </span>
    </span>
  )
  return (
    <li className={cn('inline-flex items-center gap-1 rounded-md border bg-background py-1 pr-1 pl-2.5 text-sm', invalid ? 'border-destructive' : 'border-border')}>
      {about ? (
        <HelpTooltip title={label} help={{ body: about }}>
          {body}
        </HelpTooltip>
      ) : (
        body
      )}
      {about ? (
        <Button type="button" variant="ghost" size="icon-sm" aria-label={w.aboutTag(label)} aria-expanded={infoOpen} onClick={onInfo} className="rounded-full text-muted-foreground">
          <Info aria-hidden className="size-4" />
        </Button>
      ) : null}
      <Button type="button" variant="ghost" size="icon-sm" aria-label={w.removeChip(label, from)} onClick={onRemove} className="text-muted-foreground">
        <X aria-hidden />
      </Button>
    </li>
  )
}

export interface QualificationPickerProps {
  /** The version the card is built from. */
  topology: Topology
  draft: PickerDraft
  /** The card as last saved: Start over returns to it. */
  saved: PickerDraft
  /** What stops a save, marked where it is once shown is true. */
  problems: readonly TopologyFinding[]
  /** What never stops a save: the amber notes at the foot. */
  warnings: readonly TopologyFinding[]
  shown: boolean
  onChange: (d: PickerDraft) => void
  /**
   * card (default): a person's card, the first position Main. filter: the People list's filter (WARE-90), each card a
   * condition: no Main or Additional, no reordering, no Required line or Start over.
   */
  mode?: 'card' | 'filter'
}

/**
 * A person's qualifications in one box to type tags in (ADR 0011; the
 * qualification picker, December 2026): the cards it fills, each held
 * position (the first Main; ↑ ↓ or a drag reorder them), each record (a
 * Process starts one), Other Skills; the context the box adds to (a card, a
 * list, or All tags), a list's name typed to switch to it; what is still
 * required; Undo last edit and Start over. The rules are @ppe/topology's
 * picker, over the card's own. The staff app's Qualifications tab saves it;
 * Administration's card preview never does.
 */
export function QualificationPicker({ topology, draft, saved, problems, warnings, shown, onChange, mode = 'card' }: QualificationPickerProps) {
  const w = cardText()
  const filtering = mode === 'filter'
  const cards = pickerCards(topology, draft, lang())
  const firstContext = (cs: readonly PickerCard[]): PickerContext => cs[0]?.context ?? { kind: 'group', group: 'positions' }
  const [context, setContext] = useState<PickerContext>(() => firstContext(cards))
  const [history, setHistory] = useState<PickerDraft[]>([])
  const [typed, setTyped] = useState('')
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(0)
  const [info, setInfo] = useState<string | null>(null)
  const [dragging, setDragging] = useState<string | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const listId = useId()
  const hintId = useId()
  const neededId = useId()

  // A context whose card is gone (taken away, undone) falls back to the first card's.
  const known = context.kind === 'all' || context.kind === 'group' || cards.some((c) => sameContext(c.context, context))
  const ctx = known ? context : firstContext(cards)
  const tops = topology.groups.filter((g) => g.top && !g.retired)
  const ctxName =
    ctx.kind === 'all'
      ? w.allTags
      : ctx.kind === 'group'
        ? labelIn(tops.find((g) => g.code === ctx.group)?.labels ?? { en: ctx.group }, lang())
        : (cards.find((c) => sameContext(c.context, ctx))?.title ?? '')
  const options = matchSuggestions(pickerOptions(topology, draft, ctx, lang()), typed)
  const switches = matchGroups(topology, typed).filter((g) => !(ctx.kind === 'group' && ctx.group === g.code))
  type Entry = { kind: 'switch'; group: string; label: string } | { kind: 'option'; option: PickerOption }
  const entries: Entry[] = [
    ...switches.map((g): Entry => ({ kind: 'switch', group: g.code, label: labelIn(g.labels, lang()) })),
    ...options.map((o): Entry => ({ kind: 'option', option: o })),
  ]
  const active = open ? entries[Math.min(at, entries.length - 1)] : undefined
  const entryId = (i: number) => `${listId}-${i}`
  const activeId = active ? entryId(entries.indexOf(active)) : undefined
  const needed = pickerNeeded(topology, draft, lang())

  useEffect(() => {
    if (open) list.current?.scrollIntoView?.({ block: 'nearest' })
  }, [open])
  useEffect(() => {
    const box = list.current
    const option = activeId ? document.getElementById(activeId) : null
    if (!box || !option) return
    if (option.offsetTop < box.scrollTop) box.scrollTop = option.offsetTop
    else if (option.offsetTop + option.offsetHeight > box.scrollTop + box.clientHeight) box.scrollTop = option.offsetTop + option.offsetHeight - box.clientHeight
  }, [activeId])

  /** Every change goes through here, so Undo last edit can step back. */
  const commit = (next: PickerDraft) => {
    if (sameDraft(next, draft)) return
    setHistory((h) => [...h, draft])
    onChange(next)
  }
  const undo = () => {
    const prev = history.at(-1)
    if (!prev) return
    setHistory((h) => h.slice(0, -1))
    onChange(prev)
  }
  const choose = (e: Entry) => {
    if (e.kind === 'switch') setContext({ kind: 'group', group: e.group })
    else {
      const r = pick(topology, draft, e.option, ctx, crypto.randomUUID())
      commit(r.draft)
      setContext(r.context)
    }
    setTyped('')
    setAt(0)
    setOpen(true)
    input.current?.focus()
  }
  const goTo = (c: PickerContext) => {
    setContext(c)
    setTyped('')
    setAt(0)
    setOpen(true)
    input.current?.focus()
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    const move = (to: (i: number) => number) => {
      e.preventDefault()
      setOpen(true)
      if (entries.length > 0) setAt((i) => to(Math.min(i, entries.length - 1)))
    }
    if (e.key === 'ArrowDown') move((i) => (open ? (i + 1) % entries.length : i))
    else if (e.key === 'ArrowUp') move((i) => (i - 1 + entries.length) % entries.length)
    else if (e.key === 'Home' && open) move(() => 0)
    else if (e.key === 'End' && open) move(() => entries.length - 1)
    else if (e.key === 'Enter') {
      // Saves stay explicit: Enter here chooses, never submits the card.
      e.preventDefault()
      if (active) choose(active)
      else setOpen(true)
    } else if (e.key === 'Escape' && (open || typed)) {
      // The list closes, nothing else: not the sheet or the edit around it.
      e.preventDefault()
      e.stopPropagation()
      setOpen(false)
      setTyped('')
    }
  }

  // Choices a newer version took away, or newly made in a group it retired: drawn on no card, listed with Take away.
  const inRetiredGroup = (path: string) => {
    const segs = path.split('/')
    return segs.some((_, i) => resolvePath(topology, segs.slice(0, i + 1).join('/'))?.group.retired === true)
  }
  const undrawn = (f: TopologyFinding) => STALE.includes(f.code) || (f.code === 'retired' && f.path !== undefined && inRetiredGroup(f.path))
  const stale = draft.holdings.filter((h) => problems.some((f) => undrawn(f) && holdingKey({ path: f.path ?? '', record: f.record, tag: f.tag ?? '' }) === holdingKey(h)))
  // A record by its heading (its Process), when it has one: "Welding Capability › TIG › Material".
  const recordTitle = (record: string) => {
    const tag = cards.find((c) => c.context.kind === 'record' && c.context.record === record)?.tag
    return tag ? labelIn(tag.labels, lang()) : undefined
  }
  const choiceText = (h: TopologyHolding) => {
    const steps = pathLabels(topology, h.path, lang())
    const label = labelIn(topology.tags.find((x) => x.code === h.tag)?.labels ?? { en: h.tag }, lang())
    const title = h.record ? recordTitle(h.record) : undefined
    return [...(title ? [steps[0] ?? '', title, ...steps.slice(1)] : steps), label].join(' › ')
  }
  // The problems in words, each where it is (its card and group), unless its choice is listed as stale.
  const shownProblems = shown ? problems.filter((f) => !undrawn(f)) : []
  const problemText = (f: TopologyFinding) => {
    const all = f.path ? pathLabels(topology, f.path, lang()) : []
    // Under a position, the position is the card: "Pipefitter › Level", not "Positions › Pipefitter › Level".
    const steps = f.path?.startsWith(`${POSITIONS_GROUP}/`) ? all.slice(1) : all
    const title = f.record ? recordTitle(f.record) : undefined
    const where = title ? [steps[0] ?? '', title, ...steps.slice(1)] : steps
    const tag = f.tag ? labelIn(topology.tags.find((x) => x.code === f.tag)?.labels ?? { en: f.tag }, lang()) : undefined
    return `${[...where, ...(tag ? [tag] : [])].join(' › ')}: ${findingText(f)}`
  }
  const cardOf = (c: PickerCard) => (c.kind === 'position' && !filtering ? `${c.title} (${c.role === 'main' ? w.main : w.additional})` : c.title)

  return (
    // While the list is open, pressing one of the picker's buttons keeps the focus in the box: a blur would close the
    // list first, and the page, shorter, would move the button from under the pointer before the click.
    // biome-ignore lint/a11y/noStaticElementInteractions: only keeps the focus where it is; the buttons do the work
    <div
      className="grid gap-3"
      onMouseDown={(e) => {
        if (open && e.target instanceof Element && e.target.closest('button')) e.preventDefault()
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p id={hintId} className="text-sm text-muted-foreground">
          {filtering ? w.filterHint : w.hint}
        </p>
        <div className="flex gap-1">
          <Button type="button" variant="ghost" size="sm" disabled={history.length === 0} onClick={undo}>
            {w.undo}
          </Button>
          {filtering ? null : (
            <Button type="button" variant="ghost" size="sm" disabled={sameDraft(draft, saved)} onClick={() => commit(saved)}>
              {w.startOver}
            </Button>
          )}
        </div>
      </div>

      {stale.length > 0 ? (
        <section aria-label={w.staleTitle} className="grid gap-2 rounded-lg border border-destructive/50 p-3">
          <h3 className="text-base font-semibold">{w.staleTitle}</h3>
          <p className="text-sm text-muted-foreground">{w.staleHint}</p>
          <ul className="grid gap-2">
            {stale.map((h) => {
              const choice = choiceText(h)
              return (
                <li key={holdingKey(h)} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                  <span>{choice}</span>
                  <Button type="button" size="sm" variant="outline" aria-label={w.takeAwayOf(choice)} onClick={() => commit(normalize({ ...draft, holdings: draft.holdings.filter((x) => x !== h) }))}>
                    {w.takeAway}
                  </Button>
                </li>
              )
            })}
          </ul>
        </section>
      ) : null}

      {cards.length === 0 ? <p className="text-sm text-muted-foreground">{w.noCards}</p> : null}
      <ul className="grid gap-2">
        {cards.map((c) => {
          const current = sameContext(c.context, ctx)
          const position = c.kind === 'position' ? c.context : undefined
          const index = position && position.kind === 'position' ? draft.order.indexOf(position.tag) : -1
          const caption = c.kind === 'position' ? (filtering ? null : c.role === 'main' ? w.main : w.additional) : c.kind === 'record' ? labelIn(c.top.labels, lang()) : null
          const openChip = c.chips.find((x) => info === `${c.key}|${holdingKey({ path: x.path, record: x.record, tag: x.tag.code })}`)
          const tag: TopologyTag | undefined = c.tag
          return (
            <li
              key={c.key}
              aria-label={cardOf(c)}
              onDragOver={position && dragging ? (e) => e.preventDefault() : undefined}
              onDrop={
                position?.kind === 'position' && dragging
                  ? (e) => {
                      e.preventDefault()
                      commit(placePosition(draft, dragging, position.tag))
                      setDragging(null)
                    }
                  : undefined
              }
              className={cn('grid gap-2 rounded-lg border p-2.5 transition-colors', current ? 'border-primary bg-primary/5' : 'border-border', dragging && position && 'border-dashed')}
            >
              <div className="flex items-center gap-1.5">
                {position?.kind === 'position' && !filtering ? (
                  <>
                    {/* The handle a desktop drags by (the card's buttons start no drag); ↑ ↓ do the same by key and touch. */}
                    <span
                      aria-hidden
                      data-drag-handle
                      draggable
                      onDragStart={(e) => {
                        // Firefox starts a drag only with data set; the card is what is seen moving.
                        e.dataTransfer.setData('text/plain', position.tag)
                        const li = e.currentTarget.closest('li')
                        if (li) e.dataTransfer.setDragImage(li, 16, 16)
                        setDragging(position.tag)
                      }}
                      onDragEnd={() => setDragging(null)}
                      className="hidden cursor-grab p-1 text-muted-foreground active:cursor-grabbing md:block"
                    >
                      <GripVertical className="size-4" />
                    </span>
                    <Button type="button" variant="ghost" size="icon-sm" aria-label={w.moveUp(c.title)} disabled={index <= 0} onClick={() => commit(movePosition(draft, position.tag, -1))}>
                      <ArrowUp aria-hidden />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={w.moveDown(c.title)}
                      disabled={index < 0 || index >= draft.order.length - 1}
                      onClick={() => commit(movePosition(draft, position.tag, 1))}
                    >
                      <ArrowDown aria-hidden />
                    </Button>
                  </>
                ) : null}
                <button
                  type="button"
                  aria-label={cardOf(c)}
                  aria-pressed={current}
                  onClick={() => goTo(c.context)}
                  className="flex min-h-11 min-w-0 flex-1 items-center gap-2 rounded-md px-1 text-left md:min-h-8"
                >
                  {current ? <Check aria-hidden className="size-4 shrink-0 text-primary" /> : null}
                  <span className="truncate font-semibold">{c.title}</span>
                  {tag?.retired ? <Badge variant="outline">{w.retired}</Badge> : null}
                  {caption ? (
                    <Badge variant={c.role === 'main' ? 'default' : 'secondary'} className="shrink-0">
                      {caption}
                    </Badge>
                  ) : null}
                </button>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={w.remove(cardOf(c))} onClick={() => commit(removeCard(draft, c))}>
                  <X aria-hidden />
                </Button>
              </div>
              {c.chips.length > 0 ? (
                <ul className="flex flex-wrap gap-1.5">
                  {c.chips.map((x) => {
                    const key = `${c.key}|${holdingKey({ path: x.path, record: x.record, tag: x.tag.code })}`
                    return (
                      <Chip
                        key={key}
                        chip={x}
                        from={[c.title, labelIn(x.group.labels, lang())].join(' › ')}
                        invalid={shown && findingsAt(problems, x.path, x.record, x.tag.code).length > 0}
                        infoOpen={info === key}
                        onInfo={() => setInfo(info === key ? null : key)}
                        onRemove={() => commit(removeChip(topology, draft, x))}
                      />
                    )
                  })}
                </ul>
              ) : null}
              {openChip ? (
                <div role="note" className="flex items-start gap-2 rounded-md bg-muted px-3 py-2 text-sm">
                  <span className="flex-1">
                    <b className="font-medium">{labelIn(openChip.tag.labels, lang())}:</b> {labelIn(openChip.tag.description, lang())}
                  </span>
                  <button type="button" aria-label={w.closeAbout} onClick={() => setInfo(null)} className="min-h-6 px-1 text-muted-foreground">
                    ×
                  </button>
                </div>
              ) : null}
            </li>
          )
        })}
      </ul>

      {needed.length > 0 && !filtering ? (
        <p id={neededId} role="status" className="text-sm text-muted-foreground">
          {w.stillRequired(needed.map((n) => n.join(' › ')).join(', '))}
        </p>
      ) : null}

      <fieldset className="flex flex-wrap gap-1.5">
        <legend className="sr-only">{w.lists}</legend>
        {tops.map((g) => {
          const on = ctx.kind === 'group' && ctx.group === g.code
          return (
            <Button key={g.code} type="button" size="sm" variant={on ? 'default' : 'outline'} aria-pressed={on} onClick={() => goTo({ kind: 'group', group: g.code })}>
              {labelIn(g.labels, lang())}
            </Button>
          )
        })}
        <Button type="button" size="sm" variant={ctx.kind === 'all' ? 'default' : 'ghost'} aria-pressed={ctx.kind === 'all'} onClick={() => goTo({ kind: 'all' })}>
          {w.allTags}
        </Button>
      </fieldset>

      <div className="grid gap-1.5">
        <label htmlFor={`${listId}-box`} className="text-sm">
          {w.tagsFor(ctxName)}
        </label>
        <div className="relative">
          <Search aria-hidden className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <input
            ref={input}
            id={`${listId}-box`}
            type="text"
            role="combobox"
            aria-label={w.addTagTo(ctxName)}
            aria-expanded={open}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={activeId}
            aria-describedby={needed.length > 0 ? `${hintId} ${neededId}` : hintId}
            autoComplete="off"
            enterKeyHint="enter"
            placeholder={w.addTagPlaceholder}
            value={typed}
            onClick={() => setOpen(true)}
            onBlur={() => setOpen(false)}
            onChange={(e) => {
              setTyped(e.target.value)
              setAt(0)
              setOpen(true)
            }}
            onKeyDown={onKeyDown}
            className="h-11 w-full rounded-md border border-input bg-background pr-2.5 pl-8 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring md:h-10"
          />
        </div>
        {open ? (
          // Drawn in place, under the box: mousedown keeps the focus in the box, so a click chooses before blur closes it.
          <div
            ref={list}
            id={listId}
            role="listbox"
            aria-label={w.addTagTo(ctxName)}
            onMouseDown={(e) => e.preventDefault()}
            // scroll-mb: brought into view clear of the sticky Save and Cancel under it.
            className="relative max-h-52 scroll-mb-24 overflow-y-auto rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-sm md:max-h-72"
          >
            <p aria-live="polite" className="px-2 pt-1 pb-0.5 text-xs text-muted-foreground">
              {entries.length === 0 ? (typed.trim() ? w.noMatch(typed.trim()) : w.allChosen) : w.tagsFound(options.length)}
            </p>
            {entries.map((e, i) => {
              const o = e.kind === 'option' ? e.option : undefined
              const about = o ? labelIn(o.tag.description, lang()) : ''
              return (
                // The combobox pattern: the focus stays in the box, whose keys move and choose (aria-activedescendant); a click or tap chooses here.
                // biome-ignore lint/a11y/useFocusableInteractive: an option of the combobox above, never focused itself
                // biome-ignore lint/a11y/useKeyWithClickEvents: the box above takes the keys for every option
                <div
                  key={e.kind === 'switch' ? `switch:${e.group}` : holdingKey({ path: o?.path ?? '', record: o?.record, tag: o?.tag.code ?? '' })}
                  id={entryId(i)}
                  role="option"
                  aria-selected={e === active}
                  onMouseMove={() => setAt(i)}
                  onClick={() => choose(e)}
                  className="grid min-h-11 cursor-pointer content-center gap-0.5 rounded-md px-2 py-1.5 aria-selected:bg-muted md:min-h-9"
                >
                  {e.kind === 'switch' ? (
                    <>
                      <span className="text-sm font-medium">{e.label}</span>
                      <span className="text-xs text-muted-foreground">{w.openList}</span>
                    </>
                  ) : o ? (
                    <>
                      <span className="text-sm font-medium">{labelIn(o.tag.labels, lang())}</span>
                      <span className="text-xs text-muted-foreground">
                        {o.position && !filtering ? (draft.order.length === 0 ? w.main : w.additional) : o.trail.join(' › ')}
                        {o.required ? <span className="font-medium text-foreground"> · {w.required}</span> : null}
                        {o.replaces ? ` · ${w.replaces(labelIn(o.replaces.labels, lang()))}` : null}
                      </span>
                      {about ? <span className="line-clamp-1 text-xs text-muted-foreground">{about}</span> : null}
                    </>
                  ) : null}
                </div>
              )
            })}
            <p aria-hidden className="hidden px-2 pt-1 text-xs text-muted-foreground md:block">
              {w.keys}
            </p>
          </div>
        ) : null}
      </div>

      <Warnings warnings={warnings} />
      {shownProblems.length > 0 ? (
        <ul className="grid gap-1">
          {shownProblems.map((f) => (
            <li key={`${f.code}|${f.path ?? ''}|${f.record ?? ''}|${f.tag ?? ''}`} role="alert" className="text-sm text-destructive">
              {problemText(f)}
            </li>
          ))}
        </ul>
      ) : null}
      {shown && problems.length > 0 ? (
        <p role="alert" className="text-sm text-destructive">
          {w.fixBeforeSaving}
        </p>
      ) : null}
    </div>
  )
}
