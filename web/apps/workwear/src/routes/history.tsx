import type { HistoryQuery, HistorySort, ListedOrder, OrderStatus } from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { Button } from '@ppe/ui/components/button'
import { Field, Input, controlProps } from '@ppe/ui/components/field'
import { SortMenu, SortableHead } from '@ppe/ui/components/sortable'
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from '@ppe/ui/components/states'
import type { Help } from '@ppe/ui/components/tooltip'
import { Table, TableBody, TableCell, TableGroupRow, TableHead, TableHeader, TableRow, stackedBreak } from '@ppe/ui/components/table'
import type { SortColumn, SortState } from '@ppe/ui/lib/sort'
import { useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { EXPORT_MODE, ExportMode } from '@ppe/ui/components/export-mode'
import { RowCheckbox, SelectAllCheckbox, selectCellClass, selectRowClass } from '@ppe/ui/components/selection-bar'
import { selectRowProps, useSelection } from '@ppe/ui/lib/use-selection'
import { ChevronRight, Download, Plus } from 'lucide-react'
import { Fragment, useEffect, useMemo, useState } from 'react'

import { OrderStatusBadge } from '@/components/order-status'
import { EmployeePicker, type PickedEmployee } from '@/components/employee-picker'
import { OrderDetail } from '@/components/order-detail'
import { PeriodFilter } from '@/components/period-filter'
import { RecordPreview } from '@/components/record-preview'
import { RelativeDate } from '@ppe/ui/components/relative-date'
import { isoDay } from '@ppe/ui/lib/dates'
import { linkVariants } from '@ppe/ui/components/link'
import { Segmented } from '@ppe/ui/components/segmented'
import { besideList, useCloseFilteredOut, useListKeys, useMarkedRow } from '@ppe/ui/lib/list-keys'
import { DetailPane, ListDetail } from '@ppe/ui/components/list-detail'
import { t } from '@/i18n'
import { loadAllOrders } from '@/lib/employee-items'
import { orderExportColumns } from '@/lib/order-export'
import { type DatePeriod, LONG_WAIT_DAYS, activityAt, looksLikeRecord, monthOf, periodRange } from '@/lib/history'
import { type NavigateOptions, type Route, linkTo } from '@/lib/router'
import { formatEuro } from '@/lib/utils'

const PAGE_SIZE = 20

/** An order's key in the selection; a module constant, so the hook's memos hold. */
const orderId = (o: ListedOrder) => o.id

interface Filters {
  employee: PickedEmployee | null
  /** A record number as typed; it filters once it reads as one (looksLikeRecord). */
  record: string
  status: OrderStatus | ''
  /** All dates at first; From and To filter only under Custom range. */
  period: DatePeriod
  from: string
  to: string
}

const noFilters: Filters = { employee: null, record: '', status: '', period: 'all', from: '', to: '' }

/**
 * The status tabs, All first as the screen opens on it, then Ordered and Given, in the order's own sequence,
 * each with its tooltip, as SIM Cards' tabs have.
 */
const statusTabs = (): { value: OrderStatus | ''; label: string; help: Help }[] => [
  { value: '', label: t.common.all, help: t.history.tabHelp.all },
  { value: 'ORDERED', label: t.common.ordered, help: { ...t.history.tabHelp.ORDERED, note: t.history.tabHelp.ORDERED.note(LONG_WAIT_DAYS) } },
  { value: 'GIVEN', label: t.common.given, help: t.history.tabHelp.GIVEN },
]

// History is paged, so the API sorts it (the whole history, not one page).
const historyColumns = (): SortColumn<HistorySort>[] => [
  { key: 'record', label: t.history.colRecord, kind: 'number' },
  { key: 'employee', label: t.history.colEmployee, kind: 'text' },
  { key: 'date', label: t.history.colDate, firstDir: 'desc', kind: 'date' },
  { key: 'status', label: t.history.colStatus },
  { key: 'total', label: t.history.colTotal, kind: 'number' },
]
/** Fixed column widths: the list keeps its layout across tabs, pages and filters. The employee takes the rest. */
const historyWidths: Partial<Record<HistorySort, string>> = { record: 'w-32', date: 'w-40', status: 'w-32', total: 'w-28' }
const newestFirst: SortState<HistorySort> = { key: 'date', dir: 'desc' }

/**
 * The list as a user left it (tab, period, employee, page, sort) on going to an
 * order's record (View Order, Print Order), which replaces this screen: the next
 * time Orders opens, coming back, it is restored once. Otherwise Orders opens
 * afresh, and a reload forgets it.
 */
const leftForRecord = new Map<string, { filters: Filters; page: number; sort: SortState<HistorySort> }>()

const recordLink = linkVariants()



/**
 * History (manual §3.5): stored orders and snapshots, newest activity first.
 * A row opens its order (/history/<id>): beside the list on a wide screen, on
 * its own on a narrow one; the list, its filters and page stay as they were.
 * Changing any filter reloads page 1.
 */
export function History({
  selected,
  status,
  navigate,
  onOpenRecord,
}: {
  selected: string | undefined
  /** The tab to open on, from the address (a dashboard's Awaiting confirmation tile); later tab changes stay on the screen. */
  status?: OrderStatus | undefined
  navigate: (to: Route, options?: NavigateOptions) => void
  onOpenRecord: (id: string, print: boolean) => void
}) {
  const { client } = useApi()
  const session = useSession()
  const { userId } = session
  const canExport = session.can('workwear.data.export')
  // Back from an order's record, the list is as it was left; a tab from the address (a dashboard's link) starts afresh on it.
  const [left] = useState(() => {
    const was = leftForRecord.get(userId)
    leftForRecord.delete(userId)
    return status ? undefined : was
  })
  const [filters, setFilters] = useState<Filters>(() => left?.filters ?? { ...noFilters, status: status ?? '' })
  const [page, setPage] = useState(left?.page ?? 1)
  const [sort, setSort] = useState<SortState<HistorySort>>(left?.sort ?? newestFirst)
  const openRecord = (id: string, print: boolean) => {
    leftForRecord.set(userId, { filters, page, sort })
    onOpenRecord(id, print)
  }
  // Phone only: the filters fold away so the orders start at the top of the screen.
  const [showFilters, setShowFilters] = useState(false)
  const settings = useLoad(() => client.settings())

  // A period's days count from today in the organisation timezone; Custom range takes From and To as typed.
  const today = isoDay(new Date(), settings.data?.timezone)
  const range = periodRange(filters.period, today) ?? (filters.period === 'custom' ? filters : { from: '', to: '' })
  const record = filters.record.trim()
  const recordValid = record === '' || looksLikeRecord(record)
  const scope: HistoryQuery = {
    ...(filters.employee ? { employee_id: filters.employee.id } : {}),
    ...(record && recordValid ? { record } : {}),
    ...(range.from ? { from: range.from } : {}),
    ...(range.to ? { to: range.to } : {}),
  }
  const query: HistoryQuery = {
    ...scope,
    ...(filters.status ? { status: filters.status } : {}),
    sort: sort.key,
    dir: sort.dir,
    page,
    page_size: PAGE_SIZE,
  }
  const key = JSON.stringify(query)
  // The filters and tab, not the sort or page: what an open order must stay in to stay open (useCloseFilteredOut).
  const scopeKey = JSON.stringify(scope)
  const filterKey = JSON.stringify([scope, filters.status])
  // Each page remembers the filters it was loaded for, so a list still on screen while the next loads is not taken for it.
  const orders = useLoad(() => client.orders.list(query).then((p) => ({ ...p, filters: filterKey })), [key])
  // The tabs' counts, within the other filters.
  const counts = useLoad(
    () =>
      Promise.all(
        (['ORDERED', 'GIVEN'] as const).map((status) => client.orders.list({ ...scope, status, page_size: 1 }).then((p) => p.total)),
      ).then(([ordered = 0, given = 0]) => ({ ORDERED: ordered, GIVEN: given, '': ordered + given })),
    [scopeKey],
  )

  // History has no unsorted order: a third click on a column starts over rather than clearing.
  const sortProps = {
    sort,
    onSort: (next: SortState<HistorySort> | null) => {
      setSort(next ?? newestFirst)
      setPage(1)
    },
  }

  const setFilter = <K extends keyof Filters>(k: K, v: Filters[K]) => {
    setFilters((f) => ({ ...f, [k]: v }))
    setPage(1)
  }

  const clearFilters = () => {
    setFilters((f) => ({ ...noFilters, status: f.status }))
    setRecordText('')
    setPage(1)
  }

  // The record number as typed, applied a moment after typing stops, so each key does not ask the server.
  const [recordText, setRecordText] = useState(filters.record)
  useEffect(() => {
    const later = setTimeout(() => {
      if (recordText !== filters.record) setFilter('record', recordText)
    }, 300)
    return () => clearTimeout(later)
  }, [recordText])

  const open = (id: string) => navigate({ name: 'history', order: id }, { scroll: !besideList() })
  const close = () => navigate({ name: 'history' }, { scroll: false })
  const closeFilteredOut = () => navigate({ name: 'history' }, { replace: true, scroll: false })

  // J and K: the next or previous order on this page, while one is open; Escape closes it beside the list.
  const shownIds = useMemo(() => orders.data?.orders.map((o) => o.id), [orders.data])
  // The orders ticked for Export: those on the page shown. Export's All takes every page matching the filters.
  // Export's select mode (WARE-45): ticks are kept across pages; Export all takes every page matching the filters.
  const selection = useSelection(useMemo(() => orders.data?.orders ?? [], [orders.data]), orderId, { acrossPages: true })
  useListKeys({ ids: shownIds, selected, onOpen: (id) => navigate({ name: 'history', order: id }, { scroll: false }), onClose: close })
  // A filter or tab that leaves the open order out of the list closes it; the user opens the next one (WARE-42).
  useCloseFilteredOut({ filters: filterKey, current: orders.data?.filters === filterKey, ids: shownIds, selected, onClose: closeFilteredOut })
  // The open row, or the one just closed, stays marked (WARE-25).
  const marked = useMarkedRow(selected, filterKey)

  const tz = settings.data?.timezone
  // An order is open beside the list (from lg): the list keeps its short columns.
  const beside = selected !== undefined
  const columns = historyColumns()
  const pages = orders.data ? Math.max(1, Math.ceil(orders.data.total / PAGE_SIZE)) : 1
  // The status tabs are not counted: they are always in view.
  const activeFilters = [filters.employee, record, filters.period !== 'all'].filter(Boolean).length

  // What Filters folds away on a phone, and so counts there: the employee search stays in view.
  const folded = !showFilters && 'max-md:hidden'
  const foldedFilters = filters.period !== 'all' ? 1 : 0

  return (
    // Narrow, an open order takes the screen; its list keeps its state behind it.
    <ListDetail
      width="md"
      pane={
        selected ? (
          <DetailPane label={t.history.order} next={t.history.nextOrPrevious}>
            <OrderDetail
              key={selected}
              id={selected}
              timeZone={tz}
              supplierChat={settings.data?.supplier_chat ?? null}
              navigate={navigate}
              onClose={close}
              onOpenRecord={openRecord}
              onChanged={() => {
                orders.reload()
                counts.reload()
              }}
              onDeleted={() => {
                close()
                orders.reload()
                counts.reload()
              }}
            />
          </DetailPane>
        ) : null
      }
    >
      <PageHeader
        title={t.history.title}
        filters={{ label: t.history.filters, count: foldedFilters, controls: 'history-filters', open: showFilters, onToggle: () => setShowFilters((v) => !v) }}
        // A link, so it also opens in a new tab. Not on a phone, whose tab bar has New order.
        // Export (data.export): in the header from md, in ⋯ below (a phone's list has no checkboxes, so it exports all matching).
        secondary={canExport ? [{ label: t.common.export, icon: Download, onClick: () => selection.start(EXPORT_MODE), showFrom: 'md', disabled: !orders.data?.total || selection.active }] : []}
        primary={{ label: t.shell.createOrder, icon: Plus, link: linkTo({ name: 'createOrder' }, navigate), hiddenBelow: 'md' }}
      />

      <div data-slot="filter-bar">
      <Segmented
        label={t.history.status}
        options={statusTabs().map((tab) => ({ ...tab, count: counts.data?.[tab.value] }))}
        value={filters.status}
        onChange={(v) => setFilter('status', v)}
        className="mb-4"
      />

      <section
        id="history-filters"
        aria-label={t.history.filters}
        className={cn(
          'mb-4 grid items-start gap-3 sm:grid-cols-2',
          // Employee and Record number share what the dates and Clear filters leave; beside an open order that is one line from lg, on their own from xl.
          selected
            ? 'lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_10.5rem_auto]'
            : 'xl:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_10.5rem_auto]',
        )}
      >
        {/* On a phone the employee search stays in view, without its heading (its placeholder
            says what it is), and Filters folds away only the dates, Clear filters and the sort. */}
        <div>
          <EmployeePicker
            label={t.history.employee}
            selected={filters.employee}
            onSelect={(e) => setFilter('employee', { id: e.id, full_name: e.full_name, code: e.code })}
            onClear={() => setFilter('employee', null)}
          />
        </div>
        {/* A record number read out on the phone finds its order: typed, it filters once it reads as one. */}
        <Field label={t.history.recordNumber} hideLabel error={recordValid ? undefined : t.history.recordInvalid}>
          {(p) => (
            <Input
              {...controlProps(p)}
              value={recordText}
              onChange={(e) => setRecordText(e.target.value)}
              placeholder="WE-000004"
              autoComplete="off"
              spellCheck={false}
            />
          )}
        </Field>
        {/* The date filter: a period, or Custom range, whose From and To open over it. */}
        <PeriodFilter
          id="history-period"
          className={cn(folded)}
          value={filters}
          today={today}
          onChange={(choice) => {
            setFilters((f) => ({ ...f, ...choice }))
            setPage(1)
          }}
        />
        {activeFilters > 0 && (
          <div className={cn(folded)}>
            <Button variant="ghost" className="w-full sm:w-auto" onClick={clearFilters}>
              {t.history.clearFilters}
            </Button>
          </div>
        )}
      </section>
      </div>
      {/* Above the list, so the mode's bar stays while a filter leaves no orders. */}
      {canExport ? (
        <ExportMode
          selection={selection}
          list={t.history.title}
          columns={orderExportColumns(tz)}
          shown={orders.data?.orders ?? []}
          // Every page matching the tab, filters and sort, fetched when exporting.
          matching={{ count: orders.data?.total ?? 0, load: () => loadAllOrders(client, { ...scope, ...(filters.status ? { status: filters.status } : {}), sort: sort.key, dir: sort.dir }) }}
        />
      ) : null}
      {orders.error ? (
        <ErrorState error={orders.error} onRetry={orders.reload} />
      ) : !orders.data ? (
        <ListSkeleton />
      ) : orders.data.orders.length === 0 ? (
        <EmptyState
          action={
            activeFilters > 0 ? (
              <Button variant="outline" size="sm" onClick={clearFilters}>
                {t.history.clearFilters}
              </Button>
            ) : undefined
          }
        >
          {activeFilters > 0
            ? t.history.noMatch
            : filters.status === 'ORDERED'
              ? t.history.nothingWaiting
              : filters.status === 'GIVEN'
                ? t.history.noneGiven
                : t.history.noOrders}
        </EmptyState>
      ) : (
        <>
          {/*
            A row opens its order, where its actions are. Where the table is
            narrow the orders are one list of two-line rows: who and the status,
            then the record, date and value; sorted by date, under a heading
            per month. Beside an open order the table drops the time of day
            and the employee code, so it stays one line a row down to 30rem
            of room (a desktop from about 1200px).
          */}
          <Table
            stack="list"
            // Beside an open order the short columns already fit one line a row; widths come from their content there.
            fixed={!selected}
            stackBelow={selected ? 'sm' : 'lg'}
            busy={orders.loading}
            sortControl={<SortMenu columns={columns} {...sortProps} />}
            stickyHead
          >
            <TableHeader>
              <TableRow>
                {/* The checkboxes are there only in select mode (WARE-45). */}
                {selection.active ? (
                  <TableHead className={selectCellClass}>
                    <SelectAllCheckbox selection={selection} />
                  </TableHead>
                ) : null}
                {columns.map((c) => (
                  <SortableHead key={c.key} column={c} align={c.key === 'total' ? 'right' : 'left'} className={selected ? undefined : historyWidths[c.key]} {...sortProps} />
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {orders.data.orders.map((o, i, list) => {
                const month = monthOf(activityAt(o), tz)
                const prev = list[i - 1]
                const newMonth = sort.key === 'date' && (!prev || monthOf(activityAt(prev), tz).key !== month.key)
                return (
                  <Fragment key={o.id}>
                  {newMonth ? <TableGroupRow colSpan={columns.length + (selection.active ? 1 : 0)}>{month.label}</TableGroupRow> : null}
                  <TableRow
                    data-state={marked === o.id ? 'selected' : undefined}
                    aria-current={selected === o.id ? 'true' : undefined}
                    className={cn(
                      stackedBreak,
                      'cursor-pointer stacked:hover:bg-muted/50 stacked:data-[state=selected]:bg-muted',
                      // Ticked for Export.
                      selectRowClass(selection, o.id),
                    )}
                    // The whole row opens the order; the record number is the real link,
                    // for keyboards, screen readers and "open in new tab".
                    onClick={(ev) => {
                      if ((ev.target as Element).closest('a, button, input') || window.getSelection()?.toString()) return
                      open(o.id)
                    }}
                    // In select mode a click anywhere on the row ticks it instead.
                    {...selectRowProps(selection, o.id)}
                  >
                    {selection.active ? (
                      <TableCell className={selectCellClass}>
                        <RowCheckbox selection={selection} id={o.id} name={o.record_number} />
                      </TableCell>
                    ) : null}
                    {/*
                      Second line in a row: the record number, still the link for keyboards and "open in new tab".
                      With no order open, hovering it previews the order; beside one, the row itself does that.
                    */}
                    <TableCell className="font-medium stacked:order-3 stacked:w-auto stacked:text-xs stacked:font-normal stacked:text-muted-foreground">
                      {beside ? (
                        <a {...linkTo({ name: 'history', order: o.id }, () => open(o.id))} className={recordLink}>
                          {o.record_number}
                        </a>
                      ) : (
                        <RecordPreview orderId={o.id} timeZone={tz} {...linkTo({ name: 'history', order: o.id }, () => open(o.id))} className={recordLink}>
                          {o.record_number}
                        </RecordPreview>
                      )}
                    </TableCell>
                    <TableCell className={cn('whitespace-normal stacked:order-1 stacked:w-auto stacked:min-w-0 stacked:flex-1 stacked:truncate stacked:font-medium', !beside && 'min-w-32')}>
                      {o.employee_first_name} {o.employee_last_name}
                      {o.employee_code && !beside ? <span className="text-muted-foreground stacked:hidden"> · {o.employee_code}</span> : null}
                    </TableCell>
                    <TableCell className="tabular-nums stacked:order-3 stacked:w-auto stacked:text-xs stacked:text-muted-foreground stacked:before:mr-1.5 stacked:before:content-['·']">
                      {/* "3 days ago", the exact time on hover; today's and yesterday's with the time where there is room. */}
                      {beside ? null : <RelativeDate iso={activityAt(o)} timeZone={tz} time className="stacked:hidden" />}
                      <RelativeDate iso={activityAt(o)} timeZone={tz} className={cn(!beside && 'hidden stacked:inline')} />
                    </TableCell>
                    <TableCell className="stacked:order-1 stacked:w-auto">
                      <OrderStatusBadge status={o.status} />
                    </TableCell>
                    <TableCell className="text-right font-medium tabular-nums stacked:order-3 stacked:w-auto stacked:text-xs stacked:font-normal stacked:text-muted-foreground stacked:before:mr-1.5 stacked:before:content-['·']">
                      {formatEuro(o.total_cents)}
                    </TableCell>
                    {/* A row opens its order: a chevron says so where the row is the whole target. */}
                    <TableCell aria-hidden className="hidden w-auto text-muted-foreground stacked:order-1 stacked:block stacked:w-auto">
                      <ChevronRight className="size-4" />
                    </TableCell>
                  </TableRow>
                  </Fragment>
                )
              })}
            </TableBody>
          </Table>
          <nav className="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm" aria-label={t.history.pages}>
            <span className="text-muted-foreground">
              {t.common.orders(orders.data.total)} · {t.history.pageOf(page, pages)}
            </span>
            <div className="flex gap-2">
              <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                {t.history.previous}
              </Button>
              <Button size="sm" variant="outline" disabled={page >= pages} onClick={() => setPage((p) => p + 1)}>
                {t.history.next}
              </Button>
            </div>
          </nav>
        </>
      )}
    </ListDetail>
  )
}
