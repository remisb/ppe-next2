import type { Topology, TopologyGroup, TopologySummary } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { QualificationPicker, roleWords } from '@ppe/qualifications'
import { compactLines, draftFindings, labelIn, type OutlineEntry, type OutlineGroup, outline, type PickerDraft } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { Select } from '@ppe/ui/components/field'
import { ActionError, EmptyState, Loaded, PageHeader } from '@ppe/ui/components/states'
import { useAction } from '@ppe/ui/lib/use-action'
import { formatDate } from '@ppe/ui/lib/dates'
import { useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { type ReactNode, useId, useState } from 'react'

import { t } from '@/i18n'
import type { Route } from '@/lib/router'

import { TopologyCanvas, useTopologyView, ViewSwitch } from './qualifications-canvas'
import { DraftEditor } from './qualifications-draft'

/** The card preview starts empty; Start over and Clear the card return to it. */
const empty: PickerDraft = { holdings: [], order: [] }

const lang = () => currentLang()
const name = (labels: TopologyGroup['labels']) => labelIn(labels, lang())
const names = (items: readonly { labels: TopologyGroup['labels'] }[]) => items.map((x) => name(x.labels)).join(', ')

/** A group's rule as the outline says it: One, Many, One, required, Many, at least n. */
function ruleText(g: TopologyGroup): string {
  const w = t.qualifications
  if (g.choice === 'one') return g.min > 0 ? w.oneRequired : w.one
  return g.min > 0 ? w.atLeast(g.min) : w.many
}

/** The version picker's words for a version: its number, published on, or draft; the seed says so. */
function versionText(v: TopologySummary, timeZone: string | undefined): string {
  const w = t.qualifications
  const head = v.state === 'draft' || !v.published_at ? w.versionDraft(v.number) : w.versionPublished(v.number, formatDate(v.published_at, timeZone))
  return v.note === 'seeded by migration' ? `${head} · ${w.seeded}` : head
}

/**
 * The qualifications topology (ADR 0011, WARE-79): a version chosen by its
 * number in the address (else the newest published), as an outline and as
 * the card it builds, to try without saving; opened by See the
 * qualifications topology. Manage the qualifications topology adds Edit
 * draft, the draft's editor at /qualifications/draft (WARE-80).
 */
export function QualificationsPage({ route, navigate }: { route: Extract<Route, { name: 'qualifications' }>; navigate: (to: Route) => void }) {
  const { session } = useApi()
  if (route.draft && session?.can('competence.topology.write')) return <DraftEditor navigate={navigate} />
  return <VersionView route={route} navigate={navigate} />
}

function VersionView({ route, navigate }: { route: Extract<Route, { name: 'qualifications' }>; navigate: (to: Route) => void }) {
  const { client, session } = useApi()
  const editor = session?.can('competence.topology.write') ?? false
  const start = useAction()
  const [view, setView] = useTopologyView()
  const tz = useLoad(() => client.settings()).data?.timezone
  const versions = useLoad(() => client.qualifications.versions())
  const shown = route.version ?? versions.data?.find((v) => v.state === 'published')?.number
  const version = useLoad(() => (shown === undefined ? Promise.resolve(undefined) : client.qualifications.version(shown)), [shown])
  const pickerId = useId()
  const w = t.qualifications

  return (
    <>
      <PageHeader
        title={w.title}
        description={w.description}
        primary={
          editor
            ? {
                label: w.editDraft,
                disabled: start.pending,
                onClick: () =>
                  void start.run(() => client.qualifications.startDraft()).then((ok) => ok && navigate({ name: 'qualifications', draft: true })),
              }
            : undefined
        }
      />
      <ActionError error={start.error} />
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
          <Badge variant="secondary">{w.readOnly}</Badge>
          {editor ? null : w.readOnlyHint}
        </p>
        <div className="flex flex-wrap items-end gap-3">
          <ViewSwitch view={view} onChange={setView} />
        {versions.data && versions.data.length > 0 ? (
          <label htmlFor={pickerId} className="grid gap-1.5 text-sm font-medium sm:min-w-72">
            {w.version}
            <Select id={pickerId} value={shown ?? ''} onChange={(e) => navigate({ name: 'qualifications', version: Number(e.target.value) })}>
              {/* A number the address names that is no version: said so, beside the error below. */}
              {shown !== undefined && !versions.data.some((v) => v.number === shown) ? (
                <option value={shown} disabled>
                  {w.versionMissing(shown)}
                </option>
              ) : null}
              {versions.data.map((v) => (
                <option key={v.number} value={v.number}>
                  {versionText(v, tz)}
                </option>
              ))}
            </Select>
          </label>
        ) : null}
        </div>
      </div>
      <Loaded load={versions} empty={(vs) => !vs.some((v) => v.state === 'published') && route.version === undefined} emptyState={<EmptyState>{w.noneYet}</EmptyState>}>
        {() => (
          <Loaded load={version}>
            {(v) => (
              <div
                className={cn(
                  'grid items-start gap-6',
                  view === 'canvas'
                    ? 'xl:grid-cols-[minmax(0,1fr)_minmax(0,30rem)]'
                    : 'lg:grid-cols-[minmax(0,24rem)_minmax(0,1fr)] 2xl:grid-cols-[minmax(0,30rem)_minmax(0,1fr)]',
                )}
              >
                {view === 'canvas' ? <TopologyCanvas topology={v.body} editable={false} /> : <Outline topology={v.body} />}
                {/* Drawn afresh for each version: a choice in one may not be in the next. */}
                <Preview key={v.number} topology={v.body} />
              </div>
            )}
          </Loaded>
        )}
      </Loaded>
    </>
  )
}

/**
 * The outline as the draft's editor uses it: each group's and tag's name a
 * button that selects it ("group:<code>", "tag:<code>"), with its marks
 * (New, Retired, a problem) beside it.
 */
export interface OutlinePick {
  selected: string | null
  onSelect: (item: string) => void
  marks: ReadonlyMap<string, readonly string[]>
}

/** The topology as a list: on a phone and to a screen reader, what the canvas will draw. */
export function Outline({ topology, pick, extra }: { topology: Topology; pick?: OutlinePick | undefined; extra?: ReactNode }) {
  const headingId = useId()
  const w = t.qualifications
  return (
    <section aria-labelledby={headingId} className="grid gap-3 rounded-xl border border-border p-4">
      <div className="grid gap-1">
        <h2 id={headingId} className="text-base font-semibold">
          {w.outline}
        </h2>
        <p className="text-sm text-pretty text-muted-foreground">{w.outlineHint}</p>
      </div>
      <ul className="grid gap-4">
        {outline(topology).map((e) => (
          <li key={e.group.code}>
            <GroupLines node={e} entry={e} pick={pick} />
          </li>
        ))}
      </ul>
      {extra}
    </section>
  )
}

/** One group: its name, rule and code; who opens it; its description; its tags; its child groups, nested. */
function GroupLines({ node, entry, pick }: { node: OutlineGroup; entry?: OutlineEntry; pick?: OutlinePick | undefined }) {
  const w = t.qualifications
  const g = node.group
  const about = labelIn(g.description, lang())
  return (
    <div className="grid gap-1.5 text-sm">
      <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <ItemName item={`group:${g.code}`} label={name(g.labels)} pick={pick} className="font-semibold" />
        <span className="text-muted-foreground">
          · {ruleText(g)}
          {g.top ? ` · ${w.topLevel}` : null}
          {g.record ? ` · ${w.record}` : null}
        </span>
        <code className="text-xs text-muted-foreground">{g.code}</code>
        {g.retired ? <Badge variant="outline">{w.retired}</Badge> : null}
      </p>
      {entry && entry.openedBy.length > 0 ? (
        <p className="text-muted-foreground">
          {w.openedBy(names(entry.openedBy))}
          {entry.openedBy.length > 1 ? `: ${w.perTag}` : null}
        </p>
      ) : null}
      {entry && !entry.reached ? (
        <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-2 py-1">
          {w.notReached}
        </p>
      ) : null}
      {about ? <p className="text-pretty text-muted-foreground">{about}</p> : null}
      {node.tags.length > 0 ? (
        <ul className="grid gap-1 pl-4">
          {node.tags.map((x) => {
            const tagAbout = labelIn(x.tag.description, lang())
            return (
              <li key={x.tag.code} className="flex flex-wrap items-baseline gap-x-2">
                <ItemName
                  item={`tag:${x.tag.code}`}
                  label={name(x.tag.labels)}
                  pick={pick}
                  className={cn(x.tag.retired && 'text-muted-foreground line-through')}
                />
                <code className="text-xs text-muted-foreground">{x.tag.code}</code>
                {x.tag.retired ? <Badge variant="outline">{w.retired}</Badge> : null}
                {x.opens.length > 0 ? <span className="text-muted-foreground">→ {names(x.opens)}</span> : null}
                {x.alsoIn.length > 0 ? <span className="text-muted-foreground">({w.alsoIn(names(x.alsoIn))})</span> : null}
                {tagAbout ? <span className="basis-full text-pretty text-muted-foreground">{tagAbout}</span> : null}
              </li>
            )
          })}
        </ul>
      ) : null}
      {node.children.length > 0 ? (
        <ul className="grid gap-3 border-l-2 border-border pl-3">
          {node.children.map((c) => (
            <li key={c.group.code}>
              <GroupLines node={c} pick={pick} />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}

/** Edit Qualifications as the version builds it, for an empty card; the rules answer as on the staff app, and nothing is saved. */
export function Preview({ topology }: { topology: Topology }) {
  const headingId = useId()
  const w = t.qualifications
  const [draft, setDraft] = useState<PickerDraft>(empty)
  const [opening, setOpening] = useState(0)
  const found = draftFindings(topology, draft.holdings, [], [])
  const lines = compactLines(topology, draft.holdings, lang(), roleWords())
  return (
    <section aria-labelledby={headingId} className="grid gap-4 rounded-xl border border-border bg-muted/40 p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="grid gap-1">
          <h2 id={headingId} className="text-base font-semibold">
            {w.preview}
          </h2>
          <p className="text-sm text-pretty text-muted-foreground">{w.previewHint}</p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={draft.holdings.length === 0}
          onClick={() => {
            setDraft(empty)
            setOpening((n) => n + 1)
          }}
        >
          {w.clear}
        </Button>
      </div>
      <div className="grid gap-6 rounded-lg border border-border bg-background p-4">
        <QualificationPicker
          key={opening}
          topology={topology}
          draft={draft}
          saved={empty}
          problems={found.problems}
          warnings={found.warnings}
          shown
          onChange={setDraft}
        />
      </div>
      <div className="grid gap-1 rounded-lg border border-border bg-background p-4 text-sm">
        <p className="text-muted-foreground">{w.compact}</p>
        {lines.length === 0 ? (
          <p className="text-muted-foreground">{w.compactNone}</p>
        ) : (
          <ul className="grid gap-1">
            {lines.map((l) => (
              <li key={l}>{l}</li>
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}


/** An item's name: plain, or in the editor a button that selects it, with its marks. */
export function ItemName({ item, label, pick, className }: { item: string; label: string; pick?: OutlinePick | undefined; className?: string | undefined }) {
  if (!pick) return <span className={className}>{label}</span>
  const marks = pick.marks.get(item) ?? []
  return (
    <>
      <button
        type="button"
        aria-pressed={pick.selected === item}
        onClick={() => pick.onSelect(item)}
        className={cn(
          'min-h-8 rounded-md px-1.5 text-left underline-offset-4 hover:underline focus-visible:ring-2 focus-visible:ring-ring',
          pick.selected === item && 'bg-primary text-primary-foreground hover:no-underline',
          className,
        )}
      >
        {label}
      </button>
      {marks.map((m) => (
        <Badge key={m} variant={m === 'problem' ? 'destructive' : 'warning'}>
          {t.qualifications.marks[m as keyof typeof t.qualifications.marks] ?? m}
        </Badge>
      ))}
    </>
  )
}
