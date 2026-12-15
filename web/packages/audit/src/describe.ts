/**
 * How one recorded change reads: its action, and each changed field with its
 * value before and after, in the language in use.
 */
import { type AuditEntry, type AuditSource, isAuditEvent } from '@ppe/api-client'
import { formatEuro, intlLocale } from '@ppe/i18n'
import { formatDateTime, formatDay } from '@ppe/ui/lib/dates'
import { deviceName } from '@ppe/ui/lib/devices'

import { type AuditText, auditText } from './text.ts'

/** Names the app cannot know from the event alone: roles and permissions by id or key. */
export interface DescribeOptions {
  roleName?: (id: string) => string | undefined
  permissionLabel?: (key: string) => string | undefined
}

/** One field of a change; null where it had no value on that side. */
export interface FieldChange {
  key: string
  label: string
  before: string | null
  after: string | null
}

type Format =
  | 'text'
  | 'money'
  | 'months'
  | 'cm'
  | 'bool'
  | 'language'
  | 'sizeGroup'
  | 'icon'
  | 'status'
  | 'method'
  | 'roles'
  | 'permissions'
  | 'lines'
  | 'date'
  | 'changed'
  | 'kind'
  | 'category'
  | 'whereabouts'
  | 'output'
  | 'list'
  | 'providers'
  | 'photoUses'
  | 'simCodes'
  | 'count'
  | 'vaultType'
  | 'labels'
  | 'topologyChanges'

/**
 * The fields shown, in the order shown, and how their values read. A field not
 * listed is shown as it is stored; `hidden` ones (ids that name nothing a
 * person reads) are left out.
 */
