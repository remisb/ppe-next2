import type { Employee, Migris, MigrisStatus } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { badgeVariants } from '@ppe/ui/components/badge'
import { DateInput } from '@ppe/ui/components/date-input'
import { Field, Select, Textarea, controlProps } from '@ppe/ui/components/field'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { type HelpItem, HelpPopover, HelpTooltip, InControl } from '@ppe/ui/components/tooltip'
import { formatDay } from '@ppe/ui/lib/dates'
import { errorText } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { Tag } from 'lucide-react'
import { type FormEvent, use, useEffect, useId, useState } from 'react'

import { t } from '@/i18n'
import { todayIn } from '@/lib/assets'
import type { MigrisView } from '@/lib/migris'

/** What the Migris tag tells when pointed at or tapped: the submission, the waiting time and decision (WARE-73), the answer, the permit's day and the notes. */
export function migrisHelp(m: Migris | null, view: MigrisView): HelpItem[] {
  if (!m) return [t.migris.notSubmitted]
  const items: HelpItem[] = [{ title: t.migris.submittedOn, detail: formatDay(m.submitted_on) }]
  if (view.kind === 'waiting') {
    items.push({ title: t.migris.waitingFor, detail: t.migris.weeks(view.weeks) })
    // Past the indicative decision, how late it is rather than a forecast moved on (Dormantas).
    if (view.lateWeeks === null) items.push({ title: t.migris.decisionOn, detail: formatDay(view.decisionOn) })
    else items.push({ title: t.migris.late, detail: view.lateWeeks === 0 ? t.migris.lateUnderHalf : t.migris.weeks(view.lateWeeks) })
  }
  items.push({ title: t.migris.status, detail: t.migris.statuses[m.status] })
  if (m.responded_on) items.push({ title: t.migris.respondedOn, detail: formatDay(m.responded_on) })
  if (m.valid_until) items.push({ title: t.migris.validUntil, detail: formatDay(m.valid_until) })
  if (m.notes) items.push({ title: t.migris.notes, detail: m.notes })
  return items
}

/** The tag's words and colour (tokens only: green success, yellow the warning token, red destructive). */
function tagFace(view: MigrisView): { label: string; tone: string } {
  switch (view.kind) {
    case 'notSubmitted':
      return { label: t.migris.tag, tone: 'text-muted-foreground' }
    case 'waiting':
      return {
        label: `${t.migris.tag} ${t.migris.weeks(view.weeks)}`,
        tone: { green: 'border-success text-success', yellow: 'border-warning text-warning', red: 'border-destructive text-destructive' }[view.tone],
      }
    case 'ending':
      return view.ended
        ? { label: t.migris.ended(formatDay(view.validUntil)), tone: 'border-destructive text-destructive' }
        : { label: t.migris.ends(formatDay(view.validUntil)), tone: 'border-warning text-warning' }
  }
}

/**
 * The Migris tag, on the record and in the Employees list, as lib/migris.ts's
 * migrisView says (none for null): a candidate not submitted grey; waiting,
 * the weeks since submitting in green, yellow or red (Dormantas, WARE-73);
 * once answered nothing, unless the permit is ending or has ended. Pointing at
 * it tells the rest, which a screen reader hears as its description. On the
 * record a tap, a click or Enter opens it too (HelpPopover); in a list row,
 * which opens the record on a click (InControl), it is a tooltip, as
 * IssueBadge is there, and a tap opens the record. Shown only to a reader of
 * the profile, of which Migris is part: without it, Migris reads null.
 */
export function MigrisTag({ migris, view, className }: { migris: Migris | null; view: MigrisView | null; className?: string }) {
  const inControl = use(InControl)
  if (!view) return null
  const { label, tone } = tagFace(view)
  const help = { body: migrisHelp(migris, view) }
  const look = cn(badgeVariants({ variant: 'outline' }), 'font-normal', tone, className)
  const face = (
    <>
      <Tag aria-hidden />
      {label}
    </>
  )
  if (inControl) {
    return (
      <HelpTooltip title={label} help={help}>
        <span data-slot="badge" data-tone={view.kind === 'waiting' ? view.tone : view.kind} className={look}>
          {face}
        </span>
      </HelpTooltip>
    )
  }
  return (
    <HelpPopover
      title={label}
      help={help}
      className={cn(
        look,
        'relative cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-ring',
        // A touch target of 44px around the small tag, as for every control.
        'pointer-coarse:after:absolute pointer-coarse:after:-inset-x-1 pointer-coarse:after:-inset-y-3',
      )}
    >
      {face}
    </HelpPopover>
  )
}

export type MigrisSheet = 'submit' | 'update'

/**
 * Submit for Migris… and Update Migris…, held by the employee's record so
 * Actions ▾ opens them on any tab. onSaved has the message.
 */
export function useMigrisSheets(employee: Employee | undefined, timeZone: string | undefined, onSaved: (message: string) => void) {
  const [sheet, setSheet] = useState<MigrisSheet | null>(null)
  const saved = (message: string) => {
    setSheet(null)
    onSaved(message)
  }
  const element = employee ? (
    <>
      <SubmitSheet open={sheet === 'submit'} employee={employee} timeZone={timeZone} onClose={() => setSheet(null)} onSaved={saved} />
      <UpdateSheet open={sheet === 'update' && employee.migris !== null} employee={employee} timeZone={timeZone} onClose={() => setSheet(null)} onSaved={saved} />
    </>
  ) : null
  return { open: setSheet, element }
}

