import type { Topology, TopologyTag } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import { filterSections, type Lang, labelIn, type QualificationFilter } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { cn } from '@ppe/ui/lib/utils'
import { X } from 'lucide-react'
import { type Dispatch, type KeyboardEvent, type SetStateAction, useEffect, useId, useRef, useState } from 'react'

import { t } from '@/i18n'

/** A tag the field offers: in a record group's section (Welding Capability) it is matched inside one record. */
export interface TagOption {
  tag: TopologyTag
  record: boolean
  /** The top-level group it is offered under. */
  section: string
  /** The groups it sits in there, by label: "Process", "Level". */
  where: string
}

/**
 * Every tag the filter can choose, once per section and kind (a shared tag,
 * MMA, is once under Positions, matched anywhere, and once under Welding
 * Capability, inside one record), retired ones kept (decision 11), in the
 * topology's order.
 */
export function tagOptions(topology: Topology, lang: Lang): TagOption[] {
  const out: TagOption[] = []
  for (const s of filterSections(topology)) {
    const mine = new Map<string, TagOption>()
    for (const g of s.groups) {
      for (const tag of g.tags) {
        const where = labelIn(g.group.labels, lang)
        const had = mine.get(tag.code)
        if (had) {
          if (!had.where.split(', ').includes(where)) had.where = `${had.where}, ${where}`
          continue
        }
        const o: TagOption = { tag, record: s.record, section: labelIn(s.group.labels, lang), where }
        mine.set(tag.code, o)
        out.push(o)
      }
    }
  }
  return out
}

/** The options that have what was typed in the tag's label (any language), its code or its groups. */
export function matchTagOptions(list: readonly TagOption[], typed: string): TagOption[] {
  const term = typed.trim().toLowerCase()
  if (!term) return [...list]
  const has = (s: string | undefined) => !!s && s.toLowerCase().includes(term)
  return list.filter((o) => has(o.tag.code) || Object.values(o.tag.labels).some(has) || has(o.where))
}

const chosen = (f: QualificationFilter, o: TagOption) => (o.record ? f.welding : f.tags).includes(o.tag.code)

/**
 * The filter's "A - Tag field" tab (WARE-90): the chosen tags as chips inside
 * one box, as JetBrains' tag fields have them, the Welding Capability ones
 * together (matched inside one record); typing offers the tags still to
 * choose, grouped by list, each with its groups. ↑ ↓ move, Enter adds,
 * Backspace on an empty box takes the last added away, Escape closes the list
 * (not the sheet). The rules are today's filter's (QualificationFilter), so
 * the Old tab shows the same choice.
 */
