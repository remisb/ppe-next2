import type { Company, Employee, Employment } from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { DateInput } from '@ppe/ui/components/date-input'
import { Field, Select, controlProps } from '@ppe/ui/components/field'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { useAction } from '@ppe/ui/lib/use-action'
import { errorText, useLoad } from '@ppe/ui/lib/use-load'
import { Pencil, Trash2 } from 'lucide-react'
import { type ComponentProps, type FormEvent, useEffect, useId, useState } from 'react'

import { t } from '@/i18n'
import { todayIn } from '@/lib/assets'
import { CompanyShort } from '@/components/company-short'
import { type PeriodDraft, type PeriodErrors, checkEnd, checkPeriod, defaultCompanyId, jobCompany, openEmployments, periodText } from '@/lib/employment'

/** A candidate's or a former employee's badge; an employee has none. */
export function StatusBadge({ status, className }: { status: Employee['status']; className?: string }) {
  if (status === 'employee') return null
  return (
    <Badge variant={status === 'candidate' ? 'outline' : 'secondary'} className={className}>
      {t.employment.status[status]}
    </Badge>
  )
}

/**
 * A sheet to open. Move and End act on one open employment: `job`, else the only one open, else
 * the sheet asks which (a person may be employed by several companies at once, WARE-88).
 */
export type EmploymentSheet = { kind: 'employ' } | { kind: 'move'; job?: Employment } | { kind: 'end'; job?: Employment } | { kind: 'edit'; job: Employment }

/**
 * Employ…, Move to Another Company…, End Employment… and a period's Edit, held
 * by the employee's record (WARE-66), so the section's buttons and Actions ▾
 * open the same sheets, on whichever tab is open. onSaved has the message.
 */
export function useEmploymentSheets(employee: Employee | undefined, timeZone: string | undefined, onSaved: (message: string) => void) {
  const [sheet, setSheet] = useState<EmploymentSheet | null>(null)
  const saved = (message: string) => {
    setSheet(null)
    onSaved(message)
  }
  const element = employee ? (
    <>
      <PeriodSheet sheet={sheet?.kind === 'end' ? null : sheet} employee={employee} timeZone={timeZone} onClose={() => setSheet(null)} onSaved={saved} />
      <EndSheet sheet={sheet?.kind === 'end' ? sheet : null} employee={employee} timeZone={timeZone} onClose={() => setSheet(null)} onSaved={saved} />
    </>
  ) : null
  return { open: setSheet, element }
}

/**
 * The person's employment: every company they are employed by now and from
 * when (several at once, WARE-88), the earlier periods, and, with Manage
 * employee profiles, Employ… (by another company too),
 * Move to Another Company…, End Employment… and each period's Edit and
 * Remove (for one entered by mistake). Every change answers with the employee,
 * handed to onChanged.
 */
