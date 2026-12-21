import type { Topology, TopologyHolding } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import { cardText, QualificationPicker } from '@ppe/qualifications'
import {
  filterSections,
  isFiltering,
  labelIn,
  matchesFilter,
  matchesPickerFilter,
  noFilter,
  noPickerFilter,
  type PickerFilter,
  pickerConditions,
  type QualificationFilter,
  unretired,
} from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { FormSheet } from '@ppe/ui/components/form-sheet'
import { Segmented } from '@ppe/ui/components/segmented'
import { Tab, TabList, TabPanel, Tabs } from '@ppe/ui/components/tabs'
import { cn } from '@ppe/ui/lib/utils'
import { SlidersHorizontal } from 'lucide-react'
import { type Dispatch, type MouseEvent, type SetStateAction, useMemo, useState } from 'react'

import { t } from '@/i18n'

import { TagField } from './qualifications-tag-field'

/**
 * The People list's qualifications filter (WARE-78; its tabs WARE-90): which
 * tab filters (B, the qualification picker, the default; A, one tag field;
 * Old, the chips), each tab's choice kept while another is open. A and Old
 * edit the same choice, under today's rules.
 */
export interface PeopleQualificationFilter {
  tab: 'picker' | 'tags' | 'old'
  tags: QualificationFilter
  picker: PickerFilter
}

export const noQualificationFilter: PeopleQualificationFilter = { tab: 'picker', tags: noFilter, picker: noPickerFilter }

/** How many conditions the open tab's choice makes: B's cards (each Other Skills tag one), A's and Old's tags. */
export function filterCount(topology: Topology, f: PeopleQualificationFilter): number {
  return f.tab === 'picker' ? pickerConditions(unretired(topology), f.picker).length : f.tags.tags.length + f.tags.welding.length
}

/** Whether the open tab's choice filters at all. */
export function isQualificationFiltering(f: PeopleQualificationFilter): boolean {
  return f.tab === 'picker' ? f.picker.draft.holdings.length > 0 : isFiltering(f.tags)
}

/** Whether a person holding hs passes the open tab's choice. */
export function matchesQualificationFilter(topology: Topology, hs: readonly TopologyHolding[], f: PeopleQualificationFilter): boolean {
  return f.tab === 'picker' ? matchesPickerFilter(unretired(topology), hs, f.picker) : matchesFilter(topology, hs, f.tags)
}

/**
 * A button pressed while a tag box has the focus keeps it there: the box's list would close first, the sheet (centred,
 * as tall as its content) shrink and move, and the button slip from under the pointer before the click.
 */
const keepFocusInBox = (e: MouseEvent) => {
  if (e.target instanceof Element && e.target.closest('button, [role="tab"]') && document.activeElement?.getAttribute('role') === 'combobox') e.preventDefault()
}

/** The Old tab: each top-level group's tags as toggle chips (WARE-78). */
function OldChips({ topology, value, onChange }: { topology: Topology; value: QualificationFilter; onChange: Dispatch<SetStateAction<QualificationFilter>> }) {
  const lang = currentLang()
  // From the filter as it is now, so quick taps in a row each count.
  const toggle = (record: boolean, tag: string) =>
    onChange((cur) => {
      const list = record ? cur.welding : cur.tags
      const next = list.includes(tag) ? list.filter((x) => x !== tag) : [...list, tag]
      return record ? { ...cur, welding: next } : { ...cur, tags: next }
    })
  return (
    <div className="grid gap-6">
      <p className="text-sm text-muted-foreground">{t.qualifications.filterDescription}</p>
      {filterSections(topology).map((section) => (
        <section key={section.group.code} aria-label={labelIn(section.group.labels, lang)} className="grid gap-3">
          <h3 className="text-base font-semibold">
            {labelIn(section.group.labels, lang)}
            {section.record ? <span className="ml-2 text-sm font-normal text-muted-foreground">· {t.qualifications.inOneRecord}</span> : null}
          </h3>
          {section.groups.map((g) => (
            <fieldset key={g.group.code} aria-label={labelIn(g.group.labels, lang)} className="m-0 grid min-w-0 gap-2 border-0 p-0">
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
            </fieldset>
          ))}
        </section>
      ))}
    </div>
  )
}

