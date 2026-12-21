import type { Employee, QualificationsView, Topology, TopologyFinding } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { QualificationPicker, Warnings, roleWords } from '@ppe/qualifications'
import { compactLines, draftFindings, draftOf, type PickerDraft } from '@ppe/topology'
import { Button } from '@ppe/ui/components/button'
import { DisclosureSection } from '@ppe/ui/components/disclosure-section'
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

/** Edit Qualifications in place, as the employee's record holds it (useQualificationsEdit). */
export interface QualificationsEdit {
  editing: boolean
  start: () => void
  cancel: () => void
  /** The picker's state while editing. */
  topology: Topology
  draft: PickerDraft
  saved: PickerDraft
  setDraft: (d: PickerDraft) => void
  problems: TopologyFinding[]
  warnings: TopologyFinding[]
  shown: boolean
  /** The newer topology version a refused save found, once read. */
  changedTo: number | undefined
  failure: string | undefined
  busy: boolean
  save: () => Promise<void>
}

/**
 * Edit Qualifications…, in place on the Qualifications tab (the qualification
 * picker, December 2026): held by the employee's record, so the draft outlives
 * a switch of tabs, and Overview's Needs attention starts the same edit. A
 * problem stops Save and is shown where it is; a warning does not. A save the
 * server refuses against a version published meanwhile reads that version and
 * builds the card from it, every unsaved choice kept.
 */
export function useQualificationsEdit(employee: Employee | undefined, data: QualificationsData | undefined, onSaved: (card: QualificationsView, message: string) => void): QualificationsEdit | undefined {
  const { client } = useApi()
  const [editing, setEditing] = useState(false)
  const [topology, setTopology] = useState<Topology | undefined>(data?.topology)
  const [saved, setSaved] = useState<PickerDraft>({ holdings: [], order: [] })
  const [draft, setDraftState] = useState<PickerDraft>({ holdings: [], order: [] })
  const [shown, setShown] = useState(false)
  const [serverProblems, setServerProblems] = useState<TopologyFinding[]>([])
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [changedTo, setChangedTo] = useState<number>()

  // Another person: an edit in progress ends with them.
  const id = employee?.id
  useEffect(() => {
    if (id !== undefined) setEditing(false)
  }, [id])

  if (!employee || !data) return undefined
  const version = topology ?? data.topology
  const found = draftFindings(version, draft.holdings, data.card.holdings, [])
  const problems = serverProblems.length > 0 ? serverProblems : found.problems

  const start = () => {
    // An edit in progress (started on the tab, then Needs attention) keeps its draft.
    if (editing) return
    const d = draftOf(data.topology, data.card.holdings)
    setTopology(data.topology)
    setSaved(d)
    setDraftState(d)
    // A card a tightened rule breaks shows its problems at once.
    setShown(data.card.problems.length > 0)
    setServerProblems([])
    setFailure(undefined)
    setChangedTo(undefined)
    setEditing(true)
  }
  const save = async () => {
    setShown(true)
    if (found.problems.length > 0) return
    setBusy(true)
    setFailure(undefined)
    try {
      const card = await client.qualifications.saveCard(employee.id, draft.holdings)
      setEditing(false)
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
    } finally {
      setBusy(false)
    }
  }
  return {
    editing,
    start,
    cancel: () => setEditing(false),
    topology: version,
    draft,
    saved,
    setDraft: (d) => {
      setDraftState(d)
      setServerProblems([])
    },
    problems,
    warnings: found.warnings,
    shown,
    changedTo,
    failure,
    busy,
    save,
  }
}

/**
 * The person's Qualifications (ADR 0011, WARE-77): one line per held position
 * (Main first), per Welding Capability record and for Other Skills, as the
 * People list shows them; a note when a rule tightened since the card was
 * saved; with Manage qualifications, Edit turns the part into the picker in
 * place, with Save and Cancel.
 */
export function QualificationsSection({ data, error, edit }: { data: QualificationsData | undefined; error: unknown; edit?: QualificationsEdit | undefined }) {
  const formId = useId()
  const lines = data ? compactLines(data.topology, data.card.holdings, lang(), roleWords()) : []
  const editing = !!edit?.editing && !!data

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void edit?.save().then(() => {
      // The first problem, or the note that the topology changed, may be out of sight: bring it into view once drawn.
      requestAnimationFrame(() => document.getElementById(formId)?.querySelector('[role="status"][data-changed], [role="alert"]')?.scrollIntoView?.({ block: 'center', behavior: 'smooth' }))
    })
  }

  return (
    <DisclosureSection
      id="qualifications"
      title={t.qualifications.title}
      description={t.qualifications.description}
      defaultOpen
      action={
        edit && data && !editing ? (
          // A short Edit, its name the whole action's, as the record's other parts have: the long words covered the heading on a phone.
          <Button size="sm" variant="outline" aria-label={t.qualifications.edit} onClick={edit.start}>
            <Pencil aria-hidden /> {t.common.edit}
          </Button>
        ) : null
      }
    >
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {errorText(error)}
        </p>
      ) : !data ? null : editing && edit ? (
        <form
          id={formId}
          aria-label={t.qualifications.editForm}
          onSubmit={submit}
          // Save or Cancel pressed while the box's list is open: the focus stays in the box, so the list does not close first
          // and move the button from under the pointer (the page grows shorter) before the click.
          onMouseDown={(e) => {
            if (e.target instanceof Element && e.target.closest('button') && document.activeElement?.getAttribute('role') === 'combobox') e.preventDefault()
          }}
          noValidate
          className="grid gap-4 sm:max-w-2xl"
        >
          {edit.changedTo ? (
            <p role="status" data-changed className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
              {t.qualifications.topologyChanged(edit.changedTo)}
            </p>
          ) : null}
          <QualificationPicker
            topology={edit.topology}
            draft={edit.draft}
            saved={edit.saved}
            problems={edit.problems}
            warnings={edit.warnings}
            shown={edit.shown}
            onChange={edit.setDraft}
          />
          {edit.failure ? (
            <p role="alert" className="text-sm text-destructive">
              {edit.failure}
            </p>
          ) : null}
          {/* On a phone the actions stay in reach at the foot of the screen, above the bar, while the card is long. */}
          <div className="sticky bottom-[var(--bottom-nav)] z-10 -mx-1 flex justify-end gap-2 border-t border-border bg-background/95 px-1 py-2 backdrop-blur">
            <Button type="button" variant="outline" onClick={edit.cancel} disabled={edit.busy}>
              {t.common.cancel}
            </Button>
            <Button type="submit" disabled={edit.busy}>
              {edit.busy ? t.common.saving : t.common.save}
            </Button>
          </div>
        </form>
      ) : (
        <div className="grid gap-3 text-sm sm:max-w-2xl">
          {data.card.problems.length > 0 ? (
            <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2">
              {t.qualifications.needsFixing} {edit ? t.qualifications.needsFixingHint : null}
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
