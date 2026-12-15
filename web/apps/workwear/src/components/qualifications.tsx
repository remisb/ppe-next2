import type { Employee, QualificationsView, Topology, TopologyFinding, TopologyHolding, TopologyTag } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import {
  buildCard,
  compactLines,
  draftFindings,
  findingsAt,
  type GroupNode,
  labelIn,
  type OptionNode,
  removeRecord,
  setRole,
  toggle,
} from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { DisclosureSection } from '@ppe/ui/components/disclosure-section'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { Segmented } from '@ppe/ui/components/segmented'
import { HelpTooltip } from '@ppe/ui/components/tooltip'
import { useLongPress } from '@ppe/ui/lib/long-press'
import { errorText } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { Info, Pencil, Plus, Trash2 } from 'lucide-react'
import { type FormEvent, useEffect, useId, useState } from 'react'

import { t } from '@/i18n'

/** A person's card and the topology it was built from, as the page loads them. */
export interface QualificationsData {
  card: QualificationsView
  topology: Topology
}

const lang = () => currentLang()
const roleWords = () => ({ main: t.qualifications.main, additional: t.qualifications.additional })

/** A group's rule after its name: "choose one", "any", "at least one". */
function ruleText(n: GroupNode): string {
  if (n.group.choice === 'one') return t.qualifications.one
  return n.group.min > 0 ? t.qualifications.atLeast(n.group.min) : t.qualifications.many
}

function findingText(f: TopologyFinding): string {
  return f.code === 'no_position' || f.code === 'welder_without_welding' ? t.qualifications.warnings[f.code] : t.qualifications.findings[f.code]
}

/** The amber notes: warnings never stop a save (no position, a Welder without Welding Capability). */
function Warnings({ warnings }: { warnings: readonly TopologyFinding[] }) {
  if (warnings.length === 0) return null
  return (
    <ul role="note" className="grid gap-1 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
      {warnings.map((w) => (
        <li key={`${w.code}:${w.tag ?? ''}`}>{findingText(w)}</li>
      ))}
    </ul>
  )
}

/**
 * The person's Qualifications (ADR 0011, WARE-77): one line per held position
 * (Main first), per Welding Capability record and for Other Skills, as the
 * Employees list will show them; a note when a rule tightened since the card
 * was saved; Edit Qualifications… with Manage qualifications.
 */
export function QualificationsSection({
  data,
  error,
  onEdit,
}: {
  data: QualificationsData | undefined
  error: unknown
  onEdit?: (() => void) | undefined
}) {
  const lines = data ? compactLines(data.topology, data.card.holdings, lang(), roleWords()) : []
  return (
    <DisclosureSection
      id="qualifications"
      title={t.qualifications.title}
      description={t.qualifications.description}
      defaultOpen
      action={
        onEdit && data ? (
          // A short Edit, its name the whole action's, as the record's other parts have: the long words covered the heading on a phone.
          <Button size="sm" variant="outline" aria-label={t.qualifications.edit} onClick={onEdit}>
            <Pencil aria-hidden /> {t.common.edit}
          </Button>
        ) : null
      }
    >
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {errorText(error)}
        </p>
      ) : !data ? null : (
        <div className="grid gap-3 text-sm sm:max-w-2xl">
          {data.card.problems.length > 0 ? (
            <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2">
              {t.qualifications.needsFixing} {onEdit ? t.qualifications.needsFixingHint : null}
            </p>
          ) : null}
          {lines.length === 0 ? (
            <p className="text-muted-foreground">{t.qualifications.none}</p>
          ) : (
            <ul className="grid gap-1.5">
              {lines.map((l) => (
                <li key={l}>{l}</li>
              ))}
            </ul>
          )}
          {lines.length > 0 ? <Warnings warnings={data.card.warnings} /> : null}
        </div>
      )}
    </DisclosureSection>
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
          {t.qualifications.retired}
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
          aria-label={t.qualifications.aboutTag(label)}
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
  holdings: TopologyHolding[]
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
          <button type="button" aria-label={t.qualifications.closeAbout} onClick={() => p.setInfo(null)} className="min-h-6 px-1 text-muted-foreground">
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

/**
 * Edit Qualifications…, built from the newest published topology: Positions
 * with Not held, Main or Additional each, a held one's groups under it;
 * Welding Capability's records, added and removed; Other Skills. A change
 * takes the choices under it with it (decision 14); a problem stops Save and
 * is shown where it is; a warning does not.
 */
