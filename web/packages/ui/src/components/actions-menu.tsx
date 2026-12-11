import { ChevronDown } from 'lucide-react'
import { type KeyboardEvent, type Ref, useId, useMemo, useRef, useState } from 'react'

import type { RecordAction } from '../lib/record-actions.ts'
import { cn } from '../lib/utils.ts'
import { ActionIcon } from './action-menu.tsx'
import { Button } from './button.tsx'
import { Popover, PopoverContent, PopoverTrigger } from './popover.tsx'

/** A group of a record's actions under its area's name ("Workwear"). */
export interface ActionGroup {
  label: string
  actions: readonly RecordAction[]
}

/** The words Actions ▾ shows, in the user's language. */
export interface ActionsMenuWords {
  /** The button and the list's name: "Actions". */
  label: string
  /** The search box's name and placeholder: "Search actions". */
  search: string
  /** Nothing matches what was typed. */
  noMatch: (typed: string) => string
}

/**
 * The record's actions as Actions ▾ groups them, in the order the actions
 * first name their groups; an action with no group is left out.
 */
export function groupActions(actions: readonly RecordAction[]): ActionGroup[] {
  const out: { label: string; actions: RecordAction[] }[] = []
  for (const a of actions) {
    if (!a.group) continue
    let g = out.find((x) => x.label === a.group)
    if (!g) {
      g = { label: a.group, actions: [] }
      out.push(g)
    }
    g.actions.push(a)
  }
  return out
}

/**
 * The groups with only the actions that have what was typed, in their name or
 * their area's, as ⌘K matches: lower case, contained anywhere. Nothing typed,
 * every action; a group left empty is left out.
 */
export function filterGroups(groups: readonly ActionGroup[], typed: string): ActionGroup[] {
  const term = typed.trim().toLowerCase()
  if (!term) return [...groups]
  const has = (s: string) => s.toLowerCase().includes(term)
  return groups
    .map((g) => ({ label: g.label, actions: has(g.label) ? g.actions : g.actions.filter((a) => has(a.label)) }))
    .filter((g) => g.actions.length > 0)
}

/**
 * Actions ▾ (WARE-66): a record's actions grouped by area, with a search box
 * on top, for a record with more actions than a ⋯ reads well (the employee).
 * The box is a combobox over the list, as ⌘K's: the arrow keys move through
 * the actions, Enter runs the one marked, Escape closes and gives focus back
 * to the button. An action that cannot be used now stays listed, disabled,
 * its reason its tooltip; a destructive one is red.
 */
export function ActionsMenu({
  groups,
  words,
  triggerRef,
  className,
}: {
  groups: readonly ActionGroup[]
  words: ActionsMenuWords
  /** The button, for the bar to measure. */
  triggerRef?: Ref<HTMLButtonElement> | undefined
  className?: string | undefined
}) {
  const [open, setOpen] = useState(false)
  const [typed, setTyped] = useState('')
  const [at, setAt] = useState(0)
  const input = useRef<HTMLInputElement>(null)
  const listId = useId()
  const shown = useMemo(() => filterGroups(groups, typed), [groups, typed])
  const flat = shown.flatMap((g) => g.actions)
  const active = flat[Math.min(at, flat.length - 1)]
  const optionId = (a: RecordAction) => `${listId}-${a.id}`
  const usable = (a: RecordAction) => !a.pending && a.disabledReason === undefined

  const run = (a: RecordAction) => {
    if (!usable(a)) return
    setOpen(false)
    a.run()
  }
  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    const step = (d: number) => {
      e.preventDefault()
      if (flat.length > 0) setAt((i) => (Math.min(i, flat.length - 1) + d + flat.length) % flat.length)
    }
    if (e.key === 'ArrowDown') step(1)
    else if (e.key === 'ArrowUp') step(-1)
    else if (e.key === 'Home' && flat.length > 0) {
      e.preventDefault()
      setAt(0)
    } else if (e.key === 'End' && flat.length > 0) {
      e.preventDefault()
      setAt(flat.length - 1)
    } else if (e.key === 'Enter' && active) {
      e.preventDefault()
      run(active)
    }
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) {
          setTyped('')
          setAt(0)
        }
      }}
    >
      <PopoverTrigger render={<Button ref={triggerRef} variant="outline" className={cn('shrink-0', className)} />}>
        {words.label}
        <ChevronDown aria-hidden />
      </PopoverTrigger>
      <PopoverContent align="end" initialFocus={input} className="w-80 max-w-[calc(100vw-2rem)] gap-2 p-2">
        <input
          ref={input}
          type="search"
          role="combobox"
          aria-label={words.search}
          aria-expanded
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={active ? optionId(active) : undefined}
          placeholder={words.search}
          value={typed}
          onChange={(e) => {
            setTyped(e.target.value)
            setAt(0)
          }}
          onKeyDown={onKeyDown}
          className="h-9 w-full rounded-md border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:h-11"
        />
        <div id={listId} role="listbox" aria-label={words.label} className="max-h-[min(60dvh,24rem)] overflow-y-auto">
          {shown.length === 0 ? (
            <p className="px-2 py-3 text-muted-foreground">{words.noMatch(typed.trim())}</p>
          ) : (
            shown.map((g) => (
              <div key={g.label} role="group" aria-label={g.label} className="py-1 not-first:border-t not-first:border-border">
                <div aria-hidden className="px-2 pt-1 pb-0.5 text-xs font-medium text-muted-foreground">
                  {g.label}
                </div>
                {g.actions.map((a) => (
                  <div
                    key={a.id}
                    id={optionId(a)}
                    role="option"
                    data-action={a.id}
                    aria-selected={a === active}
                    aria-disabled={!usable(a) || undefined}
                    title={a.disabledReason}
                    onMouseMove={() => setAt(flat.indexOf(a))}
                    onClick={() => run(a)}
                    className={cn(
                      'flex min-h-9 cursor-pointer items-center gap-2 rounded-md px-2 [&_svg]:size-4 pointer-coarse:min-h-11',
                      'aria-selected:bg-muted aria-disabled:cursor-default aria-disabled:opacity-50',
                      a.destructive && 'text-destructive',
                    )}
                  >
                    <ActionIcon action={a} />
                    {a.label}
                  </div>
                ))}
              </div>
            ))
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}
