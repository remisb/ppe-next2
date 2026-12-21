import type { Employee, QualificationsView, Topology, TopologyFinding, TopologyHolding } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { CardEditor, Warnings, roleWords } from '@ppe/qualifications'
import { compactLines, draftFindings } from '@ppe/topology'
import { Button } from '@ppe/ui/components/button'
import { DisclosureSection } from '@ppe/ui/components/disclosure-section'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { errorText } from '@ppe/ui/lib/use-load'
import { Pencil } from 'lucide-react'
import { type FormEvent, useEffect, useId, useState } from 'react'

import { t } from '@/i18n'

/** A person's card and the topology it was built from, as the page loads them. */
export interface QualificationsData {
  card: QualificationsView
  topology: Topology
}

const lang = () => currentLang()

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
  // Counts openings: each one draws the editor afresh (a description left open closes).
  const [opening, setOpening] = useState(0)
  const [shown, setShown] = useState(false)
  const [serverProblems, setServerProblems] = useState<TopologyFinding[]>([])
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)
  // The version the card is built from: the page's, until a save is refused and a newer one is read (below).
  const [topology, setTopology] = useState(data.topology)
  const [changedTo, setChangedTo] = useState<number>()

  useEffect(() => {
    if (!open) return
    setHoldings(data.card.holdings)
    setRecords([])
    setOpening((n) => n + 1)
    // A card a tightened rule breaks shows its problems at once.
    setShown(data.card.problems.length > 0)
    setServerProblems([])
    setFailure(undefined)
    setTopology(data.topology)
    setChangedTo(undefined)
  }, [open, data])

  const found = draftFindings(topology, holdings, data.card.holdings, records)
  const problems = serverProblems.length > 0 ? serverProblems : found.problems
  const change = (hs: TopologyHolding[]) => {
    setHoldings(hs)
    setServerProblems([])
  }

  // The first problem (or the note that the topology changed) may be out of sight in a long sheet: bring it into view once drawn.
  const revealFirst = (what: string) =>
    requestAnimationFrame(() => document.getElementById(formId)?.querySelector(what)?.scrollIntoView?.({ block: 'center', behavior: 'smooth' }))
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setShown(true)
    if (found.problems.length > 0) {
      revealFirst('[role="alert"]')
      return
    }
    setBusy(true)
    setFailure(undefined)
    try {
      const card = await client.qualifications.saveCard(employee.id, holdings)
      onSaved(card, t.qualifications.saved(employee.full_name))
    } catch (err) {
      if (err instanceof ApiError && err.findings) {
        setServerProblems(err.findings as TopologyFinding[])
        // The server checks against the newest version: one published while the card was open is read now, so the
        // card is built from it, its findings drawn where they are and the choices it took away listed, nothing unsaved lost.
        const latest = await client.qualifications.topology().catch(() => undefined)
        if (latest && latest.number !== data.card.latest_version) {
          setTopology(latest.body)
          setChangedTo(latest.number)
        }
      }
      setFailure(errorText(err))
      revealFirst('[role="status"], [role="alert"]')
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={t.qualifications.editTitle(employee.full_name)}
      description={t.qualifications.editDescription}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={busy} submitLabel={t.common.save} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-6" noValidate>
        {changedTo ? (
          <p role="status" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
            {t.qualifications.topologyChanged(changedTo)}
          </p>
        ) : null}
        <CardEditor
          key={opening}
          topology={topology}
          holdings={holdings}
          records={records}
          problems={problems}
          warnings={found.warnings}
          shown={shown}
          onChange={change}
          onRecordsChange={setRecords}
        />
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