/**
 * The People list's Qualifications filter: a button saying how many
 * conditions the open tab's choice makes, opening a sheet of three tabs
 * (WARE-90). **B - qualification** (the default): the qualification picker as
 * on a person's Edit Qualifications, each card a condition, combined by OR or
 * AND. **A - Tag field**: one box of tag chips, today's rules. **Old**: the
 * chips of WARE-78. The sheet is as tall as the open tab, up to the screen's
 * height; the list narrows as choices are made. Retired tags stay choosable.
 */
export function QualificationsFilter({
  topology,
  value,
  onChange,
}: {
  topology: Topology
  value: PeopleQualificationFilter
  onChange: Dispatch<SetStateAction<PeopleQualificationFilter>>
}) {
  const [open, setOpen] = useState(false)
  const w = t.qualifications
  const n = filterCount(topology, value)
  // B offers retired tags too: people still hold them (decision 11).
  const choosable = useMemo(() => unretired(topology), [topology])
  const setTags: Dispatch<SetStateAction<QualificationFilter>> = (next) =>
    onChange((cur) => ({ ...cur, tags: typeof next === 'function' ? next(cur.tags) : next }))
  return (
    <>
      <Button type="button" variant={n > 0 ? 'secondary' : 'outline'} onClick={() => setOpen(true)} aria-haspopup="dialog">
        <SlidersHorizontal aria-hidden /> {w.filter(n)}
      </Button>
      <FormSheet
        open={open}
        onClose={() => setOpen(false)}
        title={w.filterTitle}
        footer={
          // biome-ignore lint/a11y/noStaticElementInteractions: only keeps the focus where it is; the buttons do the work
          <div className="flex flex-wrap justify-end gap-2" onMouseDown={keepFocusInBox}>
            <Button
              type="button"
              variant="outline"
              disabled={!isQualificationFiltering(value)}
              onClick={() => onChange((cur) => (cur.tab === 'picker' ? { ...cur, picker: { ...noPickerFilter, join: cur.picker.join } } : { ...cur, tags: noFilter }))}
            >
              {w.clearFilter}
            </Button>
            <Button type="button" onClick={() => setOpen(false)}>
              {w.done}
            </Button>
          </div>
        }
      >
        {/* biome-ignore lint/a11y/noStaticElementInteractions: only keeps the focus where it is; the buttons do the work */}
        <div onMouseDown={keepFocusInBox}>
          <Tabs value={value.tab} onValueChange={(tab) => onChange((cur) => ({ ...cur, tab }))}>
            <TabList label={w.filterTabs}>
              <Tab value="picker">{w.tabPicker}</Tab>
              <Tab value="tags">{w.tabTags}</Tab>
              <Tab value="old">{w.tabOld}</Tab>
            </TabList>
            <TabPanel value="picker" className="grid gap-4">
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
                <Segmented
                  label={w.join}
                  layout="fit"
                  value={value.picker.join}
                  options={[
                    { value: 'or', label: w.joinOr },
                    { value: 'and', label: w.joinAnd },
                  ]}
                  onChange={(join) => onChange((cur) => ({ ...cur, picker: { ...cur.picker, join } }))}
                />
                <span className="text-sm text-muted-foreground">{value.picker.join === 'and' ? w.joinAndHint : w.joinOrHint}</span>
              </div>
              <QualificationPicker
                mode="filter"
                topology={choosable}
                draft={value.picker.draft}
                saved={noPickerFilter.draft}
                problems={[]}
                warnings={[]}
                shown={false}
                onChange={(draft) => onChange((cur) => ({ ...cur, picker: { ...cur.picker, draft } }))}
              />
            </TabPanel>
            <TabPanel value="tags">
              <TagField topology={topology} value={value.tags} onChange={setTags} />
            </TabPanel>
            <TabPanel value="old">
              <OldChips topology={topology} value={value.tags} onChange={setTags} />
            </TabPanel>
          </Tabs>
        </div>
      </FormSheet>
    </>
  )
}
