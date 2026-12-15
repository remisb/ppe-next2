import type { Topology } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import { cardText } from '@ppe/qualifications'
import { filterSections, labelIn, type QualificationFilter } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { FormSheet } from '@ppe/ui/components/form-sheet'
import { cn } from '@ppe/ui/lib/utils'
import { SlidersHorizontal } from 'lucide-react'
import { type Dispatch, type SetStateAction, useState } from 'react'

import { t } from '@/i18n'

/** How many tags the filter has chosen. */
export const chosenCount = (f: QualificationFilter) => f.tags.length + f.welding.length

/**
 * The Employees list's Qualifications filter (WARE-78, ADR 0011): a button
 * saying how many tags are chosen, opening a sheet with each top-level
 * group's tags as toggle chips, the list narrowing as they are chosen. Tags
 * chosen under a record group (Welding Capability) are matched together inside
 * one record; the rest with OR. Retired tags stay, marked.
 */
export function QualificationsFilter({
  topology,
  value,
  onChange,
}: {
  topology: Topology
  value: QualificationFilter
  onChange: Dispatch<SetStateAction<QualificationFilter>>
}) {
  const [open, setOpen] = useState(false)
  const lang = currentLang()
  const n = chosenCount(value)
  // From the filter as it is now, so quick taps in a row each count.
  const toggle = (record: boolean, tag: string) =>
    onChange((cur) => {
      const list = record ? cur.welding : cur.tags
      const next = list.includes(tag) ? list.filter((x) => x !== tag) : [...list, tag]
      return record ? { ...cur, welding: next } : { ...cur, tags: next }
    })
  return (
    <>
      <Button type="button" variant={n > 0 ? 'secondary' : 'outline'} onClick={() => setOpen(true)} aria-haspopup="dialog">
        <SlidersHorizontal aria-hidden /> {t.qualifications.filter(n)}
      </Button>
      <FormSheet
        open={open}
        onClose={() => setOpen(false)}
        title={t.qualifications.filterTitle}
        description={t.qualifications.filterDescription}
        footer={
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" disabled={n === 0} onClick={() => onChange({ tags: [], welding: [] })}>
              {t.qualifications.clearFilter}
            </Button>
            <Button type="button" onClick={() => setOpen(false)}>
              {t.qualifications.done}
            </Button>
          </div>
        }
      >
        <div className="grid gap-6">
          {filterSections(topology).map((section) => (
            <section key={section.group.code} aria-label={labelIn(section.group.labels, lang)} className="grid gap-3">
              <h3 className="text-base font-semibold">
                {labelIn(section.group.labels, lang)}
                {section.record ? <span className="ml-2 text-sm font-normal text-muted-foreground">· {t.qualifications.inOneRecord}</span> : null}
              </h3>
              {section.groups.map((g) => (
                <div key={g.group.code} role="group" aria-label={labelIn(g.group.labels, lang)} className="grid gap-2">
                  {g.group.code !== section.group.code ? <p className="text-sm font-medium">{labelIn(g.group.labels, lang)}</p> : null}
                  <div className="flex flex-wrap gap-2">
                    {g.tags.map((tag) => {
                      const on = (section.record ? value.welding : value.tags).includes(tag.code)
                      return (
                        <button
                          key={tag.code}
                          type="button"
                          aria-pressed={on}
                          onClick={() => toggle(section.record, tag.code)}
                          className={cn(
                            'inline-flex min-h-11 items-center gap-1.5 rounded-full border px-3 text-sm md:min-h-8',
                            on ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-background hover:bg-muted',
                          )}
                        >
                          {labelIn(tag.labels, lang)}
                          {tag.retired ? (
                            <Badge variant="outline" className={cn(on && 'border-primary-foreground/50 text-primary-foreground')}>
                              {cardText().retired}
                            </Badge>
                          ) : null}
                        </button>
                      )
                    })}
                  </div>
                </div>
              ))}
            </section>
          ))}
        </div>
      </FormSheet>
    </>
  )
}
