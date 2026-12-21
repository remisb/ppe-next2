import { currentLang } from '@ppe/i18n'
import { labelIn, matchSuggestions, type Suggestion, type Suggestions } from '@ppe/topology'
import { cn } from '@ppe/ui/lib/utils'
import { Search } from 'lucide-react'
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react'

import { cardText } from './text.ts'

const keyOf = (s: Suggestion) => `${s.path}|${s.record ?? ''}|${s.tag.code}`

/**
 * Add a tag: one part of the card's tags still to choose (a held position's,
 * a Welding Capability record's, Other Skills'), as @ppe/topology's suggest
 * lists them, required first, each with the way down to its group; typing
 * narrows them. A combobox over a list drawn in place under it (no popup, so
 * it scrolls with the sheet), opened by a tap or click, typing or ↓ (not by
 * tabbing through the sheet): ↑ ↓ Home End move, Enter chooses (never
 * submitting the card's form) and keeps the list open for the next, Escape
 * closes the list (not the sheet). Choosing goes through onPick, which the
 * card applies with toggle, at the suggestion's own path and record. Above
 * it, what the part still requires. Nothing is drawn when there is nothing to
 * choose or require.
 */
export function TagFinder({ part, suggestions, onPick }: { part: string; suggestions: Suggestions; onPick: (s: Suggestion) => void }) {
  const w = cardText()
  const [typed, setTyped] = useState('')
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(0)
  const listId = useId()
  const statusId = useId()
  const shown = matchSuggestions(suggestions.choices, typed)
  const active = open ? shown[Math.min(at, shown.length - 1)] : undefined
  const optionId = (s: Suggestion) => `${listId}-${shown.indexOf(s)}`
  const activeId = active ? optionId(active) : undefined
  const list = useRef<HTMLDivElement>(null)
  // The list in view as it opens (below the sheet's fold it would be chosen unseen), then the marked tag inside it.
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
  if (suggestions.choices.length === 0 && suggestions.needed.length === 0) return null

  const pick = (s: Suggestion) => {
    onPick(s)
    setTyped('')
    setAt((i) => Math.min(i, Math.max(0, shown.length - 2)))
  }
  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    const move = (to: (i: number) => number) => {
      e.preventDefault()
      setOpen(true)
      if (shown.length > 0) setAt((i) => to(Math.min(i, shown.length - 1)))
    }
    if (e.key === 'ArrowDown') move((i) => (open ? (i + 1) % shown.length : i))
    else if (e.key === 'ArrowUp') move((i) => (i - 1 + shown.length) % shown.length)
    else if (e.key === 'Home' && open) move(() => 0)
    else if (e.key === 'End' && open) move(() => shown.length - 1)
    else if (e.key === 'Enter') {
      // Saves stay explicit: Enter here chooses, never submits the card.
      e.preventDefault()
      if (active) pick(active)
      else setOpen(true)
    } else if (e.key === 'Escape' && (open || typed)) {
      // The list closes, not the sheet: a native <dialog>'s cancel is this key's default.
      e.preventDefault()
      e.stopPropagation()
      setOpen(false)
      setTyped('')
    }
  }

  return (
    <div className="grid gap-1.5">
      {suggestions.needed.length > 0 ? (
        <p id={statusId} className="text-sm text-muted-foreground">
          {w.stillRequired(suggestions.needed.map((t) => t.join(' › ')).join('; '))}
        </p>
      ) : null}
      {suggestions.choices.length > 0 ? (
        <div className="relative">
          <Search aria-hidden className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <input
            type="text"
            role="combobox"
            aria-label={w.addTagTo(part)}
            aria-expanded={open}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={activeId}
            aria-describedby={suggestions.needed.length > 0 ? statusId : undefined}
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
            className="h-11 w-full rounded-md border border-input bg-background pr-2.5 pl-8 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring md:h-9"
          />
        </div>
      ) : null}
      {open ? (
        // Drawn in place, under the box: mousedown keeps the focus in the box, so a click chooses before blur closes it.
        <div
          ref={list}
          id={listId}
          role="listbox"
          aria-label={w.addTagTo(part)}
          onMouseDown={(e) => e.preventDefault()}
          className="relative max-h-52 overflow-y-auto rounded-md md:max-h-64 border border-border bg-popover p-1 text-popover-foreground shadow-sm"
        >
          <p aria-live="polite" className="px-2 pt-1 pb-0.5 text-xs text-muted-foreground">
            {shown.length === 0 ? (typed.trim() ? w.noMatch(typed.trim()) : w.allChosen) : w.tagsFound(shown.length)}
          </p>
          {shown.map((s) => {
            const about = labelIn(s.tag.description, currentLang())
            return (
              <div
                key={keyOf(s)}
                id={optionId(s)}
                role="option"
                aria-selected={s === active}
                onMouseMove={() => setAt(shown.indexOf(s))}
                onClick={() => pick(s)}
                className={cn('grid min-h-11 cursor-pointer content-center gap-0.5 rounded-md px-2 py-1.5 md:min-h-9', 'aria-selected:bg-muted')}
              >
                <span className="text-sm font-medium">{labelIn(s.tag.labels, currentLang())}</span>
                <span className="text-xs text-muted-foreground">
                  {s.trail.join(' › ')}
                  {s.required ? <span className="font-medium text-foreground"> · {w.required}</span> : null}
                </span>
                {about ? <span className="line-clamp-1 text-xs text-muted-foreground">{about}</span> : null}
              </div>
            )
          })}
        </div>
      ) : null}
    </div>
  )
}