const fields: [key: keyof AuditText['fields'], format: Format][] = [
  ['first_name', 'text'],
  ['merged_employee_name', 'text'],
  ['merged_into_name', 'text'],
  ['other_employee_name', 'text'],
  ['last_name', 'text'],
  ['name', 'text'],
  ['email', 'text'],
  ['code', 'text'],
  ['description', 'text'],
  ['details', 'text'],
  ['preferred_language', 'language'],
  ['language', 'language'],
  ['notes_changed', 'changed'],
  ['height_cm', 'cm'],
  ['clothing_size', 'text'],
  ['shoe_size', 'text'],
  ['size_group', 'sizeGroup'],
  ['icon', 'icon'],
  ['accounting_price_cents', 'money'],
  ['purchase_price_cents', 'money'],
  ['service_period_months', 'months'],
  ['display_rank', 'text'],
  // A catalogue item's supplier by its name then (supplier_id is hidden), and a supplier's details (supplier.created …).
  ['supplier', 'text'],
  // An employee's employment (employee.employed …): the company's name then, and the period's days.
  ['company', 'text'],
  ['started_on', 'text'],
  ['ended_on', 'text'],
  // A company's (company.created …, company.made_default).
  ['is_default', 'bool'],
  ['previous_default', 'text'],
  ['company_code', 'text'],
  ['vat_code', 'text'],
  ['address', 'text'],
  ['city', 'text'],
  ['postal_code', 'text'],
  ['country', 'text'],
  ['contact_person', 'text'],
  ['phone', 'text'],
  ['website', 'text'],
  ['bank_account', 'text'],
  ['active', 'bool'],
  ['is_active', 'bool'],
  ['role_ids', 'roles'],
  // A role's and a grant's changes as access records them (A12-2a): its actions are permissions.
  ['role_id', 'roles'],
  ['permissions', 'permissions'],
  ['actions', 'permissions'],
  ['lines', 'lines'],
  ['orders', 'count'],
  ['assignments', 'count'],
  ['photos', 'count'],
  ['employments', 'count'],
  ['record_number', 'text'],
  ['status', 'status'],
  ['total_cents', 'money'],
  ['method', 'method'],
  ['confirmed_name', 'text'],
  ['document_hash', 'text'],
  // How a form left the app (print or pdf), and an export's format (csv, json) as stored.
  ['format', 'output'],
  ['expires_at', 'date'],
  ['link', 'text'],
  ['users', 'text'],
  ['active_users', 'text'],
  ['administrators', 'text'],
  ['dormant', 'text'],
  ['no_sign_in', 'text'],
  ['from', 'text'],
  ['to', 'text'],
  ['area', 'text'],
  ['event', 'text'],
  ['actor', 'text'],
  ['entity_type', 'text'],
  ['entity_id', 'text'],
  ['rows', 'text'],
  ['older_than', 'text'],
  ['kind', 'kind'],
  ['category', 'category'],
  ['inventory_no', 'text'],
  ['serial_no', 'text'],
  ['sim_no', 'text'],
  ['phone_no', 'text'],
  ['provider', 'text'],
  ['providers', 'providers'],
  ['default_provider', 'text'],
  ['default_non_return_value_cents', 'money'],
  ['default_plan', 'text'],
  ['plan', 'text'],
  ['non_return_value_cents', 'money'],
  ['connection_status', 'status'],
  ['received_date', 'text'],
  ['comment_changed', 'changed'],
  // An identity document's (personnel.document_recorded …): never a sealed field.
  ['issuing_state', 'text'],
  ['issued_on', 'text'],
  ['expires_on', 'text'],
  ['copies', 'text'],
  // A kept scan's (personnel.scan_kept …): its page count, never a name.
  ['pages', 'text'],
  ['on_employee_record', 'bool'],
  ['birth_date_changed', 'changed'],
  ['nationality_changed', 'changed'],
  ['sex_changed', 'changed'],
  ['shown', 'text'],
  ['employment_ended_on', 'text'],
  // Migris's (employee.migris_submitted …, WARE-70): its days as written, never the notes.
  ['submitted_on', 'text'],
  ['responded_on', 'text'],
  ['migris_submitted_on', 'text'],
  // A person's qualifications (competence.qualifications_changed, ADR 0011): the choices by their codes.
  ['qualifications_added', 'list'],
  ['qualifications_removed', 'list'],
  ['topology_version', 'text'],
  ['qualifications', 'text'],
  // The qualifications topology's Publish and Discard draft (ADR 0011): each change as its kind and item.
  ['changes', 'topologyChanges'],
  ['cards_to_fix', 'count'],
  // A Take over in the draft (competence.topology_lock_taken_over, Q6): the item (the actor took it over).
  ['item', 'text'],
  ['hold_until', 'text'],
  ['hold_reason', 'text'],
  ['documents', 'text'],
  ['retention_months', 'months'],
  // Settings → AI's (settings.ai_changed …): never the key, only its last four characters.
  ['enabled', 'bool'],
  ['quality', 'text'],
  ['budget_micro_usd', 'text'],
  ['key', 'text'],
  ['sim_codes', 'simCodes'],
  ['employee_name', 'text'],
  ['given_date', 'text'],
  ['returned_date', 'text'],
  ['whereabouts', 'whereabouts'],
  // A document's (vault.document_uploaded …): its type by name, its dates as written, its links by name.
  ['title', 'text'],
  ['type', 'vaultType'],
  ['number', 'text'],
  ['document_date', 'date'],
  ['valid_from', 'date'],
  ['valid_until', 'date'],
  ['links', 'labels'],
  ['origin', 'text'],
  ['note', 'text'],
  // A sealed document's title changes without its words; retention's day and a removal.
  ['title_changed', 'changed'],
  ['template_version', 'text'],
  ['body_sha256', 'text'],
  ['retain_until', 'date'],
  ['removed', 'bool'],
  ['file_name', 'text'],
  ['content_type', 'text'],
  ['size_bytes', 'text'],
  ['sha256', 'text'],
  ['uses', 'photoUses'],
  ['recipient', 'text'],
  ['cc', 'text'],
  ['subject', 'text'],
  ['body', 'text'],
  // An App Launcher tile's (app.registered, app.changed …; launcher.app_registered … since A15-3c).
  ['slug', 'text'],
  ['parent', 'text'],
  ['group', 'text'],
  ['color', 'text'],
  ['href', 'text'],
  ['tier', 'text'],
  ['stage', 'text'],
  ['name_en', 'text'],
  ['name_lt', 'text'],
  ['name_ru', 'text'],
  ['any_of', 'permissions'],
  ['all_of', 'permissions'],
  ['place', 'text'],
  // A published version's and a channel's (app.version_published, app.channel_moved …).
  ['version', 'text'],
  ['profile', 'text'],
  ['capabilities', 'list'],
  ['commit', 'text'],
  ['files', 'text'],
  ['bytes', 'text'],
  ['channel', 'text'],
  ['label_en', 'text'],
  ['label_lt', 'text'],
  ['label_ru', 'text'],
  ['versions', 'list'],
  ['stable_follows_deploys', 'bool'],
]

