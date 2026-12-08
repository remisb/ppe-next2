import type { Role, User } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { MIN_PASSWORD_LENGTH, useApi, useSession } from '@ppe/app-shell'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { DropdownMenuItem } from '@ppe/ui/components/dropdown-menu'
import { Field, Input, PasswordInput, Select, controlProps } from '@ppe/ui/components/field'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { MoreActions } from '@ppe/ui/components/more-actions'
import { Segmented } from '@ppe/ui/components/segmented'
import { SortMenu, SortableHead } from '@ppe/ui/components/sortable'
import { EmptyState, Loaded, PageHeader } from '@ppe/ui/components/states'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@ppe/ui/components/table'
import { type SortColumn, type SortState, newestFirst, sortRows } from '@ppe/ui/lib/sort'
import { combineLoads, errorText, useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { IssueBadge } from '@ppe/ui/components/issue-badge'
import { EXPORT_MODE, ExportMode } from '@ppe/ui/components/export-mode'
import { RowCheckbox, SelectAllCheckbox, selectCellClass, selectRowClass } from '@ppe/ui/components/selection-bar'
import { selectRowProps, useSelection } from '@ppe/ui/lib/use-selection'
import { Download, Plus } from 'lucide-react'
import { type FormEvent, useEffect, useMemo, useState } from 'react'

import { t } from '@/i18n'
import { userExportColumns } from '@/lib/list-export'
import type { Route, UserStatus } from '@/lib/router'
import { type UserDraft, type UserErrors, draftOf, ownAccountLocks, roleGrants, roleName, roleRank, rolesOf, secondFactorOf, validateNewPassword, validateUser } from '@/lib/users'

/** A row's key in the selection; a module constant, so the hook's memos hold. */
const userId = (u: User) => u.id

type UserSort = 'name' | 'email' | 'roles' | 'status'

const columns = (): SortColumn<UserSort>[] => [
  { key: 'name', label: t.users.name, kind: 'text' },
  { key: 'email', label: t.users.email, kind: 'text' },
  { key: 'roles', label: t.users.roles, kind: 'text' },
  { key: 'status', label: t.users.status },
]

/**
 * Users: the accounts that sign in to the apps, and the roles each holds.
 * For whoever manages users; the navigation shows it to them alone, and the
 * API refuses everyone else.
 */
export function UsersPage({
  route,
  navigate,
}: {
  route: Extract<Route, { name: 'users' }>
  navigate: (to: Route, options?: { replace?: boolean; scroll?: boolean }) => void
}) {
  const { client } = useApi()
  const session = useSession()
  const canExport = session.can('workwear.data.export')
  const allowed = session.can('identity.user.write')
  const users = useLoad(() => (allowed ? client.users.list() : Promise.resolve([])))
  const roleList = useLoad(() => (allowed ? client.roles.list() : Promise.resolve([])))
  const allRoles = roleList.data ?? []
  const [filter, setFilter] = useState('')
  const [editing, setEditing] = useState<User | 'new' | null>(null)
  // What the last save did, as a status line (a screen reader hears it too).
  const [saved, setSaved] = useState('')
  const [resetting, setResetting] = useState<User | null>(null)
  // A refused Reset authenticator, said as an error (its success goes on the status line).
  const [failed, setFailed] = useState('')

  // Reset authenticator (A12-5c): asked first, then said on the status line.
  const resetAuthenticator = async (u: User) => {
    if (!window.confirm(t.users.confirmResetAuthenticator(u.name))) return
    setFailed('')
    try {
      await client.users.resetSecondFactor(u.id)
      setSaved(t.users.authenticatorResetFor(u.name))
      users.reload()
    } catch (err) {
      setSaved('')
      setFailed(errorText(err))
    }
  }

  // Newest first until a column is sorted (WARE-55); a third click on it returns there.
  const [sort, setSort] = useState<SortState<UserSort> | null>(null)
  const sortProps = { sort, onSort: setSort, allowNone: true }
  const timeZone = useLoad(() => (allowed ? client.settings() : Promise.resolve(undefined))).data?.timezone

  // The status tabs and the role filter are in the address (a role's user count on Roles opens them); the search is not.
  const { status, role } = route
  const setFilters = (next: { status?: UserStatus | undefined; role?: string | undefined }) => {
    const to = { status, role, ...next }
    navigate({ name: 'users', ...(to.status ? { status: to.status } : {}), ...(to.role ? { role: to.role } : {}) }, { replace: true, scroll: false })
  }
  // Searched and filtered by role; the tabs count these, then show their own.
  const matching = useMemo(() => {
    const q = filter.trim().toLowerCase()
    return (users.data ?? []).filter((u) => (!q || `${u.name} ${u.email}`.toLowerCase().includes(q)) && (!role || u.role_ids.includes(role)))
  }, [users.data, filter, role])
  const activeCount = matching.filter((u) => u.is_active).length
  const shown = useMemo(() => {
    const inTab = matching.filter((u) => !status || u.is_active === (status === 'active'))
    return sortRows(newestFirst(inTab), sort, (u, key) => {
      switch (key) {
        case 'name':
          return u.name
        case 'email':
          return u.email
        case 'roles':
          return roleRank(u, allRoles)
        case 'status':
          return u.is_active ? 0 : 1
      }
    })
  }, [matching, roleList.data, status, sort])
  // The users ticked for Export: only those the tab, role and search show count.
  const selection = useSelection(shown, userId)

  if (!allowed) {
    return (
      <>
        <PageHeader title={t.users.title} />
        <EmptyState>{t.users.onlyAdmins}</EmptyState>
      </>
    )
  }

  return (
    <>
      <PageHeader
        title={t.users.title}
        description={t.users.description}
        // Export: in the header from md, in ⋯ below; it starts select mode (WARE-45), on a phone too.
        secondary={canExport ? [{ label: t.common.export, icon: Download, onClick: () => selection.start(EXPORT_MODE), showFrom: 'md', disabled: shown.length === 0 || selection.active }] : []}
        primary={{ label: t.users.addUser, short: t.common.add, icon: Plus, onClick: () => setEditing('new') }}
      />
      <Segmented<UserStatus | 'all'>
        label={t.users.show}
        layout="fit"
        className="mb-3"
        value={status ?? 'all'}
        onChange={(v) => setFilters({ status: v === 'all' ? undefined : v })}
        options={[
          { value: 'all', label: t.users.allUsers, count: users.data ? matching.length : undefined },
          { value: 'active', label: t.common.active, count: users.data ? activeCount : undefined },
          { value: 'inactive', label: t.common.inactive, count: users.data ? matching.length - activeCount : undefined },
        ]}
      />
      <div className="mb-4 flex flex-wrap gap-2">
        <Input
          type="search"
          enterKeyHint="search"
          placeholder={t.users.searchPlaceholder}
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          aria-label={t.users.searchLabel}
          data-shortcut="search"
          className="min-w-0 flex-1 md:max-w-sm"
        />
        <Select aria-label={t.users.role} value={role ?? ''} onChange={(e) => setFilters({ role: e.target.value || undefined })} className="w-auto">
          <option value="">{t.users.allRoles}</option>
          {allRoles.map((r) => (
            <option key={r.id} value={r.id}>
              {roleName(r)}
            </option>
          ))}
        </Select>
      </div>
      <p role="status" className="mb-3 text-sm text-muted-foreground empty:hidden">
        {saved}
      </p>
      {failed ? (
        <p role="alert" className="mb-3 text-sm text-destructive">
          {failed}
        </p>
      ) : null}
      {/* Export starts select mode (WARE-45): its bar, the checkboxes, then the sheet. */}
      {canExport ? <ExportMode selection={selection} list={t.users.title} columns={userExportColumns(allRoles, timeZone)} shown={shown} /> : null}
      <Loaded load={combineLoads(users, roleList)} empty={shown.length === 0} emptyState={status || role ? t.users.noneFiltered : filter ? t.users.noMatch(filter.trim()) : t.users.noUsers}>
        {() => (
          // Where the table is narrow the users are one list of rows: name, email, then roles, with Edit and ⋯ beside them.
          <Table stack="list" stickyHead sortControl={<SortMenu columns={columns()} {...sortProps} />}>
            <TableHeader>
              <TableRow>
                {/* The checkboxes are there only in select mode (WARE-45). */}
                {selection.active ? (
                  <TableHead className={selectCellClass}>
                    <SelectAllCheckbox selection={selection} />
                  </TableHead>
                ) : null}
                {columns().map((c) => (
                  <SortableHead key={c.key} column={c} {...sortProps} />
                ))}
                <TableHead className="text-right">{t.users.actions}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {shown.map((u) => (
                <TableRow
                  key={u.id} {...selectRowProps(selection, u.id)}
                  className={cn('stacked:grid stacked:grid-cols-[minmax(0,1fr)_auto] stacked:gap-x-3', !u.is_active && 'text-muted-foreground', selectRowClass(selection, u.id))}
                >
                  {selection.active ? (
                    <TableCell className={selectCellClass}>
                      <RowCheckbox selection={selection} id={u.id} name={u.name} />
                    </TableCell>
                  ) : null}
                  <TableCell className="font-medium stacked:col-start-1 stacked:row-start-1">
                    {u.name}
                    {u.id === session.userId ? (
                      <Badge variant="outline" className="ml-2 align-middle">
                        {t.users.you}
                      </Badge>
                    ) : null}
                  </TableCell>
                  <TableCell className="break-all whitespace-normal stacked:col-start-1 stacked:row-start-2 stacked:text-xs stacked:text-muted-foreground">{u.email}</TableCell>
                  <TableCell className="stacked:col-start-1 stacked:row-start-3 stacked:pt-1">
                    <span className="flex flex-wrap gap-1">
                      {rolesOf(u.role_ids, allRoles).map((r) => (
                        <Badge key={r.id} variant={r.key === 'admin' ? 'default' : 'secondary'}>
                          {roleName(r)}
                        </Badge>
                      ))}
                      {/* Stacked, an inactive account says so beside its roles; an active one needs no word. */}
                      {u.is_active ? null : (
                        <IssueBadge label={t.common.inactive} variant="outline" issues={[t.users.inactiveIssue]} className="hidden stacked:inline-flex" />
                      )}
                      <SecondFactorBadge state={secondFactorOf(u, allRoles)} className="hidden stacked:inline-flex" />
                    </span>
                  </TableCell>
                  <TableCell className="stacked:hidden">
                    <span className="flex flex-wrap gap-1">
                      {u.is_active ? <Badge variant="secondary">{t.common.active}</Badge> : <IssueBadge label={t.common.inactive} variant="outline" issues={[t.users.inactiveIssue]} />}
                      <SecondFactorBadge state={secondFactorOf(u, allRoles)} />
                    </span>
                  </TableCell>
                  <TableCell className="text-right whitespace-nowrap stacked:col-start-2 stacked:flex stacked:[grid-row:1/span_3] stacked:items-center stacked:gap-1">
                    {/* In select mode the row's own actions step aside: a click ticks the row. */}
                    {selection.active ? null : (
                      <>
                        <Button size="sm" variant="outline" onClick={() => setEditing(u)} aria-label={t.users.editUserLabel(u.name)}>
                          {t.common.edit}
                        </Button>{' '}
                        <MoreActions label={t.common.moreActions(u.name)}>
                          <DropdownMenuItem onClick={() => setResetting(u)}>{t.users.resetPassword}</DropdownMenuItem>
                          {/* Never one's own: the API refuses it, as it would end the sign-in asking. */}
                          {u.second_factor && u.id !== session.userId ? (
                            <DropdownMenuItem onClick={() => void resetAuthenticator(u)}>{t.users.resetAuthenticator}</DropdownMenuItem>
                          ) : null}
                          {session.can('audit.event.read') ? (
                            <DropdownMenuItem onClick={() => navigate({ name: 'audit', filter: { entity_type: 'user', entity_id: u.id } })}>
                              {t.users.changes}
                            </DropdownMenuItem>
                          ) : null}
                        </MoreActions>
                      </>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Loaded>
      <UserForm
        open={editing !== null}
        user={editing === 'new' || editing === null ? undefined : editing}
        roles={allRoles}
        onClose={() => setEditing(null)}
        onSaved={(message) => {
          setEditing(null)
          setSaved(message)
          setFailed('')
          users.reload()
        }}
      />
      <ResetPassword user={resetting} onClose={() => setResetting(null)} />
    </>
  )
}

/** The second factor's badge (A12-5c): on, or needed and not set up yet; nothing otherwise. */
function SecondFactorBadge({ state, className }: { state: 'on' | 'missing' | undefined; className?: string }) {
  if (state === 'on') return <IssueBadge label={t.users.secondFactor} variant="secondary" issues={[t.users.secondFactorOnIssue]} className={className} />
  if (state === 'missing') return <IssueBadge label={t.users.notSetUp} variant="warning" issues={[t.users.notSetUpIssue]} className={className} />
  return null
}

/** Add User (with a first password) or Edit User (profile, roles, active). */
/** Add User or Edit User: the account, its roles and whether it may sign in; also the access review's Edit. */
export function UserForm({
  open,
  user,
  roles,
  onClose,
  onSaved,
}: {
  open: boolean
  user: User | undefined
  roles: readonly Role[]
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const session = useSession()
  const [d, setD] = useState<UserDraft>(() => draftOf(user, roles))
  const [errors, setErrors] = useState<UserErrors>({})
  const [serverError, setServerError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const isNew = !user
  const locks = ownAccountLocks(user, session.userId, roles)

  useEffect(() => {
    if (open) {
      setD(draftOf(user, roles))
      setErrors({})
      setServerError(undefined)
    }
  }, [open, user, roles])

  const clearError = (k: keyof UserErrors) => setErrors(({ [k]: _, ...rest }) => rest)
  const set = (k: 'name' | 'email' | 'password' | 'confirm') => (e: { target: { value: string } }) => {
    setD((cur) => ({ ...cur, [k]: e.target.value }))
    clearError(k)
  }
  const toggleRole = (r: Role, on: boolean) => {
    setD((cur) => {
      const ids = on ? [...cur.roleIds, r.id] : cur.roleIds.filter((x) => x !== r.id)
      return { ...cur, roleIds: rolesOf(ids, roles).map((x) => x.id) }
    })
    clearError('roles')
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const v = validateUser(d, isNew)
    setErrors(v)
    setServerError(undefined)
    if (Object.keys(v).length > 0) return
    const name = d.name.trim()
    // Ask first before an account stops signing in, or loses Administrator.
    const deactivating = user?.is_active === true && !d.isActive
    const admin = roles.find((r) => r.key === 'admin')?.id
    const losingAdmin = admin !== undefined && user?.role_ids.includes(admin) === true && !d.roleIds.includes(admin)
    if (deactivating && !window.confirm(t.users.confirmDeactivate(name))) return
    if (losingAdmin && !window.confirm(t.users.confirmRemoveAdmin(name))) return
    setBusy(true)
    try {
      const profile = { name, email: d.email.trim(), role_ids: d.roleIds }
      if (user) await client.users.update(user.id, { ...profile, is_active: d.isActive })
      else await client.users.create({ ...profile, password: d.password })
      onSaved(!user ? t.users.addedUser(name) : deactivating ? t.users.deactivatedUser(name) : t.users.savedUser(name))
    } catch (err) {
      if (err instanceof ApiError && err.isConflict) setErrors({ email: t.users.emailTaken })
      else setServerError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={user ? t.users.editUser(user.name) : t.users.addUser}
      description={user ? t.users.editDescription : t.users.addDescription}
footer={<FormSheetActions form="user-form" onCancel={onClose} busy={busy} submitLabel={user ? undefined : t.users.addUser} />}
    >
      <form id="user-form" onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
        <Field label={t.users.name} required error={errors.name}>
          {(p) => <Input {...controlProps(p)} autoComplete="off" value={d.name} onChange={set('name')} autoFocus />}
        </Field>
        <Field label={t.users.email} required error={errors.email}>
          {(p) => (
            <Input {...controlProps(p)} type="email" inputMode="email" autoComplete="off" autoCapitalize="none" spellCheck={false} value={d.email} onChange={set('email')} />
          )}
        </Field>

        <fieldset className="sm:col-span-2" aria-describedby={errors.roles ? 'user-roles-error' : undefined}>
          <legend className="mb-1.5 text-sm font-medium">
            {t.users.roles}<span className="text-destructive"> *</span>
          </legend>
          <div className="grid gap-1">
            {roles.map((r) => {
              const locked = locks.roleIds.includes(r.id)
              return (
                <label key={r.id} className={cn('flex min-h-11 items-start gap-3 rounded-md py-2 text-sm', locked && 'opacity-70')}>
                  <input
                    type="checkbox"
                    className="mt-0.5 size-5 shrink-0 accent-primary"
                    checked={d.roleIds.includes(r.id)}
                    disabled={locked}
                    onChange={(e) => toggleRole(r, e.target.checked)}
                  />
                  <span>
                    <span className="font-medium">{roleName(r)}</span>
                    <span className="block text-muted-foreground">
                      {roleGrants(r)}
                      {locked ? t.users.adminLocked : ''}
                    </span>
                  </span>
                </label>
              )
            })}
          </div>
          {errors.roles ? (
            <p id="user-roles-error" role="alert" className="mt-1 text-xs text-destructive">
              {errors.roles}
            </p>
          ) : null}
        </fieldset>

        {isNew ? (
          <>
            <Field label={t.users.password} required error={errors.password} hint={t.account.atLeast(MIN_PASSWORD_LENGTH)}>
              {(p) => <PasswordInput {...controlProps(p)} autoComplete="new-password" value={d.password} onChange={set('password')} />}
            </Field>
            <Field label={t.users.confirmPassword} required error={errors.confirm}>
              {(p) => <PasswordInput {...controlProps(p)} autoComplete="new-password" value={d.confirm} onChange={set('confirm')} />}
            </Field>
          </>
        ) : (
          <label className={cn('flex min-h-11 items-start gap-3 text-sm sm:col-span-2', locks.active && 'opacity-70')}>
            <input
              type="checkbox"
              className="mt-0.5 size-5 shrink-0 accent-primary"
              checked={d.isActive}
              disabled={locks.active}
              onChange={(e) => setD((cur) => ({ ...cur, isActive: e.target.checked }))}
            />
            <span>
              <span className="font-medium">{t.common.active}</span>
              <span className="block text-muted-foreground">
                {locks.active ? t.users.cannotDeactivateOwn : t.users.inactiveExplained}
              </span>
            </span>
          </label>
        )}

        {serverError ? (
          <p role="alert" className="text-sm text-destructive sm:col-span-2">
            {serverError}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}

/** Reset password: the admin sets a new one without knowing the old. */
function ResetPassword({ user, onClose }: { user: User | null; onClose: () => void }) {
  const { client } = useApi()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [errors, setErrors] = useState<Pick<UserErrors, 'password' | 'confirm'>>({})
  const [serverError, setServerError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)

  useEffect(() => {
    setPassword('')
    setConfirm('')
    setErrors({})
    setServerError(undefined)
    setDone(false)
  }, [user])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!user) return
    const v = validateNewPassword(password, confirm)
    setErrors(v)
    setServerError(undefined)
    if (Object.keys(v).length > 0) return
    setBusy(true)
    try {
      await client.users.setPassword(user.id, password)
      setPassword('')
      setConfirm('')
      setDone(true)
    } catch (err) {
      setServerError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={user !== null}
      onClose={onClose}
      title={t.users.resetTitle(user?.name ?? '')}
      description={t.users.resetDescription}
      footer={
        done ? (
          <Button onClick={onClose}>{t.users.done}</Button>
        ) : (
          <FormSheetActions form="reset-password-form" onCancel={onClose} busy={busy} submitLabel={t.users.setPassword} />
        )
      }
    >
      {done ? (
        <p role="status" className="text-sm">
          {t.users.passwordChangedFor(user?.name ?? '')}
        </p>
      ) : (
        <form id="reset-password-form" onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
          <Field label={t.account.newPassword} required error={errors.password} hint={t.account.atLeast(MIN_PASSWORD_LENGTH)}>
            {(p) => (
              <PasswordInput
                {...controlProps(p)}
                autoComplete="new-password"
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value)
                  setErrors({})
                }}
                autoFocus
              />
            )}
          </Field>
          <Field label={t.account.confirmNewPassword} required error={errors.confirm}>
            {(p) => (
              <PasswordInput
                {...controlProps(p)}
                autoComplete="new-password"
                value={confirm}
                onChange={(e) => {
                  setConfirm(e.target.value)
                  setErrors({})
                }}
              />
            )}
          </Field>
          {serverError ? (
            <p role="alert" className="text-sm text-destructive sm:col-span-2">
              {serverError}
            </p>
          ) : null}
        </form>
      )}
    </FormSheet>
  )
}
