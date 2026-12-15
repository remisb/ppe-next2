import type { DocumentValidity, EmployeeStatus, HeldAsset, Migris, Permission } from '@ppe/api-client'

import type { Due, EmployeeItem } from './employee-items'
import { expired } from './identity'
import { migrisView } from './migris'
import { seesVaultDocuments } from './vault'

/**
 * The employee's page's tabs (WARE-65, Proposal B of the WARE-57 mockups), in
 * their order. Overview first; each other tab holds the parts the page drew
 * before (docs/ux/employee-page.md, "As built (WARE-65)").
 */
export const employeeTabs = ['overview', 'person', 'employment', 'qualifications', 'workwear', 'assets', 'documents', 'changes'] as const
export type EmployeeTab = (typeof employeeTabs)[number]

export function isEmployeeTab(v: string | null | undefined): v is EmployeeTab {
  return (employeeTabs as readonly string[]).includes(v ?? '')
}

/**
 * The tabs a viewer may see something in, by permission, never by role.
 * Employment, Workwear and Changes show to anyone who may open the employee;
 * Person takes See employee profiles (details, notes, photos) or Personnel
 * Documents (Identity), while the line of an ID document's validity that
 * anyone may read is on Overview; Qualifications See qualifications (ADR 0011);
 * Company assets either register; Documents the vault's readers (seesVaultDocuments).
 */
export function visibleTabs(can: (p: Permission) => boolean): EmployeeTab[] {
  return employeeTabs.filter((tab) => {
    switch (tab) {
      case 'person':
        return can('employee.profile.read') || can('personnel.document.read')
      case 'qualifications':
        return can('competence.qualification.read')
      case 'assets':
        return can('asset.sim.read') || can('asset.equipment.read')
      case 'documents':
        return seesVaultDocuments(can)
      default:
        return true
    }
  })
}

/** The tab to open: the one asked for if the viewer may see it, else Overview. */
export function openTab(asked: EmployeeTab | undefined, visible: readonly EmployeeTab[]): EmployeeTab {
  return asked && visible.includes(asked) ? asked : 'overview'
}

export type Tone = 'danger' | 'warning' | 'info'

/** One row of Needs attention: what is wrong, in the tab where it is put right. */
export type Attention =
  /** Items overdue or due for replacement within 30 days and not on an order yet: Reorder. */
  | { kind: 'replace'; tone: Tone; due: Due[] }
  /** Orders placed and not yet given. */
  | { kind: 'ordered'; tone: Tone; orders: number; items: number }
  /** A size Create Order needs is missing: Edit Sizes. */
  | { kind: 'sizes'; tone: Tone; clothing: boolean; shoes: boolean }
  /** A held asset whose form was signed on paper, its signed copy not uploaded. */
  | { kind: 'signedCopy'; tone: Tone; held: HeldAsset }
  /** A former employee still holds an asset: Return. */
  | { kind: 'heldAfterLeaving'; tone: Tone; held: HeldAsset }
  /** A current ID document has expired. */
  | { kind: 'idExpired'; tone: Tone; document: DocumentValidity }
  /** The Migris permit ends within 60 days or has ended, not submitted again since (WARE-73): Submit for Migris…. */
  | { kind: 'migrisPermit'; tone: Tone; validUntil: string; ended: boolean }
  /** The qualifications break a rule tightened since they were saved (ADR 0011 decision 10): Edit Qualifications…. */
  | { kind: 'qualifications'; tone: Tone; problems: number }

/** Where each row is put right. */
export const attentionTab: Record<Attention['kind'], EmployeeTab> = {
  replace: 'workwear',
  ordered: 'workwear',
  sizes: 'workwear',
  signedCopy: 'assets',
  heldAfterLeaving: 'assets',
  idExpired: 'person',
  migrisPermit: 'person',
  qualifications: 'qualifications',
}

export interface AttentionInput {
  status: EmployeeStatus
  /** replacementsDue's, for the items given. */
  due: readonly Due[]
  /** The lines on orders not yet given. */
  ordered: readonly EmployeeItem[]
  /** missingSizes', or null when the viewer may not see sizes. */
  missing: { clothing: boolean; shoes: boolean } | null
  /** The assignments of the kinds the viewer may see, or undefined while loading or for none. */
  held?: readonly HeldAsset[] | undefined
  /** The current ID documents, only for a viewer with Personnel Documents. */
  validity?: readonly DocumentValidity[] | undefined
  /** Migris, for a reader of the profile (null otherwise, as the API answers it). */
  migris?: Migris | null | undefined
  /** How many problems the newest topology finds in the person's qualifications, for a reader of them. */
  qualificationProblems?: number | undefined
  /** YYYY-MM-DD in the organisation's time zone. */
  today: string
}

const rank: Record<Tone, number> = { danger: 0, warning: 1, info: 2 }

/**
 * Needs attention on the employee's Overview, worst first: built only from
 * what the app records today. A former employee's sizes and replacements no
 * longer matter; what they still hold does.
 */
export function needsAttention(i: AttentionInput): Attention[] {
  const out: Attention[] = []
  const former = i.status === 'former'
  if (!former) {
    const replace = i.due.filter((d) => d.dueSoon && !d.reordered)
    if (replace.length > 0) out.push({ kind: 'replace', tone: replace.some((d) => d.overdue) ? 'danger' : 'warning', due: replace })
    if (i.missing && (i.missing.clothing || i.missing.shoes)) out.push({ kind: 'sizes', tone: 'warning', ...i.missing })
  }
  if (i.ordered.length > 0) {
    const orders = new Set(i.ordered.map((l) => l.orderId)).size
    out.push({ kind: 'ordered', tone: 'info', orders, items: i.ordered.reduce((n, l) => n + l.quantity, 0) })
  }
  // Held: not returned, and not written off as not returned.
  for (const h of i.held ?? []) {
    if (h.returned_date !== null || h.not_returned_at !== null) continue
    if (former) out.push({ kind: 'heldAfterLeaving', tone: 'danger', held: h })
    else if (h.paper_form_signed && !h.signed_copy_uploaded) out.push({ kind: 'signedCopy', tone: 'warning', held: h })
  }
  for (const d of i.validity ?? []) {
    if (expired(d.expires_on, i.today)) out.push({ kind: 'idExpired', tone: 'danger', document: d })
  }
  const migris = migrisView({ status: i.status, migris: i.migris ?? null }, i.today)
  if (migris?.kind === 'ending') out.push({ kind: 'migrisPermit', tone: migris.ended ? 'danger' : 'warning', validUntil: migris.validUntil, ended: migris.ended })
  if (i.qualificationProblems) out.push({ kind: 'qualifications', tone: 'warning', problems: i.qualificationProblems })
  return out.sort((a, b) => rank[a.tone] - rank[b.tone])
}

/** A tab's dot: the worst row it puts right, danger or warning; none for notes alone. */
export function tabAttention(rows: readonly Attention[], tab: EmployeeTab): 'danger' | 'warning' | undefined {
  const tones = rows.filter((r) => attentionTab[r.kind] === tab).map((r) => r.tone)
  if (tones.includes('danger')) return 'danger'
  if (tones.includes('warning')) return 'warning'
  return undefined
}