/** Stored with an event but naming nothing a reader needs: ids, and the currency (always EUR). */
const hidden = new Set([
  'employee_id',
  'confirmation_id',
  'assignment_id',
  'photo_id',
  'edited_from',
  'document_id',
  'currency',
  'prices',
  'merged_employee_id',
  'merged_into_id',
  'other_employee_id',
  'supplier_id',
  'employment_id',
  'company_id',
  // access's role and grant snapshots: who and where, which the record names, and a built-in's code fields.
  'guarded',
  'requires_mfa',
  'assignable_on',
  'principal_kind',
  'principal_id',
  'scope_type',
  'scope_id',
  // Whose lock a Take over ended (competence.topology_lock_taken_over): an id only.
  'held_by_user_id',
])

/** Events from before migration 0021 hold the accounting price under this key. */
const legacyKeys: Record<string, string> = { unit_price_cents: 'accounting_price_cents' }

/** The action, "Price changed"; an event this app does not know yet shows as stored. */
export function auditTitle(event: string): string {
  return isAuditEvent(event) ? auditText().events[event] : event
}

/** App Launcher's apps' names by slug, in the language in use (setAppNames). */
let appNames: Record<string, string> = {}

/**
 * Names the apps registered in App Launcher, by slug: each app's frame sets
 * them once the user's launcher list is loaded (@ppe/launcher's appNames).
 */
export function setAppNames(names: Record<string, string>): void {
  appNames = names
}

/**
 * Where a change was made, or "Not recorded" for one from before that was; an
 * app registered in App Launcher by its name (setAppNames), else its slug.
 */
export function sourceLabel(source: AuditSource | null): string {
  const t = auditText()
  if (!source) return t.notRecorded
  const known: Record<string, string> = t.sources
  return known[source] ?? appNames[source] ?? source
}

/** The area's name on the filter; an unknown one as stored. */
export function areaLabel(area: string): string {
  const areas: Record<string, string> = auditText().areas
  return areas[area] ?? area
}

/** "Chrome on Windows" for the sign-in a change was made in. */
export function deviceText(userAgent: string): string {
  const t = auditText()
  const { browser, system } = deviceName(userAgent)
  if (browser && system) return t.deviceOn(browser, system)
  return browser ?? system ?? t.unknownDevice
}