export function TagField({ topology, value, onChange }: { topology: Topology; value: QualificationFilter; onChange: Dispatch<SetStateAction<QualificationFilter>> }) {
  const lang = currentLang()
  const w = t.qualifications
  const [typed, setTyped] = useState('')
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(0)
  // The order tags were added in, so Backspace takes the last one away.
  const [added, setAdded] = useState<string[]>([])
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const listId = useId()
  const all = tagOptions(topology, lang)
  const label = (code: string) => labelIn(topology.tags.find((x) => x.code === code)?.labels ?? { en: code }, lang)
  const shown = matchTagOptions(all, typed).filter((o) => !chosen(value, o))
  const active = open ? shown[Math.min(at, shown.length - 1)] : undefined
  const optionId = (i: number) => `${listId}-${i}`
  const activeId = active ? optionId(shown.indexOf(active)) : undefined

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

  const key = (record: boolean, code: string) => `${record ? 'w' : 't'}:${code}`
  const add = (o: TagOption) => {
    onChange((cur) => (o.record ? { ...cur, welding: [...cur.welding, o.tag.code] } : { ...cur, tags: [...cur.tags, o.tag.code] }))
    setAdded((a) => [...a, key(o.record, o.tag.code)])
    setTyped('')
    setAt(0)
    setOpen(true)
    input.current?.focus()
  }
  const remove = (record: boolean, code: string) => {
    onChange((cur) => (record ? { ...cur, welding: cur.welding.filter((x) => x !== code) } : { ...cur, tags: cur.tags.filter((x) => x !== code) }))
    setAdded((a) => a.filter((x) => x !== key(record, code)))
  }
  const removeLast = () => {
    // The last added, else the last shown: Welding Capability's, then the rest.
    const last = [...added].reverse().find((k) => (k.startsWith('w:') ? value.welding : value.tags).includes(k.slice(2)))
    if (last) remove(last.startsWith('w:'), last.slice(2))
    else if (value.welding.length > 0) remove(true, value.welding.at(-1) as string)
    else if (value.tags.length > 0) remove(false, value.tags.at(-1) as string)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    const move = (to: (i: number) => number) => {
      e.preventDefault()
      setOpen(true)
      if (shown.length > 0) setAt((i) => to(Math.min(i, shown.length - 1)))
    }
    if (e.key === 'ArrowDown') move((i) => (open ? (i + 1) % shown.length : i))
    else if (e.key === 'ArrowUp') move((i) => (i - 1 + shown.length) % shown.length)
    else if (e.key === 'Enter') {
      e.preventDefault()
      if (active) add(active)
      else setOpen(true)
    } else if (e.key === 'Backspace' && typed === '') {
      e.preventDefault()
      removeLast()
    } else if (e.key === 'Escape' && (open || typed)) {
      // The list closes, not the sheet around it.
      e.preventDefault()
      e.stopPropagation()
      setOpen(false)
      setTyped('')
    }
  }

  const chip = (record: boolean, code: string) => (
    <span key={key(record, code)} className="inline-flex h-8 items-center gap-0.5 rounded-md border border-border bg-muted pl-2.5 text-sm">
      {label(code)}
      {topology.tags.find((x) => x.code === code)?.retired ? (
        <Badge variant="outline" className="ml-1">
          {w.retired}
        </Badge>
      ) : null}
      <button
        type="button"
        aria-label={w.removeTag(label(code))}
        onClick={() => remove(record, code)}
        className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground hover:text-foreground"
      >
        <X aria-hidden className="size-3.5" />
      </button>
    </span>
  )

  // Sections in the list: the top-level groups, in order.
  const sections = [...new Set(shown.map((o) => o.section))]
  return (
    <div className="grid gap-2">
      <label htmlFor={`${listId}-box`} className="text-sm font-medium">
        {w.tagsLabel}
      </label>
      {/* While the list is open, pressing a chip's × keeps the focus in the box, so the list does not close under the pointer. */}
      {/* biome-ignore lint/a11y/noStaticElementInteractions: only keeps the focus where it is; the buttons do the work */}
      <div
        onMouseDown={(e) => {
          if (open && e.target instanceof Element && e.target.closest('button')) e.preventDefault()
        }}
        className="flex min-h-11 flex-wrap items-center gap-1.5 rounded-md border border-input bg-background p-1.5 focus-within:ring-2 focus-within:ring-ring"
      >
        {value.tags.map((code) => chip(false, code))}
        {value.welding.length > 0 ? (
          <span className="inline-flex flex-wrap items-center gap-1.5 rounded-md border border-dashed border-muted-foreground/60 py-0.5 pl-2 text-sm">
            <span className="text-muted-foreground">{w.weldingChip}</span>
            {value.welding.map((code) => chip(true, code))}
          </span>
        ) : null}
        <input
          ref={input}
          id={`${listId}-box`}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={activeId}
          autoComplete="off"
          placeholder={w.tagsPlaceholder}
          value={typed}
          onClick={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onChange={(e) => {
            setTyped(e.target.value)
            setAt(0)
            setOpen(true)
          }}
          onKeyDown={onKeyDown}
          className="h-8 min-w-32 flex-1 bg-transparent px-1 text-sm outline-none"
        />
      </div>
      {open ? (
        <div
          ref={list}
          id={listId}
          role="listbox"
          aria-label={w.tagsLabel}
          onMouseDown={(e) => e.preventDefault()}
          className="relative max-h-56 scroll-mb-24 overflow-y-auto rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-sm md:max-h-72"
        >
          {shown.length === 0 ? <p className="px-2 py-2 text-sm text-muted-foreground">{typed.trim() ? w.tagsNoMatch(typed.trim()) : w.tagsAllChosen}</p> : null}
          {sections.map((section) => {
            const here = shown.filter((o) => o.section === section)
            return (
              // A group of options inside the listbox, as ARIA has it (a fieldset is no listbox's child).
              // biome-ignore lint/a11y/useSemanticElements: role="group" is the listbox pattern's own
              <div key={section} role="group" aria-label={section}>
                <p aria-hidden className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                  {section}
                  {here[0]?.record ? ` · ${w.inOneRecord}` : null}
                </p>
                {here.map((o) => {
                  const i = shown.indexOf(o)
                  return (
                    // The combobox pattern: the focus stays in the box, whose keys move and choose; a click or tap chooses here.
                    // biome-ignore lint/a11y/useFocusableInteractive: an option of the combobox above, never focused itself
                    // biome-ignore lint/a11y/useKeyWithClickEvents: the box above takes the keys for every option
                    <div
                      key={`${o.record}:${o.tag.code}`}
                      id={optionId(i)}
                      role="option"
                      aria-selected={o === active}
                      onMouseMove={() => setAt(i)}
                      onClick={() => add(o)}
                      className={cn('flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-md px-2 text-sm aria-selected:bg-muted md:min-h-9')}
                    >
                      <span className="flex items-center gap-1.5 font-medium">
                        {labelIn(o.tag.labels, lang)}
                        {o.tag.retired ? <Badge variant="outline">{w.retired}</Badge> : null}
                      </span>
                      <span className="text-right text-xs text-muted-foreground">{o.where}</span>
                    </div>
                  )
                })}
              </div>
            )
          })}
          <p aria-hidden className="hidden border-t border-border px-2 pt-1.5 pb-1 text-xs text-muted-foreground md:block">
            {w.tagsKeys}
          </p>
        </div>
      ) : null}
      <p className="text-sm text-muted-foreground">{w.tagsDescription}</p>
    </div>
  )
}