export function EmploymentSection({
  employee,
  onOpen,
  onChanged,
}: {
  employee: Employee
  /** Opens a sheet (useEmploymentSheets, held by the record). */
  onOpen: (sheet: EmploymentSheet) => void
  /** A period removed: the record reloads. */
  onChanged: () => void
}) {
  const { client } = useApi()
  const manages = useSession().can('employee.profile.write')
  const jobs = employee.employments ?? []
  const opens = openEmployments(jobs)
  const earlier = jobs.filter((m) => m.ended_on !== null)
  const employedId = useId()
  const earlierId = useId()
  const setSheet = onOpen
  const [done, setDone] = useState('')
  const action = useAction()

  const remove = async (m: Employment) => {
    const ok = await action.run(() => client.employees.removeEmployment(employee.id, m.id), {
      confirm: t.employment.confirmRemove(m.company_name, periodText(m)),
    })
    if (ok) {
      setDone(t.employment.removed)
      onChanged()
    }
  }

  const periodTools = (m: Employment) =>
    manages ? (
      <span className="flex shrink-0 gap-1">
        <Button size="icon-sm" variant="ghost" aria-label={t.employment.editPeriod(m.company_name)} title={t.employment.editPeriod(m.company_name)} onClick={() => setSheet({ kind: 'edit', job: m })}>
          <Pencil aria-hidden />
        </Button>
        <Button size="icon-sm" variant="ghost" aria-label={t.employment.removePeriod(m.company_name)} title={t.employment.removePeriod(m.company_name)} onClick={() => void remove(m)}>
          <Trash2 aria-hidden />
        </Button>
      </span>
    ) : null

  return (
    <section aria-labelledby="employment-heading" className="mb-6 border-b border-border pb-4 text-sm sm:max-w-2xl">
      <div className="flex min-h-12 flex-wrap items-center justify-between gap-2 pt-2">
        <h2 id="employment-heading" className="font-semibold">
          {t.employment.title}
        </h2>
        {manages ? (
          <div className="flex flex-wrap gap-2">
            {opens.length > 0 ? (
              <>
                <Button size="sm" variant="outline" onClick={() => setSheet({ kind: 'move' })}>
                  {t.employment.move}
                </Button>
                <Button size="sm" variant="outline" onClick={() => setSheet({ kind: 'end' })}>
                  {t.employment.end}
                </Button>
              </>
            ) : null}
            {/* Someone employed now may be employed by another company too (WARE-88). */}
            <Button size="sm" variant="outline" onClick={() => setSheet({ kind: 'employ' })}>
              {t.employment.employ}
            </Button>
          </div>
        ) : null}
      </div>
      {opens.length > 0 ? (
        <div>
          <h3 id={employedId} className="text-muted-foreground">
            {t.employment.employedBy}
          </h3>
          <ul aria-labelledby={employedId} className="mt-1 divide-y divide-border">
            {opens.map((m) => (
              <li key={m.id} className="flex items-start justify-between gap-2 py-1.5">
                <span className="min-w-0">
                  {/* By its internal code, as the header (WARE-87); the sheets and their buttons name it in full. */}
                  <CompanyShort company={jobCompany(m)} className="block font-medium" />
                  <span className="block text-muted-foreground">{periodText(m)}</span>
                </span>
                {periodTools(m)}
              </li>
            ))}
          </ul>
        </div>
      ) : (
        <p className="text-muted-foreground">{employee.status === 'candidate' ? t.employment.candidateNote : t.employment.formerNote}</p>
      )}
      {earlier.length > 0 ? (
        <div className="mt-3">
          <h3 id={earlierId} className="text-muted-foreground">
            {t.employment.earlier}
          </h3>
          <ul aria-labelledby={earlierId} className="mt-1 divide-y divide-border">
            {earlier.map((m) => (
              <li key={m.id} className="flex items-center justify-between gap-2 py-1.5">
                <span className="min-w-0">
                  <CompanyShort company={jobCompany(m)} className="block" />
                  <span className="block text-muted-foreground">{periodText(m)}</span>
                </span>
                {periodTools(m)}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      <p role="status" className="mt-2 text-muted-foreground empty:hidden">
        {done}
      </p>
      {action.error ? (
        <p role="alert" className="mt-2 text-destructive">
          {errorText(action.error)}
        </p>
      ) : null}
    </section>
  )
}

/** Employ…, Move to Another Company… and a period's Edit: the company and the days. */
function PeriodSheet({
  sheet,
  employee,
  timeZone,
  onClose,
  onSaved,
}: {
  sheet: Exclude<EmploymentSheet, { kind: 'end' }> | null
  employee: Employee
  timeZone: string | undefined
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const formId = useId()
  const companies = useLoad(() => (sheet ? client.companies.list() : Promise.resolve<Company[]>([])), [sheet !== null])
  const editing = sheet?.kind === 'edit' ? sheet.job : undefined
  const move = sheet?.kind === 'move'
  const [d, setD] = useState<PeriodDraft>({ companyId: '', startedOn: '', endedOn: '' })
  // Move's open employment it moves from: asked only while several are open (WARE-88).
  const [fromId, setFromId] = useState('')
  const [errors, setErrors] = useState<PeriodErrors & { fromId?: string }>({})
  const [notDate, setNotDate] = useState<{ startedOn?: string | undefined; endedOn?: string | undefined }>({})
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)
  const jobs = employee.employments ?? []
  const opens = openEmployments(jobs)
  const from = move ? opens.find((m) => m.id === fromId) : undefined

  // Employ and Move offer the companies not employing the person now; Edit every one.
  const choices = (companies.data ?? []).filter((c) => editing || !opens.some((m) => m.company_id === c.id))
  // A period at a company deleted since keeps it as a choice.
  const keeps = editing && !choices.some((c) => c.id === editing.company_id) ? { id: editing.company_id, name: editing.company_name } : null

  useEffect(() => {
    if (!sheet) return
    setD(
      editing
        ? { companyId: editing.company_id, startedOn: editing.started_on ?? '', endedOn: editing.ended_on ?? '' }
        : { companyId: move ? '' : defaultCompanyId(choices), startedOn: todayIn(timeZone), endedOn: '' },
    )
    setFromId(sheet.kind === 'move' ? (sheet.job?.id ?? (opens.length === 1 ? opens[0]!.id : '')) : '')
    setErrors({})
    setNotDate({})
    setFailure(undefined)
  }, [sheet, companies.data, timeZone])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!sheet) return
    const v: PeriodErrors & { fromId?: string } = checkPeriod(d, jobs, editing ? { editing } : from ? { move: from } : {})
    if (move && !from) v.fromId = t.employment.chooseCompany
    setErrors(v)
    setFailure(undefined)
    if (Object.keys(v).length > 0 || notDate.startedOn || notDate.endedOn) return
    const company = choices.find((c) => c.id === d.companyId)?.name ?? keeps?.name ?? ''
    setBusy(true)
    try {
      if (editing) {
        await client.employees.updateEmployment(employee.id, editing.id, { company_id: d.companyId, started_on: d.startedOn || null, ended_on: d.endedOn || null })
        onSaved(t.employment.saved)
      } else if (from) {
        await client.employees.employ(employee.id, { company_id: d.companyId, started_on: d.startedOn || null, end_current: true, from_employment_id: from.id })
        onSaved(t.employment.moved(employee.full_name, company))
      } else {
        await client.employees.employ(employee.id, { company_id: d.companyId, started_on: d.startedOn || null })
        onSaved(t.employment.employed(employee.full_name, company))
      }
    } catch (err) {
      setFailure(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const title = editing ? t.employment.editTitle(editing.company_name) : move ? t.employment.moveTitle(employee.full_name) : t.employment.employTitle(employee.full_name)
  const description = editing ? t.employment.editDescription : move ? t.employment.moveDescription : t.employment.employDescription
  return (
    <FormSheet
      open={sheet !== null}
      onClose={onClose}
      title={title}
      description={description}
      footer={
        <FormSheetActions form={formId} onCancel={onClose} busy={busy} submitLabel={editing ? undefined : move ? t.employment.moveButton : t.employment.employButton} />
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4 sm:grid-cols-2" noValidate>
        {move && opens.length > 1 ? (
          <Field label={t.employment.moveFrom} required error={errors.fromId} className="sm:col-span-2">
            {(p) => <OpenSelect {...controlProps(p)} opens={opens} value={fromId} onChange={setFromId} />}
          </Field>
        ) : null}
        <Field label={t.employment.company} required error={errors.companyId} className="sm:col-span-2">
          {(p) => (
            <Select {...controlProps(p)} value={d.companyId} onChange={(e) => setD((cur) => ({ ...cur, companyId: e.target.value }))}>
              <option value="">{t.employment.chooseCompany}</option>
              {keeps ? <option value={keeps.id}>{keeps.name}</option> : null}
              {choices.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          )}
        </Field>
        <Field label={t.employment.startedOn} required={move} error={notDate.startedOn ?? errors.startedOn}>
          {(p) => (
            <DateInput
              {...controlProps(p)}
              value={d.startedOn}
              min={from?.started_on ?? undefined}
              onChange={(v, problem) => {
                setD((cur) => ({ ...cur, startedOn: v }))
                setNotDate((n) => ({ ...n, startedOn: problem }))
              }}
            />
          )}
        </Field>
        {editing ? (
          <Field label={t.employment.endedOn} hint={t.employment.endedOnHint} error={notDate.endedOn ?? errors.endedOn}>
            {(p) => (
              <DateInput
                {...controlProps(p)}
                value={d.endedOn}
                min={d.startedOn || undefined}
                onChange={(v, problem) => {
                  setD((cur) => ({ ...cur, endedOn: v }))
                  setNotDate((n) => ({ ...n, endedOn: problem }))
                }}
              />
            )}
          </Field>
        ) : null}
        {failure ? (
          <p role="alert" className="text-sm text-destructive sm:col-span-2">
            {failure}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}

/** One of the open employments, by its company's name: Move's From company and End's Company. */
function OpenSelect({
  opens,
  value,
  onChange,
  ...rest
}: Omit<ComponentProps<typeof Select>, 'value' | 'onChange'> & { opens: readonly Employment[]; value: string; onChange: (id: string) => void }) {
  return (
    <Select {...rest} value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{t.employment.chooseCompany}</option>
      {opens.map((m) => (
        <option key={m.id} value={m.id}>
          {m.company_name}
        </option>
      ))}
    </Select>
  )
}

/**
 * End Employment…: the day the person left the company. They become a former
 * employee once no other employment is open (WARE-88).
 */
function EndSheet({
  sheet,
  employee,
  timeZone,
  onClose,
  onSaved,
}: {
  sheet: Extract<EmploymentSheet, { kind: 'end' }> | null
  employee: Employee
  timeZone: string | undefined
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const formId = useId()
  const opens = openEmployments(employee.employments ?? [])
  const [jobId, setJobId] = useState('')
  const [day, setDay] = useState('')
  const [problem, setProblem] = useState<string>()
  const [jobProblem, setJobProblem] = useState<string>()
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)
  const job = opens.find((m) => m.id === jobId)
  const staying = opens.filter((m) => m.id !== jobId)

  useEffect(() => {
    if (!sheet) return
    setJobId(sheet.job?.id ?? (opens.length === 1 ? opens[0]!.id : ''))
    setDay(todayIn(timeZone))
    setProblem(undefined)
    setJobProblem(undefined)
    setFailure(undefined)
  }, [sheet, timeZone])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!sheet) return
    setJobProblem(job ? undefined : t.employment.chooseCompany)
    const p = problem ?? checkEnd(day, job ?? { started_on: null })
    setProblem(p)
    if (p || !job) return
    setBusy(true)
    setFailure(undefined)
    try {
      await client.employees.endEmployment(employee.id, job.id, day)
      onSaved(t.employment.ended(employee.full_name, job.company_name))
    } catch (err) {
      setFailure(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const description = !job
    ? t.employment.endChoose
    : staying.length > 0
      ? t.employment.endDescriptionStays(job.company_name, staying.map((m) => m.company_name).join(', '))
      : t.employment.endDescription(job.company_name)
  return (
    <FormSheet
      open={sheet !== null}
      onClose={onClose}
      title={t.employment.endTitle(employee.full_name)}
      description={description}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={busy} submitLabel={t.employment.endButton} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4" noValidate>
        {opens.length > 1 ? (
          <Field label={t.employment.company} required error={jobProblem}>
            {(p) => <OpenSelect {...controlProps(p)} opens={opens} value={jobId} onChange={setJobId} />}
          </Field>
        ) : null}
        <Field label={t.employment.endedOn} required hint={t.employment.endedOnHint} error={problem}>
          {(p) => (
            <DateInput
              {...controlProps(p)}
              value={day}
              min={job?.started_on ?? undefined}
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
