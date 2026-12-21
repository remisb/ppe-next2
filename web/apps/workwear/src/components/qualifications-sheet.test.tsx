import type { Employee, QualificationsView, Topology, TopologyHolding, TopologyVersion } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { useQualificationsSheet } from './qualifications'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// The sheet's <dialog> as a browser opens it.
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false
}

const client = {
  qualifications: {
    saveCard: vi.fn<(id: string, hs: TopologyHolding[]) => Promise<QualificationsView>>(),
    topology: vi.fn<() => Promise<TopologyVersion>>(),
  },
}
vi.mock('@ppe/app-shell', () => ({ useApi: () => ({ client }) }))

const v1 = seedJSON as Topology
// Version 2, published while the card is open: Plastic Welding retired, and Material's "Black" taken out of the group.
const v2: Topology = {
  ...v1,
  tags: v1.tags.map((tg) => (tg.code === 'plastic_welding' ? { ...tg, retired: true } : tg)),
  groups: v1.groups.map((g) => (g.code === 'material' ? { ...g, tags: g.tags.filter((x) => x !== 'black') } : g)),
}
const version = (n: number, body: Topology): TopologyVersion => ({
  number: n,
  state: 'published',
  note: '',
  created_at: '',
  created_by_user_id: null,
  updated_at: '',
  updated_by_user_id: null,
  published_at: '',
  published_by_user_id: null,
  body,
})
const saved: TopologyHolding[] = [
  { path: 'positions', tag: 'welder', role: 'main' },
  { path: 'welding/process', tag: 'tig', record: 'r1' },
  { path: 'welding/scope', tag: 'pipe', record: 'r1' },
  { path: 'welding/material', tag: 'black', record: 'r1' },
]
const card: QualificationsView = {
  employee_id: 'e1',
  holdings: saved,
  topology_version: 1,
  updated_at: null,
  updated_by_user_id: null,
  latest_version: 1,
  problems: [],
  warnings: [],
}
const employee = { id: 'e1', full_name: 'Test Person' } as Employee

let opener: () => void = () => {}
function Screen() {
  const sheet = useQualificationsSheet(employee, { card, topology: v1 }, () => {})
  opener = sheet.open
  return sheet.element
}

let unmount = () => {}
afterEach(() => {
  unmount()
  vi.clearAllMocks()
})

const flush = () => act(async () => {})

describe('Edit Qualifications… against a version published while it is open', () => {
  it('keeps the unsaved choices, builds the card from the newest version and lists the choice it took away', async () => {
    const container = document.body.appendChild(document.createElement('div'))
    const root = createRoot(container)
    act(() => root.render(<Screen />))
    unmount = () => {
      act(() => root.unmount())
      container.remove()
    }
    act(() => opener())
    const dialog = container.querySelector('dialog') as HTMLDialogElement
    const chip = (name: string, within: string) =>
      [...(dialog.querySelector(`[aria-label="${within}"]`)?.querySelectorAll('button') ?? [])].find((b) => b.textContent === name) as HTMLButtonElement

    // An unrelated edit: Hydraulics under Other Skills.
    act(() => chip('Hydraulics', 'Other Skills').click())
    // The server, on version 2, refuses Black, which version 2 took out of Material.
    client.qualifications.saveCard.mockRejectedValueOnce(
      new ApiError(400, 'invalid', undefined, undefined, undefined, {
        code: 'qualification.invalid',
        findings: [{ code: 'unknown_tag', path: 'welding/material', tag: 'black', record: 'r1' }],
      }),
    )
    client.qualifications.topology.mockResolvedValueOnce(version(2, v2))
    act(() => (dialog.querySelector('form') as HTMLFormElement).requestSubmit())
    await flush()

    expect(client.qualifications.saveCard).toHaveBeenCalledTimes(1)
    expect(dialog.textContent).toContain('The qualifications topology changed to version 2 while you were editing.')
    const stale = dialog.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(stale?.textContent).toContain('Welding Capability › Material › Black')
    // The unrelated edit is still there; Plastic Welding, retired in version 2, is no longer offered.
    expect(chip('Hydraulics', 'Other Skills').getAttribute('aria-pressed')).toBe('true')
    expect(chip('Plastic Welding', 'Other Skills')).toBeUndefined()

    // Taking Black away and saving again sends the rest, the edit included.
    client.qualifications.saveCard.mockResolvedValueOnce(card)
    act(() => (stale?.querySelector('button') as HTMLButtonElement).click())
    act(() => (dialog.querySelector('form') as HTMLFormElement).requestSubmit())
    await flush()
    const sent = client.qualifications.saveCard.mock.calls[1]?.[1] ?? []
    expect(sent.map((h) => `${h.path}:${h.tag}`).sort()).toEqual(['other/systems:hydraulics', 'positions:welder', 'welding/process:tig', 'welding/scope:pipe'])
  })

  it('lists a choice newly made in a group the newest version retired, which the card no longer draws', async () => {
    const container = document.body.appendChild(document.createElement('div'))
    const root = createRoot(container)
    act(() => root.render(<Screen />))
    unmount = () => {
      act(() => root.unmount())
      container.remove()
    }
    act(() => opener())
    const dialog = container.querySelector('dialog') as HTMLDialogElement
    const material = [...dialog.querySelectorAll('[role="group"]')].find((g) => g.textContent?.startsWith('Material'))
    act(() => ([...(material?.querySelectorAll('button') ?? [])].find((b) => b.textContent === 'Stainless') as HTMLButtonElement).click())
    // Version 2 retires Material, the group: Stainless, chosen in this card, is refused.
    const v2: Topology = { ...v1, groups: v1.groups.map((g) => (g.code === 'material' ? { ...g, retired: true } : g)) }
    client.qualifications.saveCard.mockRejectedValueOnce(
      new ApiError(400, 'invalid', undefined, undefined, undefined, {
        code: 'qualification.invalid',
        findings: [{ code: 'retired', path: 'welding/material', tag: 'stainless', record: 'r1' }],
      }),
    )
    client.qualifications.topology.mockResolvedValueOnce(version(2, v2))
    act(() => (dialog.querySelector('form') as HTMLFormElement).requestSubmit())
    await flush()
    const stale = dialog.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(stale?.textContent).toContain('Welding Capability › Material › Stainless')
    // Black, held before, stays held and is not listed: a retired group's earlier choices may stay (decision 11).
    expect(stale?.textContent).not.toContain('Black')
    client.qualifications.saveCard.mockResolvedValueOnce(card)
    act(() => (stale?.querySelector('button') as HTMLButtonElement).click())
    act(() => (dialog.querySelector('form') as HTMLFormElement).requestSubmit())
    await flush()
    const sent = client.qualifications.saveCard.mock.calls[1]?.[1] ?? []
    expect(sent.map((h) => `${h.path}:${h.tag}`).sort()).toEqual(['positions:welder', 'welding/material:black', 'welding/process:tig', 'welding/scope:pipe'])
  })

  it('Cancel sends nothing', () => {
    const container = document.body.appendChild(document.createElement('div'))
    const root = createRoot(container)
    act(() => root.render(<Screen />))
    unmount = () => {
      act(() => root.unmount())
      container.remove()
    }
    act(() => opener())
    const dialog = container.querySelector('dialog') as HTMLDialogElement
    const cancel = [...dialog.querySelectorAll('button')].find((b) => b.textContent === 'Cancel') as HTMLButtonElement
    act(() => cancel.click())
    expect(client.qualifications.saveCard).not.toHaveBeenCalled()
  })
})