function format(value: unknown, how: Format, options: DescribeOptions): string | null {
  const t = auditText()
  if (value === null || value === undefined) return null
  switch (how) {
    case 'money':
      return typeof value === 'number' ? formatEuro(value) : String(value)
    case 'months':
      return typeof value === 'number' ? t.months(value) : String(value)
    case 'cm':
      return `${String(value)} cm`
    case 'bool':
      return value === true ? t.yes : value === false ? t.no : String(value)
    case 'changed':
      return value === true ? t.changed : null
    case 'language':
      return typeof value === 'string' ? (new Intl.DisplayNames([intlLocale()], { type: 'language' }).of(value) ?? value) : String(value)
    case 'sizeGroup':
      return t.sizeGroups[String(value)] ?? String(value)
    case 'icon':
      return t.icons[String(value)] ?? String(value)
    case 'status':
      return t.statuses[String(value)] ?? String(value)
    case 'method':
      return t.methods[String(value)] ?? String(value)
    case 'kind':
      return t.kinds[String(value)] ?? String(value)
    case 'category':
      return t.categories[String(value)] ?? String(value)
    case 'whereabouts':
      return t.whereabouts[String(value)] ?? String(value)
    case 'output':
      return t.outputs[String(value)] ?? String(value)
    case 'simCodes':
      return t.simCodes[String(value)] ?? String(value)
    case 'roles':
      if (typeof value === 'string') return options.roleName?.(value) ?? value
      if (!Array.isArray(value)) return String(value)
      if (value.length === 0) return t.none
      return options.roleName ? value.map((id) => options.roleName!(String(id)) ?? String(id)).join(', ') : t.roles(value.length)
    case 'permissions':
      if (!Array.isArray(value)) return String(value)
      if (value.length === 0) return t.none
      return options.permissionLabel ? value.map((k) => options.permissionLabel!(String(k)) ?? String(k)).join(', ') : t.permissionCount(value.length)
    case 'count':
      return Array.isArray(value) ? new Intl.NumberFormat(intlLocale()).format(value.length) : String(value)
    case 'list':
      if (!Array.isArray(value)) return String(value)
      return value.length === 0 ? t.none : value.map(String).join(', ')
    case 'providers':
      // Names, from before migration 0039; since then each with its e-mail and plan.
      if (!Array.isArray(value)) return String(value)
      return value.length === 0 ? t.none : value.map(providerText).join(', ')
    case 'topologyChanges':
      if (!Array.isArray(value)) return String(value)
      return value.length === 0
        ? t.none
        : value
            .map((c: { kind?: string; item?: string }) => `${t.topologyChanges[String(c.kind)] ?? String(c.kind)} ${String(c.item ?? '').replace(/^(group|tag):/, '')}`)
            .join(', ')
    case 'photoUses':
      if (!Array.isArray(value)) return String(value)
      return value.length === 0 ? t.none : value.map((u) => t.photoUses[String(u)] ?? String(u)).join(', ')
    case 'lines':
      return Array.isArray(value) ? t.items(value.length) : String(value)
    case 'date':
      // A calendar date as it is (no timezone moves it); a moment in this browser's time.
      if (typeof value !== 'string') return String(value)
      return /^\d{4}-\d{2}-\d{2}$/.test(value) ? formatDay(value) : formatDateTime(value, undefined)
    case 'vaultType':
      return t.vaultTypes[String(value)] ?? String(value)
    case 'labels':
      // Linked records by their names then: [{kind, id, label}].
      if (!Array.isArray(value)) return String(value)
      return value.length === 0 ? t.none : value.map((l) => (typeof l === 'object' && l !== null && 'label' in l ? String(l.label) : String(l))).join(', ')
    case 'text':
      return value === '' ? null : typeof value === 'object' ? JSON.stringify(value) : String(value)
  }
}

/** A SIM provider as a change lists it: "Telia (sim@telia.lt, Biz 10 GB)". */
function providerText(p: unknown): string {
  if (typeof p !== 'object' || p === null) return String(p)
  const { name, email, default_plan } = p as { name?: unknown; email?: unknown; default_plan?: unknown }
  const extra = [email, default_plan].filter((x): x is string => typeof x === 'string' && x !== '')
  return extra.length > 0 ? `${String(name)} (${extra.join(', ')})` : String(name)
}

/**
 * The fields a change shows, known ones first in a fixed order, then any
 * other stored field as it is. A field equal on both sides is left out unless
 * the change created the record (no before), which shows what it began with.
 */
export function auditChanges(entry: Pick<AuditEntry, 'before' | 'after'>, options: DescribeOptions = {}): FieldChange[] {
  const t = auditText()
  const before = normalise(entry.before)
  const after = normalise(entry.after)
  const created = entry.before === null
  const keys = new Set([...Object.keys(before), ...Object.keys(after)])
  const out: FieldChange[] = []
  const add = (key: string, label: string, how: Format) => {
    const b = format(before[key], how, options)
    const a = format(after[key], how, options)
    if (b === null && a === null) return
    if (!created && b === a) return
    out.push({ key, label, before: b, after: a })
  }
  for (const [key, how] of fields) {
    if (keys.delete(key)) add(key, t.fields[key], how)
  }
  for (const key of keys) {
    if (!hidden.has(key)) add(key, key, 'text')
  }
  return out
}

function normalise(side: Record<string, unknown> | null): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(side ?? {})) out[legacyKeys[k] ?? k] = v
  return out
}