function QualificationsSheet({
  open,
  employee,
  data,
  onClose,
  onSaved,
}: {
  open: boolean
  employee: Employee
  data: QualificationsData
  onClose: () => void
  onSaved: (card: QualificationsView, message: string) => void
}) {
  const { client } = useApi()
  const formId = useId()
  const [holdings, setHoldings] = useState<TopologyHolding[]>([])
  const [records, setRecords] = useState<string[]>([])
  const [info, setInfo] = useState<string | null>(null)
  const [shown, setShown] = useState(false)
  const [serverProblems, setServerProblems] = useState<TopologyFinding[]>([])
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setHoldings(data.card.holdings)
    setRecords([])
    setInfo(null)
    // A card a tightened rule breaks shows its problems at once.
    setShown(data.card.problems.length > 0)
    setServerProblems([])
    setFailure(undefined)
  }, [open, data])

  const topology = data.topology
  const found = draftFindings(topology, holdings, data.card.holdings, records)
  const problems = serverProblems.length > 0 ? serverProblems : found.problems
  const change = (hs: TopologyHolding[]) => {
    setHoldings(hs)
    setServerProblems([])
  }
  const draft: DraftProps = { topology, holdings, problems, shown, info, setInfo, onChange: change }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setShown(true)
    if (found.problems.length > 0) {
      // The first problem may be out of sight in a long sheet: bring it into view once drawn.
      requestAnimationFrame(() => document.getElementById(formId)?.querySelector('[role="alert"]')?.scrollIntoView({ block: 'center', behavior: 'smooth' }))
      return
    }
    setBusy(true)
    setFailure(undefined)
    try {
      const card = await client.qualifications.saveCard(employee.id, holdings)
      onSaved(card, t.qualifications.saved(employee.full_name))
    } catch (err) {
      if (err instanceof ApiError && err.findings) setServerProblems(err.findings as TopologyFinding[])
      setFailure(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const card = buildCard(topology, holdings, records)
  const positionProblems = shown ? findingsAt(problems, 'positions').filter((f) => !f.tag) : []
  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={t.qualifications.editTitle(employee.full_name)}
      description={t.qualifications.editDescription}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={busy} submitLabel={t.common.save} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-6" noValidate>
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
                            {t.qualifications.retired}
                          </Badge>
                        ) : null}
                      </span>
                      <Segmented
                        label={t.qualifications.roleOf(labelIn(o.tag.labels, lang()))}
                        layout="fit"
                        value={o.held ? (o.role ?? 'additional') : 'none'}
                        options={[
                          { value: 'none', label: t.qualifications.notHeld },
                          { value: 'main', label: t.qualifications.main },
                          { value: 'additional', label: t.qualifications.additional },
                        ]}
                        onChange={(v) => change(setRole(holdings, o.tag.code, v === 'none' ? null : v))}
                      />
                    </div>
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
                  <Button type="button" size="sm" variant="outline" onClick={() => setRecords([...records, crypto.randomUUID()])}>
                    <Plus aria-hidden /> {t.qualifications.add(name)}
                  </Button>
                </div>
                {top.records.length === 0 ? <p className="text-sm text-muted-foreground">{t.qualifications.noRecords}</p> : null}
                {top.records.map((r, i) => (
                  <div key={r.id} className="grid gap-3 rounded-lg border border-border p-3">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-sm font-medium">{t.qualifications.recordN(i + 1)}</span>
                      <Button
                        type="button"
                        size="icon-sm"
                        variant="ghost"
                        aria-label={t.qualifications.removeRecord(i + 1)}
                        onClick={() => {
                          change(removeRecord(holdings, r.id))
                          setRecords(records.filter((x) => x !== r.id))
                        }}
                      >
                        <Trash2 aria-hidden />
                      </Button>
                    </div>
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
              {top.node.options.length > 0 ? <GroupView node={top.node} depth={0} {...draft} /> : top.node.children.map((c) => <GroupView key={c.path} node={c} depth={0} {...draft} />)}
            </section>
          ) : null
        })}
        <Warnings warnings={found.warnings} />
        {shown && problems.length > 0 ? (
          <p role="alert" className="text-sm text-destructive">
            {t.qualifications.fixBeforeSaving}
          </p>
        ) : null}
        {failure ? (
          <p role="alert" className="text-sm text-destructive">
            {failure}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}

/**
 * Edit Qualifications…, held by the employee's record so the section and
 * Needs attention open the same sheet; onSaved has the saved card and the
 * message.
 */
export function useQualificationsSheet(employee: Employee | undefined, data: QualificationsData | undefined, onSaved: (card: QualificationsView, message: string) => void) {
  const [open, setOpen] = useState(false)
  const element =
    employee && data ? (
      <QualificationsSheet
        open={open}
        employee={employee}
        data={data}
        onClose={() => setOpen(false)}
        onSaved={(card, message) => {
          setOpen(false)
          onSaved(card, message)
        }}
      />
    ) : null
  return { open: () => setOpen(true), element }
}
