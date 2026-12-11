import { Tabs as TabsPrimitive } from '@base-ui/react/tabs'
import { type ReactNode, type RefObject, useLayoutEffect, useRef, useState } from 'react'

import { cn } from '../lib/utils.ts'

/**
 * A record's tabs (the employee's page, WARE-65), on Base UI's Tabs: a
 * tablist whose selected tab is the one in the tab order, arrow keys, Home and
 * End moving between them (a tab opens when chosen, not on focus), and each
 * panel labelled by its tab. Only the open panel is mounted, so a tab loads
 * what it shows once it is opened. Not for a list's status filter: that is
 * Segmented, whose choices filter one list rather than show other parts.
 */
export function Tabs<V extends string>({
  value,
  onValueChange,
  className,
  children,
}: {
  value: V
  onValueChange: (value: V) => void
  className?: string | undefined
  children: ReactNode
}) {
  return (
    <TabsPrimitive.Root data-slot="tabs" value={value} onValueChange={(v) => onValueChange(v as V)} className={className}>
      {children}
    </TabsPrimitive.Root>
  )
}

/**
 * The row of tabs, ruled below. sticky keeps it at the top of the screen as
 * the panel scrolls, under the record's header row where one sticks above it
 * (RecordHeader: its height is measured, as its action bar may wrap or not
 * be there). A row wider than the screen scrolls sideways inside itself,
 * never the page.
 */
export function TabList({ label, sticky = false, className, children }: { label: string; sticky?: boolean; className?: string | undefined; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  const top = useHeaderHeight(ref, sticky)
  return (
    <TabsPrimitive.List
      ref={ref}
      data-slot="tab-list"
      aria-label={label}
      style={sticky ? { top: `calc(env(safe-area-inset-top) + ${top}px)` } : undefined}
      className={cn(
        'flex min-w-0 gap-1 overflow-x-auto border-b border-border [scrollbar-width:none] print:hidden',
        sticky && 'sticky z-20 bg-background [@media(height<30rem)]:static',
        className,
      )}
    >
      {children}
    </TabsPrimitive.List>
  )
}

/** The height of the sticky record header above el (the nearest ancestor holding one), 0 when none sticks. */
function useHeaderHeight(el: RefObject<HTMLElement | null>, active: boolean): number {
  const [height, setHeight] = useState(0)
  useLayoutEffect(() => {
    if (!active || !el.current) return
    let header: HTMLElement | null = null
    for (let p = el.current.parentElement; p && !header; p = p.parentElement) header = p.querySelector<HTMLElement>('[data-slot="record-header"]')
    if (!header) return
    const h = header
    const measure = () => setHeight(getComputedStyle(h).position === 'sticky' ? h.getBoundingClientRect().height : 0)
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(h)
    window.addEventListener('resize', measure)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', measure)
    }
  }, [el, active])
  return height
}

/**
 * One tab. attention draws a dot after its words when something in it needs
 * doing (the employee's Needs attention), named for a screen reader by
 * attentionLabel.
 */
export function Tab({
  value,
  attention,
  attentionLabel,
  className,
  children,
}: {
  value: string
  attention?: 'warning' | 'danger' | undefined
  attentionLabel?: string | undefined
  className?: string | undefined
  children: ReactNode
}) {
  return (
    <TabsPrimitive.Tab
      data-slot="tab"
      value={value}
      className={cn(
        // A rule under the selected one, on the row's own; 44px tall for a finger.
        '-mb-px inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 border-b-2 border-transparent px-3 text-sm whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
        'data-[active]:border-foreground data-[active]:font-semibold data-[active]:text-foreground',
        className,
      )}
    >
      {children}
      {attention ? (
        <span role="img" aria-label={attentionLabel} className={cn('size-2 shrink-0 rounded-full', attention === 'danger' ? 'bg-destructive' : 'bg-warning')} />
      ) : null}
    </TabsPrimitive.Tab>
  )
}

/** The open tab's part of the page. */
export function TabPanel({ value, className, children }: { value: string; className?: string | undefined; children: ReactNode }) {
  return (
    <TabsPrimitive.Panel data-slot="tab-panel" value={value} className={cn('pt-5 outline-none focus-visible:ring-2 focus-visible:ring-ring', className)}>
      {children}
    </TabsPrimitive.Panel>
  )
}
