import { ApiError, type Employee, type HeldAsset } from '@ppe/api-client'
import { basePath, launcherHref } from '@ppe/routing'
import { useApi, useSession } from '@ppe/app-shell'
import { RecordChanges } from '@ppe/audit'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { DisclosureSection, OpenSections } from '@ppe/ui/components/disclosure-section'
import { Tab, TabList, TabPanel, Tabs } from '@ppe/ui/components/tabs'
import { ExportSheet } from '@ppe/ui/components/export-sheet'
import { Field, Select, controlProps } from '@ppe/ui/components/field'
import { SortMenu, SortableHead } from '@ppe/ui/components/sortable'
import { ActionError, Loaded } from '@ppe/ui/components/states'
import { Table, TableBody, TableCell, TableHeader, TableRow } from '@ppe/ui/components/table'
import { InControl } from '@ppe/ui/components/tooltip'
import { type SortColumn, type SortState, sortRows } from '@ppe/ui/lib/sort'
import { errorText, useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { Download, FileText, Pencil, RotateCcw } from 'lucide-react'
import { type FormEvent, type ReactNode, useEffect, useMemo, useRef, useState } from 'react'

import { CompaniesShort } from '@/components/company-short'
import { OrderStatusBadge } from '@/components/order-status'
import { formatDate } from '@/components/dashboard'
import { EmployeePhotos, useEmployeePhotos } from '@/components/employee-photos'
import { HeaderPhoto } from '@/components/employee-photo'
import { IdentitySection } from '@/components/identity-section'
import { DocumentsSection } from '@/components/documents-section'
import { EmploymentSection, StatusBadge, useEmploymentSheets } from '@/components/employment-section'
import { MigrisTag, useMigrisSheets } from '@/components/migris'
import { QualificationsSection, useQualificationsEdit } from '@/components/qualifications'
import { migrisView } from '@/lib/migris'
import { useFileDrop } from '@/lib/photo-drop'
import { employeeRecordActions } from '@/lib/employee-actions'
import { EmployeeForm } from '@/components/employee-form'
import { MergeEmployeesSheet } from '@/components/merge-employees-sheet'
import { HeldAssets, useAssetSheets } from '@/components/held-assets'
import { RecordPreview } from '@/components/record-preview'
import { EmployeeOverview, attentionFor, useOverviewData } from '@/components/employee-overview'
import { RelativeDate } from '@ppe/ui/components/relative-date'
import { linkVariants } from '@ppe/ui/components/link'
import { Fact, FactGrid } from '@ppe/ui/components/facts'
import { useAction } from '@ppe/ui/lib/use-action'
import { RecordHeader, RecordTitle } from '@ppe/ui/components/record-header'
import { PaneBar } from '@ppe/ui/components/list-detail'
import { BackButton } from '@ppe/ui/components/back-button'
import { isLang, languages, t } from '@/i18n'
import { type Due, type EmployeeItem, employeeItems, loadAllOrders, replacementsDue } from '@/lib/employee-items'
import { formatUsage } from '@/lib/history'
import { itemsGivenExportColumns } from '@/lib/items-given-export'
import { missingSizes } from '@/lib/missing-sizes'
import { type EmployeeTab, openTab, tabAttention, visibleTabs } from '@/lib/employee-page'
import { useOpenKey } from '@/lib/open-sections'
import { todayIn } from '@/lib/assets'
import { type Route, linkTo, pathOf } from '@/lib/router'
import { sizeRank } from '@/lib/sort'
import { clothingBands, clothingSizeLabel, formatMonths, formatSize } from '@/lib/utils'

import { MissingBadge, type SizeField, SizeFields, useSizesDraft } from './employees'

/**
 * Where the employee is shown (docs/ux/employee-page.md): beside the Employees
 * list (/people/<id>, from lg; instead of it on a narrow screen), whose
 * way out is Close or Back to the list; or on the employee's page
 * (/people/<id>/page), opened from anywhere else, whose way out goes back
 * where the person came from (back.label: "WE-000010"), else to Employees.
 */
export type EmployeePlace =
  | {
      page: false
      /** Back to the list, or Close beside it. */
      onClose: () => void
      /** Her name, code or sizes changed, or she was deleted: the list shows them too. */
      onChanged: () => void
    }
  | {
      page: true
      back: { label: string; onBack: () => void }
      /** The tab asked for (the address's ?tab=); Overview when none or one the viewer does not see. */
      tab: EmployeeTab | undefined
      onTab: (tab: EmployeeTab) => void
      /** Open Sizes in their fields once loaded (the Employee Dashboard's Add sizes). */
      editSizes?: boolean | undefined
    }

/**
 * One employee: details and size defaults, the items given to them with a
 * link to each receipt and when each is due for replacement, and items
 * ordered but not yet given. Items come from order snapshots, so they show
 * what was actually issued. New order and Reorder start Create Order for
 * them; Edit details is a tool, Merge and Delete are under ⋯. Changes lists
 * who changed their details and sizes, and when. The same parts beside the
 * list, in one column of sections closed at first, and on its page, in tabs
 * after an Overview (WARE-65, docs/ux/employee-page.md).
 */
export function EmployeeDetail({ id, place, navigate }: { id: string; place: EmployeePlace; navigate: (to: Route) => void }) {
  const onChanged = place.page ? () => {} : place.onChanged
  // Deleted: beside the list it closes; the page has nothing to go back to, so it opens the list.
  const onGone = place.page ? () => navigate({ name: 'employees' }) : place.onClose
  // The record's own address where it is shown: a merged record's link opens the kept one in the same place.
  const here = (other: string): Route => (place.page ? { name: 'employeePage', id: other } : { name: 'employee', id: other })
  const { client } = useApi()
  const session = useSession()
  // The name is everyone's; sizes take See employee sizes, the language, notes and photos See employee profiles.
  const seesSizes = session.can('employee.size.read')
  const seesProfile = session.can('employee.profile.read')
  const managesSizes = session.can('employee.size.write')
  const managesProfile = session.can('employee.profile.write')
  // Qualifications (ADR 0011, WARE-77): the card and the topology it is built from.
  const seesQualifications = session.can('competence.qualification.read')
  const managesQualifications = session.can('competence.qualification.write')
  const qualifications = useLoad(async () => {
    if (!seesQualifications) return undefined
    const [card, topology] = await Promise.all([client.qualifications.card(id), client.qualifications.topology()])
    return { card, topology: topology.body }
  }, [id, seesQualifications])
  const employee = useLoad(() => client.employees.get(id), [id])
  const orders = useLoad(() => loadAllOrders(client, { employee_id: id }), [id])
  const settings = useLoad(() => client.settings())
  const sizes = useLoad(() => client.sizes())
  // The assets held, read once for the record: the Overview, Company assets and Actions ▾ (WARE-66).
  const seesAssets = session.can('asset.sim.read') || session.can('asset.equipment.read')
  const heldAll = useLoad(() => (seesAssets ? client.assets.byEmployee(id) : Promise.resolve<HeldAsset[]>([])), [id, seesAssets])
  // What the record's sheets last did (Employ…, Give SIM, Return, a copied link), whichever tab is open.
  const [notice, setNotice] = useState('')
  const [editing, setEditing] = useState(false)
  const [merging, setMerging] = useState(false)
  const merges = session.can('employee.employee.merge')
  const action = useAction()
  // A record merged into another (Merge Employees): an old link opens the record kept.
  const mergedInto = employee.error instanceof ApiError && employee.error.isNotFound ? employee.error.existingId : undefined
  useEffect(() => {
    if (mergedInto && mergedInto !== id) navigate(here(mergedInto))
    // here changes with place only, which a mounted record keeps.
  }, [mergedInto, id, navigate])
  const givenKey = useOpenKey('employee.items-given')
  const orderedKey = useOpenKey('employee.items-ordered')
  const changesKey = useOpenKey('employee.changes')
  const photosKey = useOpenKey('employee.photos')
  // Photos are added from the Photos section or by dropping them anywhere on the employee.
  const photos = useEmployeePhotos({ id, full_name: employee.data?.full_name ?? '' }, () => {
    employee.reload()
    onChanged()
  })
  const drop = useFileDrop((files) => void photos.add(files), employee.data !== undefined && managesProfile)
  const defaultPhoto = photos.photos.data?.find((p) => p.is_default)
  // The card's Edit buttons turn its sizes, or the preferred language, into their fields in
  // place, one at a time. Closing gives focus back to the Edit the form hid.
  const [inPlace, setInPlace] = useState<'sizes' | 'language' | null>(null)
  const sizing = inPlace === 'sizes'
  const [focusField, setFocusField] = useState<SizeField>('height')
  const editSizesButton = useRef<HTMLButtonElement>(null)
  const editLanguageButton = useRef<HTMLButtonElement>(null)
  const openSizes = (field: SizeField) => {
    setFocusField(field)
    setInPlace('sizes')
  }
  // Focus goes back once the fields are gone and the Edit is drawn again: after React's commit, not a frame
  // later, which a Save (closing after an await) can reach before React has drawn it.
  const focusAfterClose = useRef<typeof editSizesButton | null>(null)
  const closeInPlace = () => {
    focusAfterClose.current = inPlace === 'language' ? editLanguageButton : editSizesButton
    setInPlace(null)
  }
  useEffect(() => {
    if (inPlace !== null || !focusAfterClose.current) return
    focusAfterClose.current.current?.focus()
    focusAfterClose.current = null
  }, [inPlace])
  const draft = useSizesDraft(sizing ? (employee.data ?? null) : null, () => {
    closeInPlace()
    employee.reload()
    onChanged()
  })
  const [language, setLanguage] = useState('')
  const [languageError, setLanguageError] = useState<string>()
  const openLanguage = (emp: Employee) => {
    setLanguage(emp.preferred_language ?? '')
    setLanguageError(undefined)
    setInPlace('language')
  }
  // The language is one of the employee's details, saved with the rest of them as they are.
  const saveLanguage = async (ev: FormEvent, emp: Employee) => {
    ev.preventDefault()
    const { first_name, last_name, code, height_cm, clothing_size, shoe_size, notes } = emp
    try {
      await client.employees.update(emp.id, {
        first_name,
        last_name,
        code,
        height_cm,
        clothing_size,
        shoe_size,
        notes,
        preferred_language: isLang(language) ? language : null,
      })
      closeInPlace()
      employee.reload()
    } catch (err) {
      setLanguageError(errorText(err))
    }
  }

  const items = useMemo(() => employeeItems(orders.data ?? []), [orders.data])
  const due = useMemo(() => replacementsDue(orders.data ?? [], new Date()), [orders.data])
  // What a Reorder would order: due within 30 days (or overdue) and not on an order already.
  const reorder = due.filter((d) => d.dueSoon && !d.reordered)
  const dueByLine = useMemo(() => new Map(due.map((d) => [d.item.key, d])), [due])
  const tz = settings.data?.timezone
  const e = employee.data
  const missing = e && seesSizes ? missingSizes(e) : { clothing: false, shoes: false }
  // The page's tabs: those the viewer sees, the one asked for if among them, and Needs attention's dots.
  const tabs = visibleTabs((p) => session.can(p))
  const tab = place.page ? openTab(place.tab, tabs) : 'overview'
  const overview = useOverviewData(id, place.page, heldAll.data)
  const attention = e
    ? attentionFor(
        e,
        { due, ordered: items.ordered, missing: seesSizes ? missing : null, today: todayIn(tz), qualificationProblems: qualifications.data?.card.problems.length },
        overview,
      )
    : []
  // Edit Sizes from Overview or Add sizes opens the fields at the size that is missing.
  const firstMissing: SizeField = missing.clothing ? 'clothing' : missing.shoes ? 'shoe' : 'height'
  // Add sizes (the Employee Dashboard): Sizes in their fields once she is loaded, once.
  const startSizes = place.page && place.editSizes === true && managesSizes
  const startedSizes = useRef(false)
  useEffect(() => {
    if (startSizes && e && !startedSizes.current) {
      startedSizes.current = true
      openSizes(firstMissing)
    }
    // openSizes and firstMissing are read once, when she has loaded.
  }, [startSizes, e])

  // Delete is here and under ⋯ in the table, never on a list row a phone scrolls past.
  const remove = (emp: Employee) =>
    action.run(
      async () => {
        await client.employees.remove(emp.id)
        onChanged()
        onGone()
      },
      {
        confirm: t.employees.confirmDelete(emp.full_name),
        // Leaving never returns company assets (assets brief §2): the API names the ones still held.
        mapError: (err) => {
          const held = err instanceof ApiError && err.isConflict ? /holds company assets: (.+)$/.exec(err.message) : null
          return held?.[1] ? new Error(t.assets.holdsAssets(held[1])) : err
        },
      },
    )

  // The record's sheets, held here so its sections and Actions ▾ open the same ones, on any tab (WARE-66).
  const employmentSheets = useEmploymentSheets(e, tz, (m) => {
    setNotice(m)
    employee.reload()
    onChanged()
  })
  // Submit for Migris… and Update Migris… (WARE-70), opened from Actions ▾.
  const migrisSheets = useMigrisSheets(e, tz, (m) => {
    setNotice(m)
    employee.reload()
    // The list beside it shows the tag too.
    onChanged()
  })
  // Edit Qualifications… (WARE-77), in place on the tab (the qualification picker), started from the section and Needs attention.
  const qualificationsEdit = useQualificationsEdit(e, qualifications.data, (_card, m) => {
    setNotice(m)
    qualifications.reload()
  })
  const holder = e ? { id: e.id, full_name: e.full_name, code: e.code } : undefined
  const assetSheets = useAssetSheets(holder, tz, settings.data?.sim_providers, (m) => {
    setNotice(m)
    heldAll.reload()
  })
  // Add Photo, a tool of the record: one picture opens Edit Photo, several are saved as they are.
  const photoInput = useRef<HTMLInputElement>(null)
  const startReorder = (emp: Employee, lines: readonly Due[]) =>
    navigate({
      name: 'createOrder',
      prefill: { employeeId: emp.id, items: lines.map((d) => ({ id: d.item.catalogueItemId, quantity: d.item.quantity })) },
    })
  // The record's actions (WARE-66): the main one by status, the tools, and Actions ▾ by area.
  const recordActions = (emp: Employee) =>
    employeeRecordActions(
      {
        status: emp.status,
        held: (overview.held ?? []).filter((h) => h.returned_date === null && h.not_returned_at === null),
        waiting: [...new Map(items.ordered.map((l) => [l.orderId, { id: l.orderId, record: l.recordNumber }])).values()],
        replace: reorder.length,
        hasPhoto: defaultPhoto !== undefined,
        migrisSubmitted: emp.migris !== null,
      },
      {
        employ: managesProfile,
        editDetails: managesProfile,
        photos: managesProfile,
        sizes: managesSizes && seesSizes,
        importDocument: session.can('personnel.document.write'),
        migris: managesProfile && seesProfile,
        merge: merges,
        remove: session.can('employee.employee.delete'),
        sim: session.can('asset.sim.write'),
        equipment: session.can('asset.equipment.write'),
      },
      {
        newOrder: () => navigate({ name: 'createOrder', prefill: { employeeId: emp.id, items: [] } }),
        reorder: () => startReorder(emp, reorder),
        editSizes: () => {
          if (place.page) place.onTab('workwear')
          openSizes(firstMissing)
        },
        employ: () => employmentSheets.open({ kind: 'employ' }),
        move: () => employmentSheets.open({ kind: 'move' }),
        // The sheet asks which employment ends while several are open (WARE-88).
        end: () => employmentSheets.open({ kind: 'end' }),
        giveSim: () => assetSheets.giveTo('SIM'),
        giveAsset: () => assetSheets.giveTo('EQUIPMENT'),
        returnAsset: (h) => assetSheets.startReturn(h),
        // Several held: where they are listed, Company assets on the page, its sections beside the list.
        returnAll: () => (place.page ? place.onTab('assets') : document.getElementById('held-sim')?.scrollIntoView({ block: 'start' })),
        openAsset: (h) => navigate({ name: 'asset', id: h.asset.id }),
        openOrder: (orderId) => navigate({ name: 'history', order: orderId }),
        editDetails: () => setEditing(true),
        addPhoto: () => photoInput.current?.click(),
        editPhoto: () => defaultPhoto && photos.edit(defaultPhoto),
        importDocument: () => window.location.assign(launcherHref('/docs-import/')),
        submitMigris: () => migrisSheets.open('submit'),
        updateMigris: () => migrisSheets.open('update'),
        copyLink: () =>
          void navigator.clipboard.writeText(new URL(basePath + pathOf({ name: 'employeePage', id: emp.id }), window.location.origin).href).then(
            () => setNotice(t.employees.recordActions.linkCopied(emp.full_name)),
            () => {},
          ),
        // Beside the list only: the same record the width of the screen, its way back to the list.
        openPage: place.page ? undefined : () => navigate({ name: 'employeePage', id: emp.id, from: t.employees.title }),
        merge: () => setMerging(true),
        remove: () => void remove(emp),
      },
    )

  // The parts, drawn once each and laid out below: in one column beside the list, in tabs on the page.
  const renderParts = (e: Employee) => {
    const reload = () => {
      employee.reload()
      onChanged()
    }
    // Sizes are what Create Order resolves from, so they are edited here, in place: the values become their fields.
    const sizesPart = seesSizes ? (
      <section aria-labelledby="sizes-heading">
        <div className="flex min-h-12 items-center justify-between gap-3 pt-2">
          <h2 id="sizes-heading" className="font-semibold">
            {t.employees.sizes}
          </h2>
          {sizing ? (
            <p className="text-muted-foreground">{t.employees.futureOnly}</p>
          ) : managesSizes ? (
            <Button ref={editSizesButton} size="sm" variant="outline" aria-label={t.employees.editSizes} onClick={() => openSizes('height')}>
              <Pencil aria-hidden /> {t.common.edit}
            </Button>
          ) : null}
        </div>
        {sizing ? (
          <form
            aria-label={t.employees.editSizesTitle(e.full_name)}
            onSubmit={draft.submit}
            onKeyDown={(ev) => {
              if (ev.key === 'Escape') {
                ev.preventDefault()
                closeInPlace()
              }
            }}
            className="grid gap-3 pt-2 pb-4 sm:grid-cols-3 sm:gap-4"
          >
            <SizeFields draft={draft} sizes={sizes.data} autoFocus={focusField} />
            {draft.error ? (
              <p role="alert" className="col-span-full text-destructive">
                {draft.error}
              </p>
            ) : null}
            <div className="col-span-full flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={closeInPlace}>
                {t.common.cancel}
              </Button>
              <Button type="submit" disabled={draft.busy}>
                {draft.busy ? t.common.saving : t.common.save}
              </Button>
            </div>
          </form>
        ) : (
          <FactGrid ruled={false} className="grid-cols-3 pt-2 pb-4">
            {/* As in the list: grey when a saved clothing size makes the height unnecessary. A missing size opens its field. */}
            <Fact label={t.employees.height}>
              {e.height_cm ? (
                t.employees.heightCm(e.height_cm)
              ) : (
                <SetMissing label={t.employees.height} optional={!missing.clothing} onClick={managesSizes ? () => openSizes('height') : undefined} />
              )}
            </Fact>
            <Fact label={t.employees.clothing}>
              {missing.clothing ? (
                <SetMissing label={t.employees.clothing} onClick={managesSizes ? () => openSizes('clothing') : undefined} />
              ) : (
                clothingSizeLabel(clothingBands(sizes.data?.clothing ?? []), e.clothing_size)
              )}
            </Fact>
            <Fact label={t.employees.shoes}>
              {missing.shoes ? <SetMissing label={t.employees.shoes} onClick={managesSizes ? () => openSizes('shoe') : undefined} /> : formatSize(e.shoe_size)}
            </Fact>
          </FactGrid>
        )}
      </section>
    ) : null
    // The preferred language, edited in place as the sizes are, and the notes. ruledAbove: below the sizes in one box.
    const profilePart = (ruledAbove: boolean) =>
      seesProfile ? (
        <div className={cn('grid gap-4 py-4', ruledAbove && 'border-t border-border')}>
          {inPlace === 'language' ? (
            <form
              aria-label={t.employees.editLanguage}
              onSubmit={(ev) => void saveLanguage(ev, e)}
              onKeyDown={(ev) => {
                if (ev.key === 'Escape') {
                  ev.preventDefault()
                  closeInPlace()
                }
              }}
              className="grid gap-4 sm:grid-cols-3 sm:items-end"
            >
              <Field label={t.employees.preferredLanguage}>
                {(p) => (
                  // Each language named in itself, as on Account.
                  <Select {...controlProps(p)} autoFocus value={language} onChange={(ev) => setLanguage(ev.target.value)}>
                    <option value="">{t.employees.notSet}</option>
                    {languages.map((l) => (
                      <option key={l.value} value={l.value} lang={l.value}>
                        {l.label}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
              <div className="flex justify-end gap-2 sm:col-span-2">
                <Button type="button" variant="outline" onClick={closeInPlace}>
                  {t.common.cancel}
                </Button>
                <Button type="submit">{t.common.save}</Button>
              </div>
              {languageError ? (
                <p role="alert" className="col-span-full text-destructive">
                  {languageError}
                </p>
              ) : null}
            </form>
          ) : (
            <div className="flex items-start justify-between gap-3">
              <dl>
                <Fact label={t.employees.preferredLanguage}>
                  <span lang={e.preferred_language ?? undefined}>{languages.find((l) => l.value === e.preferred_language)?.label ?? '–'}</span>
                </Fact>
              </dl>
              {managesProfile ? (
                <Button ref={editLanguageButton} size="sm" variant="outline" aria-label={t.employees.editLanguage} onClick={() => openLanguage(e)}>
                  <Pencil aria-hidden /> {t.common.edit}
                </Button>
              ) : null}
            </div>
          )}
          {e.notes ? (
            <dl>
              <dt className="text-muted-foreground">{t.employees.notes}</dt>
              <dd className="mt-0.5 whitespace-pre-line">{e.notes}</dd>
            </dl>
          ) : null}
        </div>
      ) : null
    // Flat, between two rules, as a pane's facts; while a part is edited in place, its rules are the focus colour.
    const ruled = (children: ReactNode, className?: string) => (
      <div className={cn('mb-6 border-y border-border text-sm transition-colors sm:max-w-2xl', inPlace && 'border-ring', className)}>{children}</div>
    )
    const employmentPart = <EmploymentSection employee={e} onOpen={employmentSheets.open} onChanged={reload} />
    const qualificationsPart = seesQualifications ? (
      <QualificationsSection data={qualifications.data} error={qualifications.error} edit={managesQualifications ? qualificationsEdit : undefined} />
    ) : null
    const photosPart = seesProfile ? <EmployeePhotos employee={e} state={photos} rememberAs={photosKey} /> : null
    const identityPart = <IdentitySection employeeId={e.id} timeZone={tz} />
    const documentsPart = <DocumentsSection kind="employee" id={e.id} label={e.full_name} timeZone={tz} navigate={navigate} employments={e.employments} />
    const duePart =
      reorder.length > 0 ? (
        // A ruled callout, not a box: what is due, and Reorder beside it.
        <section aria-labelledby="due-heading" className="mb-6 flex flex-wrap items-center justify-between gap-3 border-y border-border py-3 text-sm sm:max-w-2xl">
          <div className="flex min-w-0 items-start gap-3">
            <RotateCcw aria-hidden className="mt-0.5 size-4 shrink-0 text-warning" />
            <div className="min-w-0">
              <h2 id="due-heading" className="font-medium">
                {t.employees.dueForReplacement(reorder.length)}
              </h2>
              <p className="text-muted-foreground">
                {reorder
                  .map((d) => (d.overdue ? t.employees.dueItemOverdue(d.item.itemName) : t.employees.dueItemOn(d.item.itemName, formatDate(d.dueAt.toISOString(), tz ?? 'UTC'))))
                  .join(', ')}
              </p>
            </div>
          </div>
          <Button size="sm" onClick={() => startReorder(e, reorder)}>
            {reorder.length === 1 ? t.employees.reorderIt : t.employees.reorderAll(reorder.length)}
          </Button>
        </section>
      ) : null
    // What the record's sheets did, and the employee's own actions' errors, and Add Photo's (Photos shows its own too).
    const errorPart = (
      <div className="empty:hidden">
        <p role="status" className="mt-3 mb-3 text-sm text-muted-foreground empty:hidden">
          {notice}
        </p>
        <ActionError error={action.error ?? photos.action.error} />
      </div>
    )
    const givenPart = (
      <DisclosureSection
        id="items-given"
        title={t.employees.itemsGiven}
        count={orders.data ? items.given.length : undefined}
        description={`${t.employees.itemsGivenHint}${tz ? ` ${t.employees.datesIn(tz)}` : ''}`}
        rememberAs={givenKey}
      >
        <Loaded load={orders} empty={items.given.length === 0} emptyState={t.employees.noItemsGiven(e.first_name)}>
          {() => (
            <ItemsTable items={items.given} kind="given" tz={tz} due={dueByLine} navigate={navigate} exportAs={session.can('workwear.data.export') ? t.employees.itemsExport.file(e.full_name) : undefined} />
          )}
        </Loaded>
      </DisclosureSection>
    )
    const orderedPart =
      items.ordered.length > 0 ? (
        <DisclosureSection id="items-ordered" title={t.employees.orderedNotGiven} count={items.ordered.length} description={t.employees.waitingForReceipt} rememberAs={orderedKey}>
          <ItemsTable items={items.ordered} kind="ordered" tz={tz} navigate={navigate} />
        </DisclosureSection>
      ) : null
    const who = { id: e.id, full_name: e.full_name, code: e.code }
    const assetsPart = (
      <>
        {session.can('asset.sim.read') ? <HeldAssets kind="SIM" employee={who} held={heldAll} sheets={assetSheets} navigate={navigate} /> : null}
        {session.can('asset.equipment.read') ? <HeldAssets kind="EQUIPMENT" employee={who} held={heldAll} sheets={assetSheets} navigate={navigate} /> : null}
      </>
    )
    const changesPart = <RecordChanges load={() => client.audit.history('employees', id)} deps={[id, e.updated_at]} timeZone={tz} rememberAs={changesKey} className="mb-0" />

    if (!place.page) {
      // Beside the list: one column of the parts, closed at first, in the order a manager looks.
      return (
        <>
          {seesSizes || seesProfile ? ruled(
            <>
              {sizesPart}
              {profilePart(seesSizes)}
            </>,
          ) : null}
          {employmentPart}
          {qualificationsPart}
          {duePart}
          {errorPart}
          {photosPart}
          {givenPart}
          {orderedPart}
          {assetsPart}
          {identityPart}
          {documentsPart}
          {changesPart}
        </>
      )
    }

    // The page: Overview, then a tab per area the viewer sees (docs/ux/employee-page.md, "As built (WARE-65)").
    const panels: Record<EmployeeTab, ReactNode> = {
      overview: (
        <EmployeeOverview
          employee={e}
          data={overview}
          rows={attention}
          given={orders.data ? items.given : undefined}
          ordered={items.ordered}
          due={due}
          missing={seesSizes ? missing : null}
          timeZone={tz}
          tabs={tabs}
          onTab={place.onTab}
          onReorder={(lines) => startReorder(e, lines)}
          onEditSizes={
            managesSizes
              ? () => {
                  place.onTab('workwear')
                  openSizes(firstMissing)
                }
              : undefined
          }
          onSubmitMigris={managesProfile && seesProfile ? () => migrisSheets.open('submit') : undefined}
          onEditQualifications={
            managesQualifications && qualificationsEdit
              ? () => {
                  qualificationsEdit.start()
                  place.onTab('qualifications')
                }
              : undefined
          }
          navigate={navigate}
        />
      ),
      person: (
        <>
          {/* Under the tab row's own rule, the first block needs none above it. */}
          {seesProfile ? ruled(profilePart(false), 'border-t-0') : null}
          {identityPart}
          {photosPart}
        </>
      ),
      employment: employmentPart,
      qualifications: qualificationsPart,
      workwear: (
        <>
          {seesSizes ? ruled(sizesPart, 'border-t-0') : null}
          {duePart}
          {givenPart}
          {orderedPart}
        </>
      ),
      assets: assetsPart,
      documents: documentsPart,
      changes: changesPart,
    }
    return (
      <Tabs value={tab} onValueChange={place.onTab}>
        <TabList label={t.employees.page.tabsLabel} sticky className="-mx-4 px-4 md:mx-0 md:px-0">
          {tabs.map((v) => (
            <Tab key={v} value={v} attention={tabAttention(attention, v)} attentionLabel={t.employees.page.attentionDot}>
              {t.employees.page.tabs[v]}
            </Tab>
          ))}
        </TabList>
        {errorPart}
        {tabs.map((v) => (
          <TabPanel key={v} value={v}>
            {/* A tab holds few parts: each is shown open, its heading plain words. */}
            <OpenSections>{panels[v]}</OpenSections>
          </TabPanel>
        ))}
      </Tabs>
    )
  }

  return (
    <div {...drop.props} className="relative @container">
      {drop.over && employee.data ? (
        // Over the whole employee while photos are dragged onto it; drops go to their Photos.
        <div aria-hidden className="pointer-events-none absolute -inset-2 z-20 flex items-start justify-center rounded-lg border-2 border-dashed border-ring bg-background/80 pt-24">
          <p className="rounded-md bg-background px-3 py-2 text-sm font-medium shadow-sm">{t.employees.photos.dropOn(employee.data.full_name)}</p>
        </div>
      ) : null}
      {place.page ? (
        // From lg the way back is above the title, as on an asset's page; below it, the record row's ← (RecordHeader).
        <BackButton data-slot="pane-bar" className="mb-2" onClick={place.back.onBack}>
          {place.back.label}
        </BackButton>
      ) : (
        <PaneBar backLabel={t.employees.title} closeLabel={t.employees.closeEmployee} onClose={place.onClose} className="mb-2" />
      )}
      <Loaded load={employee}>
        {(e) => (
          <>
            <RecordHeader
              className={place.page ? 'mb-3' : 'mb-5'}
              beside={!place.page}
              nav={
                place.page
                  ? { backLabel: place.back.label, onBack: place.back.onBack }
                  : { backLabel: t.employees.title, onBack: place.onClose, closeLabel: t.employees.closeEmployee }
              }
              title={
                <>
                  {/* The photo at the top (WARE-65): beside the name, the drop on the employee adding to it. */}
                  <HeaderPhoto
                    employee={e}
                    shown={seesProfile}
                    size={place.page ? 'page' : 'pane'}
                    // Whoever manages profiles edits the photo from here (WARE-67); anyone else, on the page, goes to Person's Photos.
                    {...(managesProfile && defaultPhoto
                      ? { onOpen: () => photos.edit(defaultPhoto), openLabel: t.employees.photos.edit }
                      : { onOpen: place.page && tabs.includes('person') ? () => place.onTab('person') : undefined })}
                    onAdd={managesProfile ? (files) => void photos.add(files) : undefined}
                    adding={photos.action.pending}
                  />
                  <RecordTitle as={place.page ? 'h1' : 'h2'} className={cn(place.page && 'md:text-2xl')}>
                    {e.full_name}
                  </RecordTitle>
                </>
              }
              actions={recordActions(e)}
              grouped={{ label: t.employees.recordActions.menu, search: t.employees.recordActions.search, noMatch: t.employees.recordActions.noMatch }}
              moreLabel={t.common.moreActions(e.full_name)}
            >
              {/* Where the person stands: the companies they work for (several at once, WARE-88), or a Candidate or Former employee badge; their Migris tag (WARE-70). */}
              <div className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <StatusBadge status={e.status} />
                {/* Each company by its internal code, its name on pointing at it (WARE-87). */}
                {e.companies.length > 0 ? <CompaniesShort companies={e.companies} /> : null}
                {e.code ? <span>{t.employees.codeIs(e.code)}</span> : null}
                {/* Migris (lib/migris.ts): a candidate not submitted grey; waiting, its weeks (WARE-73); a permit ending. */}
                {seesProfile ? <MigrisTag migris={e.migris} view={migrisView(e, todayIn(tz))} /> : null}
              </div>
            </RecordHeader>
            {renderParts(e)}

            {photos.editor}
            {employmentSheets.element}
            {migrisSheets.element}
            {assetSheets.element}
            <input
              ref={photoInput}
              type="file"
              accept=".jpg,.jpeg,.png,image/jpeg,image/png"
              multiple
              hidden
              onChange={(ev) => {
                const files = [...(ev.target.files ?? [])]
                ev.target.value = ''
                if (files.length > 0) void photos.add(files)
              }}
            />
            <EmployeeForm
              open={editing}
              employee={e}
              sizes={sizes.data}
              onClose={() => setEditing(false)}
              onSaved={() => {
                setEditing(false)
                employee.reload()
                onChanged()
              }}
            />
            <MergeEmployeesSheet
              start={merging ? e : null}
              sizes={sizes.data}
              onClose={() => setMerging(false)}
              onMerged={(kept) => {
                setMerging(false)
                onChanged()
                if (kept.id === id) {
                  employee.reload()
                  orders.reload()
                } else navigate(here(kept.id))
              }}
            />
          </>
        )}
      </Loaded>
    </div>
  )
}

type ItemSort = 'item' | 'size' | 'quantity' | 'date' | 'usage' | 'period' | 'due' | 'record'

/**
 * Given items link to their receipt (View Record). An ORDERED order has no
 * receipt yet (manual §6), so its record number is plain text. Each table
 * sorts on its own; with no sort it keeps newest activity first.
 */
function ItemsTable({
  items,
  kind,
  tz,
  due,
  navigate,
  exportAs,
}: {
  items: EmployeeItem[]
  /** Items given to the employee, or still on order. */
  kind: 'given' | 'ordered'
  tz: string | undefined
  /** For given items: when each item's latest line is due for replacement. Older lines are replaced. */
  due?: Map<string, Due>
  navigate: (to: Route) => void
  /** Offers Export above the table, the file named this ("Items given – Ona Kazlauskienė"); only with data.export. */
  exportAs?: string | undefined
}) {
  const given = kind === 'given'
  const dateLabel = given ? t.common.given : t.common.ordered
  const [sort, setSort] = useState<SortState<ItemSort> | null>(null)
  const [exporting, setExporting] = useState(false)
  const sortProps = { sort, onSort: setSort, allowNone: true }
  const columns: SortColumn<ItemSort>[] = [
    { key: 'item', label: t.employees.item, kind: 'text' },
    { key: 'size', label: t.employees.size, kind: 'size' },
    { key: 'quantity', label: t.employees.quantity, kind: 'number' },
    { key: 'date', label: dateLabel, firstDir: 'desc', kind: 'date' },
    ...(given ? [{ key: 'usage' as const, label: t.employees.usageTime, kind: 'duration' as const }] : []),
    { key: 'period', label: t.employees.servicePeriod, kind: 'duration' },
    ...(due ? [{ key: 'due' as const, label: t.employees.replacement, kind: 'date' as const }] : []),
    { key: 'record', label: given ? t.employees.receipt : t.employees.record, kind: 'number' },
  ]
  const shown = useMemo(
    () =>
      sortRows(items, sort, (i, key) => {
        switch (key) {
          case 'item':
            return i.itemName
          case 'size':
            return sizeRank(i.sizeGroup, i.size)
          case 'quantity':
            return i.quantity
          case 'date':
            return i.at
          case 'usage':
            return i.usageMonths
          case 'period':
            return i.servicePeriodMonths
          case 'due':
            return due?.get(i.key)?.dueAt.toISOString() ?? null
          case 'record':
            return i.recordNumber
        }
      }),
    [items, sort, due],
  )
  return (
    <>
      {exportAs ? (
        // Export the lines as the table shows them, in its sort: no checkboxes on a section's table.
        <div className="mb-2 flex justify-end">
          <Button size="sm" variant="outline" onClick={() => setExporting(true)}>
            <Download aria-hidden />
            {t.common.export}
          </Button>
          <ExportSheet open={exporting} onClose={() => setExporting(false)} list={exportAs} columns={itemsGivenExportColumns(due, tz)} shown={shown} />
        </div>
      ) : null}
      <Table stack stackBelow="lg" sortControl={<SortMenu columns={columns} noneLabel={t.employees.newestFirst} {...sortProps} />}>
        <TableHeader>
          <TableRow>
            {columns.map((c) => (
              <SortableHead key={c.key} column={c} align={c.key === 'quantity' ? 'right' : 'left'} {...sortProps} />
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((i) => (
            <TableRow key={i.key}>
              <TableCell className="min-w-40 whitespace-normal stacked:order-1 stacked:mb-1">
                <span className="font-medium">{i.itemName}</span>
                {i.itemDetails ? <span className="block text-xs text-muted-foreground">{i.itemDetails}</span> : null}
              </TableCell>
              <TableCell label={t.employees.size} className="stacked:order-2">{i.size ?? '–'}</TableCell>
              <TableCell label={t.employees.quantity} className="text-right tabular-nums stacked:order-2">{i.quantity}</TableCell>
              <TableCell label={dateLabel} className="tabular-nums stacked:order-2">
                <RelativeDate iso={i.at} timeZone={tz} time />
              </TableCell>
              {given ? (
                <TableCell label={t.employees.usageTime} className="stacked:order-2">{formatUsage(i.usageMonths) || '–'}</TableCell>
              ) : null}
              <TableCell label={t.employees.servicePeriod} className="stacked:order-2">{formatMonths(i.servicePeriodMonths)}</TableCell>
              {due ? (
                <TableCell label={t.employees.replacement} className="stacked:order-2">
                  <DueCell due={due.get(i.key)} tz={tz} />
                </TableCell>
              ) : null}
              <TableCell label={given ? t.employees.receipt : t.employees.record} className="stacked:order-3">
                {/* A given order opens its receipt, one on order its page in History; either previews on hover. */}
                {given ? (
                  <RecordPreview
                    orderId={i.orderId}
                    timeZone={tz}
                    {...linkTo({ name: 'record', id: i.orderId }, navigate)}
                    aria-label={t.employees.receiptNumber(i.recordNumber)}
                    className={linkVariants({ underline: 'always', weight: 'medium', className: 'inline-flex min-h-11 items-center gap-1.5 md:min-h-0' })}
                  >
                    <FileText aria-hidden className="size-4" />
                    {i.recordNumber}
                  </RecordPreview>
                ) : (
                  <span className="inline-flex items-center gap-2">
                    <RecordPreview
                      orderId={i.orderId}
                      timeZone={tz}
                      {...linkTo({ name: 'history', order: i.orderId }, navigate)}
                      className={linkVariants({ className: 'inline-flex min-h-11 items-center md:min-h-0' })}
                    >
                      {i.recordNumber}
                    </RecordPreview>
                    <OrderStatusBadge status="ORDERED" />
                  </span>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </>
  )
}

/**
 * When the item is due for replacement, with a bar of how much of its service
 * period has passed. An older line of an item given again since is replaced;
 * one already on an order is reordered.
 */
function DueCell({ due, tz }: { due: Due | undefined; tz: string | undefined }) {
  if (!due) return <span className="text-muted-foreground">{t.employees.replaced}</span>
  if (due.reordered) return <Badge variant="secondary">{t.employees.reordered}</Badge>
  const date = formatDate(due.dueAt.toISOString(), tz ?? 'UTC')
  return (
    <span className="flex min-w-36 flex-col items-start gap-1 stacked:items-end">
      <span className={cn('tabular-nums', due.overdue ? 'font-medium text-destructive' : due.dueSoon && 'font-medium')}>
        {due.overdue ? t.employees.overdueSince(date) : t.employees.dueOn(date)}
      </span>
      <span aria-hidden className="block h-1.5 w-32 overflow-hidden rounded-full bg-muted">
        <span
          className={cn('block h-full rounded-full', due.overdue ? 'bg-destructive' : due.dueSoon ? 'bg-foreground/70' : 'bg-foreground/35')}
          style={{ width: `${Math.round(due.used * 100)}%` }}
        />
      </span>
    </span>
  )
}

/** A missing size: its badge, which opens Edit Sizes at that size's field; without onClick (no Manage employee sizes), the badge alone. */
function SetMissing({ label, optional = false, onClick }: { label: string; optional?: boolean; onClick?: (() => void) | undefined }) {
  if (!onClick) return <MissingBadge optional={optional} />
  return (
    <button
      type="button"
      aria-label={`${t.employees.editSizes}: ${label}`}
      onClick={onClick}
      className="-m-1 inline-flex rounded-md p-1 outline-none hover:opacity-80 focus-visible:ring-3 focus-visible:ring-ring/50 pointer-coarse:min-h-11 pointer-coarse:items-center"
    >
      {/* The button takes the click: the badge inside is a tooltip, not a button of its own. */}
      <InControl value>
        <MissingBadge optional={optional} />
      </InControl>
    </button>
  )
}