/** Submit for Migris…: the day the documents went in, today by default. */
function SubmitSheet({
  open,
  employee,
  timeZone,
  onClose,
  onSaved,
}: {
  open: boolean
  employee: Employee
  timeZone: string | undefined
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const formId = useId()
  const [day, setDay] = useState('')
  const [problem, setProblem] = useState<string>()
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setDay(todayIn(timeZone))
    setProblem(undefined)
    setFailure(undefined)
  }, [open, timeZone])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const p = problem ?? (day ? undefined : t.migris.enterSubmitted)
    setProblem(p)
    if (p) return
    setBusy(true)
    setFailure(undefined)
    try {
      await client.employees.submitMigris(employee.id, day)
      onSaved(t.migris.submitted(employee.full_name))
    } catch (err) {
      setFailure(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const earlier = employee.migris
  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={t.migris.submitTitle(employee.full_name)}
      description={earlier ? t.migris.resubmitDescription(formatDay(earlier.submitted_on)) : t.migris.submitDescription}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={busy} submitLabel={t.migris.submitButton} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4" noValidate>
        <Field label={t.migris.submittedOn} required error={problem}>
          {(p) => (
            <DateInput
              {...controlProps(p)}
              value={day}
              onChange={(v, notDate) => {
                setDay(v)
                setProblem(notDate)
              }}
            />
          )}
        </Field>
        {failure ? (
          <p role="alert" className="text-sm text-destructive">
            {failure}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}

const statuses: readonly MigrisStatus[] = ['waiting', 'approved', 'rejected']

/**
 * Update Migris…: Migris's answer, the day it came, notes and, with Approved,
 * the permit's valid until day (WARE-73). Choosing an answer fills the day it
 * came with today when empty, so the answer is in and the person leaves the
 * Migris tab.
 */
function UpdateSheet({
  open,
  employee,
  timeZone,
  onClose,
  onSaved,
}: {
  open: boolean
  employee: Employee
  timeZone: string | undefined
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const formId = useId()
  const m = employee.migris
  const [status, setStatus] = useState<MigrisStatus>('waiting')
  const [respondedOn, setRespondedOn] = useState('')
  const [notes, setNotes] = useState('')
  const [validUntil, setValidUntil] = useState('')
  const [validProblem, setValidProblem] = useState<string>()
  const [problem, setProblem] = useState<string>()
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open || !m) return
    setStatus(m.status)
    setRespondedOn(m.responded_on ?? '')
    setNotes(m.notes)
    setValidUntil(m.valid_until ?? '')
    setValidProblem(undefined)
    setProblem(undefined)
    setFailure(undefined)
  }, [open, m])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!m) return
    const p = problem ?? (respondedOn && respondedOn < m.submitted_on ? t.migris.answerBeforeSubmitted : undefined)
    const approved = status === 'approved'
    const v = approved ? (validProblem ?? (validUntil && validUntil < (respondedOn || m.submitted_on) ? t.migris.validUntilBeforeAnswer : undefined)) : undefined
    setProblem(p)
    setValidProblem(v)
    if (p || v) return
    setBusy(true)
    setFailure(undefined)
    try {
      await client.employees.updateMigris(employee.id, { status, responded_on: respondedOn || null, notes, ...(approved ? { valid_until: validUntil || null } : {}) })
      onSaved(t.migris.updated(employee.full_name))
    } catch (err) {
      setFailure(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={t.migris.updateTitle(employee.full_name)}
      description={m ? t.migris.updateDescription(formatDay(m.submitted_on)) : ''}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={busy} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4 sm:grid-cols-2" noValidate>
        <Field label={t.migris.status} required>
          {(p) => (
            <Select
              {...controlProps(p)}
              value={status}
              onChange={(e) => {
                const next = e.target.value as MigrisStatus
                setStatus(next)
                if (next !== 'waiting' && !respondedOn) setRespondedOn(todayIn(timeZone))
              }}
            >
              {statuses.map((s) => (
                <option key={s} value={s}>
                  {t.migris.statuses[s]}
                </option>
              ))}
            </Select>
          )}
        </Field>
        <Field label={t.migris.respondedOn} hint={t.migris.respondedOnHint} error={problem}>
          {(p) => (
            <DateInput
              {...controlProps(p)}
              value={respondedOn}
              min={m?.submitted_on}
              onChange={(v, notDate) => {
                setRespondedOn(v)
                setProblem(notDate)
              }}
            />
          )}
        </Field>
        {status === 'approved' ? (
          <Field label={t.migris.validUntil} hint={t.migris.validUntilHint} error={validProblem}>
            {(p) => (
              <DateInput
                {...controlProps(p)}
                value={validUntil}
                min={respondedOn || m?.submitted_on}
                onChange={(v, notDate) => {
                  setValidUntil(v)
                  setValidProblem(notDate)
                }}
              />
            )}
          </Field>
        ) : null}
        <Field label={t.migris.notes} className="sm:col-span-2">
          {(p) => <Textarea {...controlProps(p)} rows={3} maxLength={2000} value={notes} onChange={(e) => setNotes(e.target.value)} />}
        </Field>
        {failure ? (
          <p role="alert" className="text-sm text-destructive sm:col-span-2">
            {failure}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}
