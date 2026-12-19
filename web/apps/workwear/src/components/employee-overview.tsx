import type { DocumentValidity, Employee, HeldAsset } from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { ChangeList } from '@ppe/audit'
import { Button } from '@ppe/ui/components/button'
import { linkVariants } from '@ppe/ui/components/link'
import { ActionError } from '@ppe/ui/components/states'
import { formatDay } from '@ppe/ui/lib/dates'
import { useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { ArrowRight, Briefcase, IdCard, Package, Shirt, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'

import { t } from '@/i18n'
import { todayIn } from '@/lib/assets'
import type { Due, EmployeeItem } from '@/lib/employee-items'
import { type Attention, type EmployeeTab, needsAttention } from '@/lib/employee-page'
import { jobCompany, openEmployments } from '@/lib/employment'
import { validityLines } from '@/lib/identity'
import { type Route, linkTo } from '@/lib/router'
import { CompanyShort } from './company-short'
import { formatDate } from './dashboard'

/**
 * The employee's Overview (WARE-65): Needs attention, each row with what puts
 * it right; one card per area with its key figure, a line of detail and the
 * way to its tab; and the latest three changes. It reads only what the page
 * reads already, plus the assets held and the ID documents' validity, which
 * their own tabs read again when opened.
 */
/**
 * What the Overview reads besides what the page reads already: the ID
 * documents' validity (only on the page; the pane beside the list has no
 * Overview). The assets held are the record's (read once, for the Overview,
 * Company assets and Actions ▾), passed in.
 */
export function useOverviewData(employeeId: string, active: boolean, heldAll: readonly HeldAsset[] | undefined) {
  const { client } = useApi()
  const session = useSession()
  const sim = session.can('asset.sim.read')
  const equipment = session.can('asset.equipment.read')
  const validity = useLoad(() => (active ? client.personnel.validity(employeeId) : Promise.resolve<DocumentValidity[]>([])), [employeeId, active])
  const held = heldAll?.filter((h) => (h.asset.kind === 'SIM' ? sim : equipment))
  return { held, validity: validity.data, readsIdentity: session.can('personnel.document.read') }
}

export type OverviewData = ReturnType<typeof useOverviewData>

/** Needs attention for the employee, from the page's data and the Overview's (needsAttention). */
export function attentionFor(
  e: Pick<Employee, 'status' | 'migris'>,
  page: {
    due: readonly Due[]
    ordered: readonly EmployeeItem[]
    missing: { clothing: boolean; shoes: boolean } | null
    today: string
    qualificationProblems?: number | undefined
  },
  data: OverviewData,
): Attention[] {
  return needsAttention({ status: e.status, migris: e.migris, ...page, held: data.held, validity: data.readsIdentity ? data.validity : undefined })
}

export function EmployeeOverview({
  employee: e,
  data,
  rows,
  given,
  ordered,
  due,
  missing,
  timeZone,
  tabs,
  onTab,
  onReorder,
  onEditSizes,
  onSubmitMigris,
  onEditQualifications,
  navigate,
}: {
  employee: Employee
  data: OverviewData
  rows: readonly Attention[]
  given: readonly EmployeeItem[] | undefined
  ordered: readonly EmployeeItem[]
  due: readonly Due[]
  /** missingSizes', or null when the viewer may not see sizes. */
  missing: { clothing: boolean; shoes: boolean } | null
  timeZone: string | undefined
  /** The tabs the viewer sees: a card or row opens only one of them. */
  tabs: readonly EmployeeTab[]
  onTab: (tab: EmployeeTab) => void
  onReorder: (due: readonly Due[]) => void
  onEditSizes: (() => void) | undefined
  /** Submit for Migris…, for whoever manages profiles (a permit ending). */
  onSubmitMigris: (() => void) | undefined
  /** Edit Qualifications…, for whoever manages qualifications (a rule tightened since they were saved). */
  onEditQualifications?: (() => void) | undefined
  navigate: (to: Route) => void
}) {
  const { client } = useApi()
  const changes = useLoad(() => client.audit.history('employees', e.id), [e.id, e.updated_at])
  const today = todayIn(timeZone)
  const has = (tab: EmployeeTab) => tabs.includes(tab)

  // The cards: each area the viewer sees, its figure, a line, and the way to its tab.
  // Every company employing them now, each its own line (WARE-88).
  const jobs = openEmployments(e.employments ?? [])
  const lastJob = e.employments?.find((m) => m.ended_on !== null)
  const replaceCount = due.filter((d) => d.dueSoon && !d.reordered).length
  const holding = (data.held ?? []).filter((h) => h.returned_date === null && h.not_returned_at === null)
  const ids = validityLines(data.validity ?? [], today)
  const current = ids.find((d) => !d.expired)
  const shownId = current ?? ids[0]

  return (
    <div className="grid gap-8">
      <AttentionList
        rows={rows}
        timeZone={timeZone}
        tabs={tabs}
        onTab={onTab}
        onReorder={onReorder}
        onEditSizes={onEditSizes}
        onSubmitMigris={onSubmitMigris}
        onEditQualifications={onEditQualifications}
        navigate={navigate}
      />

      <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-3">
        <AreaCard icon={<Briefcase />} title={t.employees.page.tabs.employment} figure={t.employment.status[e.status]} onOpen={has('employment') ? () => onTab('employment') : undefined}>
          {/* The company by its internal code, its name on pointing at it (WARE-87). */}
          {jobs.length > 0 ? (
            jobs.map((job) => (
              <span key={job.id} className="block">
                <CompanyShort company={jobCompany(job)} />
                {job.started_on ? `, ${t.employment.since(formatDay(job.started_on))}` : ''}
              </span>
            ))
          ) : lastJob?.ended_on ? (
            <>
              <CompanyShort company={jobCompany(lastJob)} />, {t.employment.until(formatDay(lastJob.ended_on))}
            </>
          ) : (
            t.employment.candidateNote
          )}
        </AreaCard>
        <AreaCard
          icon={<Shirt />}
          title={t.employees.page.tabs.workwear}
          figure={given ? t.employees.page.given(given.length) : '…'}
          onOpen={() => onTab('workwear')}
        >
          {[
            replaceCount > 0 ? t.employees.page.dueCount(replaceCount) : null,
            ordered.length > 0 ? t.employees.page.onOrder(ordered.reduce((n, l) => n + l.quantity, 0)) : null,
            missing ? (missing.clothing || missing.shoes ? t.employees.page.sizesIncomplete : t.employees.page.sizesComplete) : null,
          ]
            .filter(Boolean)
            .join(' · ')}
        </AreaCard>
        {has('assets') ? (
          <AreaCard
            icon={<Package />}
            title={t.employees.page.tabs.assets}
            figure={data.held ? t.employees.page.held(holding.length) : '…'}
            onOpen={() => onTab('assets')}
          >
            {holding.length > 0 ? holding.map((h) => h.asset.inventory_no).join(', ') : t.employees.page.nothingHeld}
          </AreaCard>
        ) : null}
        <AreaCard
          icon={<IdCard />}
          title={t.identity.section}
          figure={
            data.validity ? (current ? t.employees.page.identityValid : shownId ? t.employees.page.identityExpired : t.employees.page.identityNone) : '…'
          }
          // Identity is on Person: the link names the tab it opens.
          openLabel={t.employees.page.tabs.person}
          onOpen={has('person') ? () => onTab('person') : undefined}
        >
          {shownId
            ? (shownId.expired ? t.identity.expiredOn : t.identity.validUntil)(t.identity.kinds[shownId.kind], shownId.issuing_state, formatDay(shownId.expires_on))
            : t.employees.page.noDocument}
        </AreaCard>
      </ul>

      <section aria-labelledby="latest-changes">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 id="latest-changes" className="text-lg font-semibold">
            {t.employees.page.latestChanges}
          </h2>
          <Button variant="link" size="sm" className="px-0 pointer-coarse:px-0" onClick={() => onTab('changes')}>
            {t.employees.page.openArea(t.employees.page.tabs.changes)} <ArrowRight aria-hidden />
          </Button>
        </div>
        <ActionError error={changes.error} />
        {changes.data ? (
          changes.data.length > 0 ? (
            <ChangeList entries={changes.data.slice(0, 3)} timeZone={timeZone} />
          ) : (
            <p className="text-sm text-muted-foreground">–</p>
          )
        ) : null}
      </section>
    </div>
  )
}

/** Needs attention: one row per open problem, worst first, each with what puts it right. */
function AttentionList({
  rows,
  timeZone,
  tabs,
  onTab,
  onReorder,
  onEditSizes,
  onSubmitMigris,
  onEditQualifications,
  navigate,
}: {
  rows: readonly Attention[]
  timeZone: string | undefined
  tabs: readonly EmployeeTab[]
  onTab: (tab: EmployeeTab) => void
  onReorder: (due: readonly Due[]) => void
  onEditSizes: (() => void) | undefined
  onSubmitMigris: (() => void) | undefined
  onEditQualifications: (() => void) | undefined
  navigate: (to: Route) => void
}) {
  const open = (tab: EmployeeTab) =>
    tabs.includes(tab) ? (
      <Button size="sm" variant="outline" onClick={() => onTab(tab)}>
        {t.employees.page.openArea(t.employees.page.tabs[tab])}
      </Button>
    ) : null
  const row = (r: Attention): { text: ReactNode; detail?: string; action: ReactNode } => {
    switch (r.kind) {
      case 'replace':
        return {
          text: t.employees.dueForReplacement(r.due.length),
          detail: r.due
            .map((d) => (d.overdue ? t.employees.dueItemOverdue(d.item.itemName) : t.employees.dueItemOn(d.item.itemName, formatDate(d.dueAt.toISOString(), timeZone ?? 'UTC'))))
            .join(', '),
          action: (
            <Button size="sm" onClick={() => onReorder(r.due)}>
              {r.due.length === 1 ? t.employees.reorderIt : t.employees.reorderAll(r.due.length)}
            </Button>
          ),
        }
      case 'sizes':
        return {
          text: t.employees.page.sizesMissing[r.clothing && r.shoes ? 'both' : r.clothing ? 'clothing' : 'shoes'],
          detail: t.employees.page.sizesHint,
          action: onEditSizes ? (
            <Button size="sm" variant="outline" onClick={onEditSizes}>
              {t.employees.editSizes}
            </Button>
          ) : (
            open('workwear')
          ),
        }
      case 'ordered':
        return { text: t.employees.page.ordered(r.orders, r.items), action: open('workwear') }
      case 'signedCopy':
      case 'heldAfterLeaving':
        return {
          text: (r.kind === 'signedCopy' ? t.employees.page.signedCopyMissing : t.employees.page.heldAfterLeaving)(r.held.asset.inventory_no),
          action: (
            <a {...linkTo({ name: 'asset', id: r.held.asset.id }, navigate)} className={linkVariants({ underline: 'always', weight: 'medium', className: 'inline-flex min-h-11 items-center font-mono text-sm md:min-h-0' })}>
              {r.held.asset.inventory_no}
            </a>
          ),
        }
      case 'migrisPermit':
        return {
          text: (r.ended ? t.migris.permitEnded : t.migris.permitEnds)(formatDay(r.validUntil)),
          detail: t.migris.permitHint,
          action: onSubmitMigris ? (
            <Button size="sm" variant="outline" onClick={onSubmitMigris}>
              {t.migris.submit}
            </Button>
          ) : null,
        }
      case 'qualifications':
        return {
          text: t.qualifications.needsFixing,
          detail: t.qualifications.needsFixingHint,
          action: onEditQualifications ? (
            <Button size="sm" variant="outline" onClick={onEditQualifications}>
              {t.qualifications.edit}
            </Button>
          ) : (
            open('qualifications')
          ),
        }
      case 'idExpired':
        return {
          text: t.identity.expiredOn(t.identity.kinds[r.document.kind], r.document.issuing_state, formatDay(r.document.expires_on)),
          action: open('person'),
        }
    }
  }
  return (
    <section aria-labelledby="needs-attention">
      <h2 id="needs-attention" className="mb-2 flex items-center gap-2 text-lg font-semibold">
        {t.employees.page.needsAttention}
        {rows.length > 0 ? <span className="text-sm font-normal text-muted-foreground tabular-nums">{rows.length}</span> : null}
      </h2>
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t.employees.page.nothingNeedsAttention}</p>
      ) : (
        // Flat, as the page's other parts: a rule between rows, a dot of the row's weight.
        <ul className="divide-y divide-border border-y border-border text-sm">
          {rows.map((r, i) => {
            const { text, detail, action } = row(r)
            return (
              <li key={`${r.kind}-${i}`} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3">
                <TriangleAlert
                  aria-hidden
                  className={cn('size-4 shrink-0', r.tone === 'danger' ? 'text-destructive' : r.tone === 'warning' ? 'text-warning' : 'text-muted-foreground')}
                />
                <div className="min-w-0 flex-[1_1_14rem]">
                  <p className="font-medium">{text}</p>
                  {detail ? <p className="text-muted-foreground">{detail}</p> : null}
                </div>
                {action}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

/** An area's card: its figure, one line of detail, and Open <area> → when the viewer sees its tab. */
function AreaCard({
  icon,
  title,
  figure,
  openLabel = title,
  onOpen,
  children,
}: {
  icon: ReactNode
  title: string
  figure: string
  openLabel?: string
  onOpen: (() => void) | undefined
  children: ReactNode
}) {
  return (
    <li className="flex min-w-0 flex-col gap-1.5 rounded-lg border border-border p-4 text-sm">
      <h3 className="flex items-center gap-2 font-medium text-muted-foreground [&_svg]:size-4">
        <span aria-hidden>{icon}</span>
        {title}
      </h3>
      <p className="text-xl font-semibold tabular-nums">{figure}</p>
      <p className="text-muted-foreground empty:hidden">{children}</p>
      {onOpen ? (
        <Button variant="link" size="sm" className="mt-auto self-start px-0 pointer-coarse:px-0" onClick={onOpen}>
          {t.employees.page.openArea(openLabel)} <ArrowRight aria-hidden />
        </Button>
      ) : null}
    </li>
  )
}
