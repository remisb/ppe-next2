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

/** What the Migris tag tells when pointed at or tapped: the submission, the status, the answer's day and the notes. */
export function migrisHelp(m: Migris | null): HelpItem[] {
  if (!m) return [t.migris.notSubmitted]
  const items: HelpItem[] = [
    { title: t.migris.submittedOn, detail: formatDay(m.submitted_on) },
    { title: t.migris.status, detail: t.migris.statuses[m.status] },
  ]
  if (m.responded_on) items.push({ title: t.migris.respondedOn, detail: formatDay(m.responded_on) })
  if (m.notes) items.push({ title: t.migris.notes, detail: m.notes })
  return items
}

/**
 * The Migris tag (WARE-70), on the record and in the Employees list: an
 * outline tag, grey "Migris" until the documents are submitted, then orange
 * with the submission day. Pointing at it tells the rest, which a screen
 * reader hears as its description. On the record a tap, a click or Enter
 * opens it too (HelpPopover); in a list row, which opens the record on a
 * click (InControl), it is a tooltip, as IssueBadge is there, and a tap opens
 * the record, whose tag tells it. Shown only to a reader of the profile, of
 * which Migris is part: without it, Migris reads null and would look not
 * submitted. Its callers show it by lib/migris.ts's showsMigrisTag (WARE-72).
 */
export function MigrisTag({ migris, className }: { migris: Migris | null; className?: string }) {
  const inControl = use(InControl)
  const label = migris ? `${t.migris.tag} ${formatDay(migris.submitted_on)}` : t.migris.tag
  const help = { body: migrisHelp(migris) }
  const look = cn(badgeVariants({ variant: 'outline' }), 'font-normal', migris ? 'border-warning text-warning' : 'text-muted-foreground', className)
  const face = (
    <>
      <Tag aria-hidden />
      {label}
    </>
  )
  if (inControl) {
    return (
      <HelpTooltip title={label} help={help}>
        <span data-slot="badge" className={look}>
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
      <UpdateSheet open={sheet === 'update' && employee.migris !== null} employee={employee} onClose={() => setSheet(null)} onSaved={saved} />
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

/** Update Migris…: Migris's answer, the day it came and notes. */
function UpdateSheet({ open, employee, onClose, onSaved }: { open: boolean; employee: Employee; onClose: () => void; onSaved: (message: string) => void }) {
  const { client } = useApi()
  const formId = useId()
  const m = employee.migris
  const [status, setStatus] = useState<MigrisStatus>('waiting')
  const [respondedOn, setRespondedOn] = useState('')
  const [notes, setNotes] = useState('')
  const [problem, setProblem] = useState<string>()
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open || !m) return
    setStatus(m.status)
    setRespondedOn(m.responded_on ?? '')
    setNotes(m.notes)
    setProblem(undefined)
    setFailure(undefined)
  }, [open, m])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!m) return
    const p = problem ?? (respondedOn && respondedOn < m.submitted_on ? t.migris.answerBeforeSubmitted : undefined)
    setProblem(p)
    if (p) return
    setBusy(true)
    setFailure(undefined)
    try {
      await client.employees.updateMigris(employee.id, { status, responded_on: respondedOn || null, notes })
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
            <Select {...controlProps(p)} value={status} onChange={(e) => setStatus(e.target.value as MigrisStatus)}>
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
