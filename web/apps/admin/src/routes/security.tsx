import {
  ACCESS_FLAGS,
  type AccessReview,
  type LiveSession,
  type ReviewUser,
  type SecurityEntry,
  type User,
  SECURITY_KINDS,
  decodeToken,
  isPermission,
  isSecurityKind,
  isSecurityReason,
} from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { deviceText, sourceLabel } from '@ppe/audit'
import { Alert } from '@ppe/ui/components/alert'
import { Badge } from '@ppe/ui/components/badge'
import { DropdownMenuItem } from '@ppe/ui/components/dropdown-menu'
import { MoreActions } from '@ppe/ui/components/more-actions'
import { Segmented } from '@ppe/ui/components/segmented'
import { Button, buttonVariants } from '@ppe/ui/components/button'
import { OlderButton } from '@ppe/ui/components/older-button'
import { DateInput } from '@ppe/ui/components/date-input'
import { Select } from '@ppe/ui/components/field'
import { RefreshButton } from '@ppe/ui/components/panel'
import { RelativeDate } from '@ppe/ui/components/relative-date'
import { EmptyState, ErrorState, Loaded, ListSkeleton, Loading, PageHeader } from '@ppe/ui/components/states'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow, stackedBreak } from '@ppe/ui/components/table'
import { useCursorPages } from '@ppe/ui/lib/use-cursor-pages'
import { errorText, useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { linkVariants } from '@ppe/ui/components/link'
import { IssueBadge } from '@ppe/ui/components/issue-badge'
import { EXPORT_MODE, ExportMode } from '@ppe/ui/components/export-mode'
import { RowCheckbox, SelectAllCheckbox, selectCellClass, selectRowClass } from '@ppe/ui/components/selection-bar'
import { selectRowProps, useSelection } from '@ppe/ui/lib/use-selection'
import { Download, SlidersHorizontal } from 'lucide-react'
import { useMemo, useState } from 'react'

import { t } from '@/i18n'
import { deviceExportColumns } from '@/lib/list-export'
import { type Route, type SecurityFilter, type SecurityTab, linkTo, securityTabs } from '@/lib/router'
import { roleName } from '@/lib/users'
import { UserForm } from '@/routes/users'

/** A row's key in the selection; a module constant, so the hook's memos hold. */
const sessionId = (s: LiveSession) => s.id

type SecurityRoute = Extract<Route, { name: 'security' }>
type Navigate = (to: Route, options?: { replace?: boolean; scroll?: boolean }) => void

/**
 * Security (/security): sign-ins and failed attempts, every user's signed-in
 * devices (/security/devices) and the access review (/security/review), each
 * a tab in the address. Needs security.read; signing someone's device out
 * needs users.manage too, as on Users.
 */
export function SecurityPage({ route, navigate }: { route: SecurityRoute; navigate: Navigate }) {
  const { client } = useApi()
  const settings = useLoad(() => client.settings())
  const tz = settings.data?.timezone
  const label: Record<SecurityTab, string> = { 'sign-ins': t.security.signIns, devices: t.security.devices, review: t.security.review }
  return (
    <>
      <PageHeader title={t.security.title} description={t.security.description} />
      <nav aria-label={t.security.sections} className="-mt-2 mb-5 flex gap-1 overflow-x-auto border-b border-border">
        {securityTabs.map((tab) => (
          <a
            key={tab}
            {...linkTo({ name: 'security', tab, filter: {} }, navigate)}
            aria-current={route.tab === tab ? 'page' : undefined}
            className="-mb-px shrink-0 border-b-2 border-transparent px-3 py-2.5 text-sm font-medium whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:border-primary aria-[current=page]:text-foreground"
          >
            {label[tab]}
          </a>
        ))}
      </nav>
      {route.tab === 'sign-ins' ? <SignIns filter={route.filter} timeZone={tz} navigate={navigate} /> : null}
      {route.tab === 'devices' ? <Devices timeZone={tz} /> : null}
      {route.tab === 'review' ? <Review timeZone={tz} navigate={navigate} /> : null}
    </>
  )
}

/** What happened, in the language in use; a kind this app does not know yet as stored. */
function kindLabel(kind: string): string {
  return isSecurityKind(kind) ? t.security.kinds[kind] : kind
}

function reasonLabel(reason: string | null): string | null {
  if (!reason) return null
  return isSecurityReason(reason) ? t.security.reasons[reason] : reason
}

const failures = new Set(['sign_in_failed', 'reauth_failed', 'refresh_reused'])

/** Sign-ins: every security event, newest first, filtered in the address, a page at a time. */
function SignIns({ filter, timeZone, navigate }: { filter: SecurityFilter; timeZone: string | undefined; navigate: Navigate }) {
  const { client } = useApi()
  const session = useSession()
  const seesUsers = session.can('identity.user.read')
  const people = useLoad(() => (seesUsers ? client.users.list() : Promise.resolve([])), [seesUsers])
  const [showFilters, setShowFilters] = useState(false)

  // A From or To left with something that is not a date (DateInput): it filters nothing, and says so.
  const [notDate, setNotDate] = useState<{ from?: string | undefined; to?: string | undefined }>({})
  const dateError = notDate.from ?? notDate.to ?? (filter.from && filter.to && filter.from > filter.to ? t.security.fromAfterTo : undefined)
  const filterKey = JSON.stringify(filter)
  const pages = useCursorPages<SecurityEntry>(
    (after) =>
      dateError ? Promise.resolve({ items: [], next: null }) : client.security.events({ ...filter, ...(after ? { after } : {}) }).then((p) => ({ items: p.events, next: p.next })),
    [filterKey, dateError],
  )
  const events = useMemo(() => pages.data ?? [], [pages.data])
  const reload = pages.reload
  const setFilter = (key: keyof SecurityFilter, value: string) => {
    const nextFilter: SecurityFilter = { ...filter, [key]: value || undefined }
    navigate({ name: 'security', tab: 'sign-ins', filter: clean(nextFilter) }, { replace: true, scroll: false })
  }
  const activeFilters = [filter.kind, filter.user, filter.from || notDate.from, filter.to || notDate.to].filter(Boolean).length

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-muted-foreground">{timeZone ? t.security.timesIn(timeZone) : null}</p>
        <div className="flex gap-2">
          <Button variant="outline" className="md:hidden" aria-expanded={showFilters} aria-controls="security-filters" onClick={() => setShowFilters((v) => !v)}>
            <SlidersHorizontal aria-hidden /> {activeFilters > 0 ? t.security.filtersCount(activeFilters) : t.security.filters}
          </Button>
          <RefreshButton loading={pages.loading} onClick={reload} />
        </div>
      </div>
      <section
        id="security-filters"
        aria-label={t.security.filters}
        className={cn('mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-[repeat(2,minmax(0,1fr))_minmax(0,1.6fr)_auto]', !showFilters && 'max-md:hidden')}
      >
        <label className="text-sm font-medium">
          {t.security.kind}
          <Select className="mt-1.5" value={filter.kind ?? ''} onChange={(e) => setFilter('kind', e.target.value)}>
            <option value="">{t.security.allKinds}</option>
            {SECURITY_KINDS.map((k) => (
              <option key={k} value={k}>
                {t.security.kinds[k]}
              </option>
            ))}
          </Select>
        </label>
        {seesUsers ? (
          <label className="text-sm font-medium">
            {t.security.person}
            <Select className="mt-1.5" value={filter.user ?? ''} onChange={(e) => setFilter('user', e.target.value)}>
              <option value="">{t.security.everyone}</option>
              {(people.data ?? []).map((u) => (
                <option key={u.id} value={u.id}>
                  {u.name}
                </option>
              ))}
            </Select>
          </label>
        ) : null}
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label htmlFor="security-from" className="text-sm font-medium">
              {t.security.from}
            </label>
            <DateInput
              id="security-from"
              className="mt-1.5"
              value={filter.from ?? ''}
              max={filter.to || undefined}
              invalid={Boolean(notDate.from) || dateError === t.security.fromAfterTo}
              onChange={(v, problem) => {
                setFilter('from', v)
                setNotDate((n) => ({ ...n, from: problem }))
              }}
            />
          </div>
          <div>
            <label htmlFor="security-to" className="text-sm font-medium">
              {t.security.to}
            </label>
            <DateInput
              id="security-to"
              className="mt-1.5"
              value={filter.to ?? ''}
              min={filter.from || undefined}
              invalid={Boolean(notDate.to) || dateError === t.security.fromAfterTo}
              onChange={(v, problem) => {
                setFilter('to', v)
                setNotDate((n) => ({ ...n, to: problem }))
              }}
            />
          </div>
        </div>
        <div className="flex items-end">
          <Button
            variant="ghost"
            className="w-full sm:w-auto"
            disabled={activeFilters === 0}
            onClick={() => {
              setNotDate({})
              navigate({ name: 'security', tab: 'sign-ins', filter: {} }, { replace: true, scroll: false })
            }}
          >
            {t.security.clearFilters}
          </Button>
        </div>
      </section>
      {dateError ? (
        <p role="alert" className="mb-4 text-sm text-destructive">
          {dateError}
        </p>
      ) : null}
      {events.some((e) => e.kind === 'refresh_reused') ? (
        <Alert variant="destructive" className="mb-4">
          {t.security.copiedHint}
        </Alert>
      ) : null}

      {pages.error ? (
        <ErrorState error={pages.error} onRetry={reload} />
      ) : !pages.data ? (
        <ListSkeleton />
      ) : events.length === 0 ? (
        <EmptyState>{activeFilters > 0 ? t.security.noMatch : t.security.noEvents}</EmptyState>
      ) : (
        <>
          <Table stack="list" busy={pages.loading}>
            <TableHeader>
              <TableRow>
                <TableHead>{t.security.when}</TableHead>
                <TableHead>{t.security.what}</TableHead>
                <TableHead>{t.security.who}</TableHead>
                <TableHead>{t.security.where}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {events.map((e) => (
                <TableRow key={e.id} className={stackedBreak}>
                  <TableCell className="whitespace-nowrap tabular-nums stacked:order-2 stacked:w-auto stacked:text-xs stacked:text-muted-foreground">
                    <RelativeDate iso={e.occurred_at} timeZone={timeZone} time />
                  </TableCell>
                  <TableCell className="whitespace-normal stacked:order-1 stacked:w-auto stacked:min-w-0 stacked:flex-1">
                    <span className={cn('font-medium', failures.has(e.kind) && 'text-destructive')}>{kindLabel(e.kind)}</span>
                    {reasonLabel(e.reason) && e.reason !== 'signed_out' ? (
                      <span className="block text-xs text-muted-foreground">{reasonLabel(e.reason)}</span>
                    ) : null}
                  </TableCell>
                  <TableCell className="whitespace-normal stacked:order-3 stacked:w-auto stacked:text-xs">
                    {/* The account filters the list to its sign-ins. */}
                    {e.user_id && filter.user !== e.user_id ? (
                      <a
                        {...linkTo({ name: 'security', tab: 'sign-ins', filter: clean({ ...filter, user: e.user_id }) }, () => setFilter('user', e.user_id!))}
                        aria-label={t.security.onlyFor(accountName(e))}
                        title={t.security.onlyFor(accountName(e))}
                        className={linkVariants()}
                      >
                        {accountName(e)}
                      </a>
                    ) : (
                      accountName(e)
                    )}
                    {e.user_email && e.user_name ? <span className="block text-xs break-all text-muted-foreground">{e.user_email}</span> : null}
                    {e.actor_name && e.actor_id !== e.user_id ? (
                      <span className="block text-xs text-muted-foreground">{t.security.by(e.actor_name)}</span>
                    ) : null}
                  </TableCell>
                  <TableCell className="whitespace-normal text-muted-foreground stacked:order-4 stacked:w-auto stacked:text-xs">
                    {e.user_agent ? deviceText(e.user_agent) : null}
                    {e.ip ? <span className="block tabular-nums">{e.ip}</span> : null}
                    {e.source ? <span className="block text-xs">{sourceLabel(e.source)}</span> : null}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <OlderButton pages={pages} label={t.security.older} />
        </>
      )}
    </>
  )
}

/** The account an event names: its user, or an unknown email told apart by its hash's start. */
function accountName(e: SecurityEntry): string {
  if (e.user_name) return e.user_name
  return e.email_ref ? t.security.unknownAccountRef(e.email_ref) : t.security.unknownAccount
}

/** The filter without empty values, so addresses stay short. */
function clean(f: SecurityFilter): SecurityFilter {
  return Object.fromEntries(Object.entries(f).filter(([, v]) => v)) as SecurityFilter
}

/**
 * Signed-in devices: every user's live sign-ins, last used first. Whoever
 * manages users signs one out; their own device here is marked and signs out
 * with the usual Sign out.
 */
function Devices({ timeZone }: { timeZone: string | undefined }) {
  const { client } = useApi()
  const session = useSession()
  const list = useLoad<LiveSession[]>(() => client.security.sessions())
  const canExport = session.can('workwear.data.export')
  const [busy, setBusy] = useState<string | null>(null)
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const mayEnd = session.can('identity.user.write')
  const current = decodeToken(session.token)?.sid

  const end = async (s: LiveSession) => {
    setBusy(s.id)
    setMessage(null)
    try {
      await client.security.endSession(s.id)
      setMessage({ ok: true, text: t.security.signedOut(s.user_name) })
      list.reload()
    } catch (err) {
      setMessage({ ok: false, text: errorText(err) })
    } finally {
      setBusy(null)
    }
  }

  const people = new Set((list.data ?? []).map((s) => s.user_id)).size
  // One person's devices (A13): chosen here, then signed out everywhere at once.
  const [person, setPerson] = useState('')
  const persons = useMemo(() => {
    const byId = new Map<string, { id: string; name: string; devices: number }>()
    for (const s of list.data ?? []) {
      const p = byId.get(s.user_id) ?? { id: s.user_id, name: s.user_name, devices: 0 }
      byId.set(s.user_id, { ...p, devices: p.devices + 1 })
    }
    return [...byId.values()].sort((a, b) => a.name.localeCompare(b.name))
  }, [list.data])
  // Each person's devices together, the person last seen first, their devices last used first (the list's own order).
  const shown = useMemo(() => {
    const all = list.data ?? []
    const order = new Map<string, number>()
    all.forEach((s, i) => order.set(s.user_id, Math.min(order.get(s.user_id) ?? i, i)))
    return all.filter((s) => !person || s.user_id === person).sort((a, b) => order.get(a.user_id)! - order.get(b.user_id)!)
  }, [list.data, person])
  // The devices ticked for Export: only those the person filter shows count.
  const selection = useSelection(shown, sessionId)
  const chosen = persons.find((p) => p.id === person)
  const mine = (list.data ?? []).some((s) => s.user_id === person && s.id === current)
  const endAll = async (p: { id: string; name: string; devices: number }) => {
    if (!window.confirm(t.security.signOutAllQuestion(p.name, p.devices))) return
    setBusy(p.id)
    setMessage(null)
    try {
      await client.security.endUserSessions(p.id)
      setMessage({ ok: true, text: t.security.signedOutAll(p.name) })
      setPerson('')
      list.reload()
    } catch (err) {
      setMessage({ ok: false, text: errorText(err) })
    } finally {
      setBusy(null)
    }
  }
  return (
    <>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-prose text-sm text-muted-foreground">{t.security.devicesHint}</p>
        {/* The tab's Export beside Refresh: Security's header belongs to all three tabs. */}
        <div className="flex gap-2">
          {canExport ? (
            <Button variant="outline" disabled={shown.length === 0 || selection.active} onClick={() => selection.start(EXPORT_MODE)}>
              <Download aria-hidden />
              {t.common.export}
            </Button>
          ) : null}
          <RefreshButton loading={list.loading} onClick={list.reload} />
        </div>
      </div>
      {message ? (
        <p role={message.ok ? 'status' : 'alert'} className={cn('mb-4 text-sm', message.ok ? 'text-muted-foreground' : 'text-destructive')}>
          {message.text}
        </p>
      ) : null}
      <Loaded load={list} emptyState={t.security.noDevices}>
        {() => {
          const data = shown
          return (
          <>
            <div className="mb-3 flex flex-wrap items-center gap-2">
              <Select aria-label={t.security.person} value={person} onChange={(e) => setPerson(e.target.value)} className="w-auto">
                <option value="">{t.security.everyone}</option>
                {persons.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({p.devices})
                  </option>
                ))}
              </Select>
              {mayEnd && chosen && !mine ? (
                <Button variant="outline" aria-label={t.security.signOutAllLabel(chosen.name)} disabled={busy !== null} onClick={() => void endAll(chosen)}>
                  {t.security.signOutAll(chosen.devices)}
                </Button>
              ) : null}
            </div>
            <p className="mb-2 text-sm text-muted-foreground">
              {t.security.deviceCount(data.length)} · {t.security.people(person ? 1 : people)}
            </p>
            {/* Export starts select mode (WARE-45): its bar, the checkboxes, then the sheet. */}
            {canExport ? <ExportMode selection={selection} list={t.security.devices} columns={deviceExportColumns(timeZone)} shown={shown} /> : null}
            <Table stack="list">
              <TableHeader>
                <TableRow>
                  {/* The checkboxes are there only in select mode (WARE-45). */}
                  {selection.active ? (
                    <TableHead className={selectCellClass}>
                      <SelectAllCheckbox selection={selection} />
                    </TableHead>
                  ) : null}
                  <TableHead>{t.security.name}</TableHead>
                  <TableHead>{t.security.device}</TableHead>
                  <TableHead>{t.security.lastUsed}</TableHead>
                  <TableHead>{t.security.signedInAt}</TableHead>
                  {mayEnd ? <TableHead className="text-right">{t.security.signOut}</TableHead> : null}
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.map((s) => {
                  const device = deviceText(s.user_agent)
                  return (
                    <TableRow key={s.id} {...selectRowProps(selection, s.id)} className={cn('stacked:grid stacked:grid-cols-[minmax(0,1fr)_auto] stacked:gap-x-3', selectRowClass(selection, s.id))}>
                      {selection.active ? (
                        <TableCell className={selectCellClass}>
                          <RowCheckbox selection={selection} id={s.id} name={`${s.user_name}, ${device}`} />
                        </TableCell>
                      ) : null}
                      <TableCell className="whitespace-normal stacked:col-start-1 stacked:row-start-1">
                        <span className="font-medium">{s.user_name}</span>
                        {s.id === current ? (
                          <Badge variant="outline" className="ml-2 align-middle">
                            {t.security.thisDevice}
                          </Badge>
                        ) : null}
                        <span className="block text-xs break-all text-muted-foreground">{s.user_email}</span>
                      </TableCell>
                      <TableCell className="whitespace-normal stacked:col-start-1 stacked:row-start-2 stacked:text-xs">
                        {device}
                        <span className="block text-xs text-muted-foreground tabular-nums">
                          {s.ip}
                          {' · '}
                          {s.keep_signed_in ? t.security.keptSignedIn : t.security.untilBrowserCloses}
                        </span>
                      </TableCell>
                      <TableCell className="whitespace-nowrap tabular-nums stacked:col-start-1 stacked:row-start-3 stacked:text-xs stacked:text-muted-foreground">
                        <span className="hidden stacked:inline">{t.security.lastUsed} </span>
                        <RelativeDate iso={s.last_used_at} timeZone={timeZone} time sentence />
                      </TableCell>
                      <TableCell className="whitespace-nowrap tabular-nums stacked:hidden">
                        <RelativeDate iso={s.created_at} timeZone={timeZone} time />
                      </TableCell>
                      {mayEnd ? (
                        <TableCell className="text-right stacked:col-start-2 stacked:[grid-row:1/span_3] stacked:flex stacked:items-center">
                          {/* In select mode the row's own actions step aside: a click ticks the row. */}
                          {selection.active ? null : (
                            <>
                              {s.id === current ? null : (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  className="pointer-coarse:h-11"
                                  aria-label={t.security.signOutDevice(device, s.user_name)}
                                  disabled={busy !== null}
                                  onClick={() => void end(s)}
                                >
                                  {t.security.signOut}
                                </Button>
                              )}
                            </>
                          )}
                        </TableCell>
                      ) : null}
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </>
          )
        }}
      </Loaded>
    </>
  )
}

/** The flags on a user, as badges' words: Administrator, no sign-in, unused for the dormant period. */
function flagLabel(flag: string, days: number): string {
  switch (flag) {
    case 'administrator':
      return t.security.administrator
    case 'no_sign_in':
      return t.security.noSignIn
    case 'dormant':
      return t.security.dormant(days)
    default:
      return flag
  }
}

/**
 * The access review: every user with their roles, what those allow and their
 * last sign-in, the users worth a look marked, and Mark as reviewed, which the
 * Audit log records.
 */
function Review({ timeZone, navigate }: { timeZone: string | undefined; navigate: Navigate }) {
  const { client } = useApi()
  const session = useSession()
  const review = useLoad<AccessReview>(() => client.security.review())
  const [marked, setMarked] = useState<AccessReview | null>(null)
  const [show, setShow] = useState<ReviewShow>('all')
  // Edit on a row: the user's account as Users edits it, for whoever manages users.
  const canEdit = session.can('identity.user.write')
  const accounts = useLoad(() => (canEdit ? client.users.list() : Promise.resolve([])), [canEdit])
  const roleList = useLoad(() => (canEdit ? client.roles.list() : Promise.resolve([])), [canEdit])
  const [editing, setEditing] = useState<User>()
  const [saved, setSaved] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string>()
  const data = marked ?? review.data

  const mark = async () => {
    setSaving(true)
    setError(undefined)
    try {
      setMarked(await client.security.markReviewed())
    } catch (err) {
      setError(errorText(err))
    } finally {
      setSaving(false)
    }
  }
  const reload = () => {
    setMarked(null)
    review.reload()
  }

  if (review.error && !data) return <ErrorState error={review.error} onRetry={reload} />
  if (!data) return <Loading />
  const days = data.dormant_after_days
  const counts = Object.fromEntries(reviewShows.map((s) => [s, data.users.filter((u) => inReview(u, s)).length])) as Record<ReviewShow, number>
  const users = data.users.filter((u) => inReview(u, show))
  const last = data.last_review

  return (
    <>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-prose text-sm text-muted-foreground">{t.security.reviewHint(days)}</p>
        <RefreshButton loading={review.loading} onClick={reload} />
      </div>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-y border-border py-3">
        <p className="text-sm">
          {last ? (
            <>
              <span className="font-medium">{t.security.lastReviewed}</span>{' '}
              <a {...linkTo({ name: 'audit', filter: { area: 'security' }, event: last.event_id }, navigate)} className={linkVariants()}>
                <RelativeDate iso={last.at} timeZone={timeZone} time sentence />
              </a>
              {last.by_name ? ` ${t.security.reviewedBy(last.by_name)}` : null}
            </>
          ) : (
            t.security.neverReviewed
          )}
        </p>
        <div className="flex flex-wrap gap-2">
          {session.can('identity.user.write') ? (
            <a {...linkTo({ name: 'users' }, navigate)} className={cn(buttonVariants({ variant: 'outline' }))}>
              {t.security.manageUsers}
            </a>
          ) : null}
          <Button disabled={saving} onClick={() => void mark()}>
            {t.security.markReviewed}
          </Button>
        </div>
      </div>
      {marked ? (
        <p role="status" className="mb-4 text-sm text-muted-foreground">
          {t.security.markedReviewed}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="mb-4 text-sm text-destructive">
          {error}
        </p>
      ) : null}

      <Segmented
        label={t.security.reviewShow}
        layout="scroll"
        className="mb-3"
        value={show}
        onChange={setShow}
        options={reviewShows.map((s) => ({ value: s, label: reviewShowLabel(s, days), count: counts[s] }))}
      />
      <p role="status" className="mb-3 text-sm text-muted-foreground empty:hidden">
        {saved}
      </p>
      {users.length === 0 ? (
        <EmptyState>{show === 'all' ? t.users.noUsers : t.security.noMarked}</EmptyState>
      ) : (
        <Table stack="list" stackBelow="lg">
          <TableHeader>
            <TableRow>
              <TableHead>{t.security.name}</TableHead>
              <TableHead>{t.security.roles}</TableHead>
              <TableHead>{t.security.permissions}</TableHead>
              <TableHead>{t.security.lastSignIn}</TableHead>
              <TableHead>
                <span className="sr-only">{t.users.actions}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {users.map((u) => {
              const account = accounts.data?.find((a) => a.id === u.id)
              return (
                <ReviewRow
                  key={u.id}
                  user={u}
                  days={days}
                  timeZone={timeZone}
                  you={u.id === session.userId}
                  navigate={navigate}
                  onEdit={account && roleList.data ? () => setEditing(account) : undefined}
                />
              )
            })}
          </TableBody>
        </Table>
      )}
      <UserForm
        open={editing !== undefined}
        user={editing}
        roles={roleList.data ?? []}
        onClose={() => setEditing(undefined)}
        onSaved={(message) => {
          setEditing(undefined)
          setSaved(message)
          accounts.reload()
          reload()
        }}
      />

      {data.unused_roles.length > 0 ? (
        <section className="mt-6">
          <h2 className="text-base font-semibold">{t.security.unusedRoles}</h2>
          <p className="mb-2 text-sm text-muted-foreground">{t.security.unusedRolesHint}</p>
          <p className="flex flex-wrap gap-1">
            {data.unused_roles.map((r) => (
              <Badge key={r.id} variant="secondary">
                {roleName(r)}
              </Badge>
            ))}
          </p>
        </section>
      ) : null}
    </>
  )
}

/** The access review's tabs: everyone, anyone marked, or one mark. */
const reviewShows = ['all', 'marked', ...ACCESS_FLAGS] as const
type ReviewShow = (typeof reviewShows)[number]

function inReview(u: ReviewUser, show: ReviewShow): boolean {
  return show === 'all' ? true : show === 'marked' ? u.flags.length > 0 : u.flags.includes(show)
}

function reviewShowLabel(show: ReviewShow, days: number): string {
  if (show === 'all') return t.security.reviewAll
  if (show === 'marked') return t.security.reviewMarked
  if (show === 'administrator') return t.security.administrators
  return flagLabel(show, days)
}

function ReviewRow({
  user: u,
  days,
  timeZone,
  you,
  navigate,
  onEdit,
}: {
  user: ReviewUser
  days: number
  timeZone: string | undefined
  you: boolean
  navigate: Navigate
  /** Edit the account; none for a reader who may not manage users. */
  onEdit: (() => void) | undefined
}) {
  const can = useSession().can
  const labels = u.permissions.map((p) => (isPermission(p) ? t.roles.permission[p].label : p))
  return (
    <TableRow className={cn(stackedBreak, !u.is_active && 'text-muted-foreground')}>
      <TableCell className="whitespace-normal stacked:order-1 stacked:w-auto stacked:min-w-0 stacked:flex-1">
        <span className="font-medium">{u.name}</span>
        {you ? (
          <Badge variant="outline" className="ml-2 align-middle">
            {t.users.you}
          </Badge>
        ) : null}
        <span className="block text-xs break-all text-muted-foreground">{u.email}</span>
        <span className="mt-1 flex flex-wrap gap-1">
          {u.is_active ? null : <IssueBadge label={t.security.inactive} variant="outline" issues={[t.security.inactiveIssue]} />}
          {/* Administrators show by their role, and no sign-in in its column. */}
          {u.flags
            .filter((f) => f === 'dormant')
            .map((f) => (
              <IssueBadge key={f} label={flagLabel(f, days)} variant="destructive" issues={[t.security.dormantIssue(days)]} />
            ))}
        </span>
      </TableCell>
      <TableCell className="whitespace-normal stacked:order-3 stacked:w-full">
        <span className="flex flex-wrap gap-1">
          {u.roles.length === 0 ? <span className="text-xs text-muted-foreground">{t.security.noRoles}</span> : null}
          {u.roles.map((r) => (
            <Badge key={r.id} variant={r.key === 'admin' ? 'default' : 'secondary'}>
              {roleName(r)}
            </Badge>
          ))}
        </span>
      </TableCell>
      <TableCell className="whitespace-normal stacked:order-4 stacked:w-full stacked:text-xs">
        {labels.length === 0 ? null : (
          <details>
            <summary className="cursor-pointer text-sm stacked:text-xs">{t.security.permissionCount(labels.length)}</summary>
            <ul className="mt-1 list-disc pl-5 text-xs text-muted-foreground">
              {labels.map((l) => (
                <li key={l}>{l}</li>
              ))}
            </ul>
          </details>
        )}
      </TableCell>
      <TableCell className="whitespace-nowrap tabular-nums stacked:order-2 stacked:w-auto stacked:text-xs stacked:text-muted-foreground">
        {u.last_sign_in_at ? <RelativeDate iso={u.last_sign_in_at} timeZone={timeZone} time /> : <span className="text-muted-foreground">{t.security.noSignIn}</span>}
        {u.live_sessions > 0 ? <span className="block text-xs text-muted-foreground">{t.security.signedInOn(u.live_sessions)}</span> : null}
      </TableCell>
      {/* What to do about it: edit the account, or look at what the person did. */}
      <TableCell className="text-right whitespace-nowrap stacked:order-1 stacked:w-auto">
        <span className="inline-flex gap-1">
          {onEdit ? (
            <Button size="sm" variant="outline" onClick={onEdit} aria-label={t.users.editUserLabel(u.name)}>
              {t.common.edit}
            </Button>
          ) : null}
          <MoreActions label={t.common.moreActions(u.name)}>
            <DropdownMenuItem onClick={() => navigate({ name: 'security', tab: 'sign-ins', filter: { user: u.id } })}>{t.security.signIns}</DropdownMenuItem>
            {can('audit.event.read') ? (
              <DropdownMenuItem onClick={() => navigate({ name: 'audit', filter: { actor: u.id } })}>{t.security.changesMade}</DropdownMenuItem>
            ) : null}
          </MoreActions>
        </span>
      </TableCell>
    </TableRow>
  )
}
