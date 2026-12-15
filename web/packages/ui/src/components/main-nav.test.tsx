import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import { Brand, NavFlyout, NavNarrowContext, NavTip } from './main-nav.tsx'

// React warns unless it is told this is a test environment for act().
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount = () => {}

function render(node: ReactNode) {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(node))
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return container
}

afterEach(() => unmount())

describe('the app mark', () => {
  it('is the emblem and the app’s name, not a link, when it goes nowhere', () => {
    const el = render(<Brand name="Workwear & Equipment" />)
    expect(el.querySelector('a')).toBeNull()
    expect(el.textContent).toBe('Workwear & Equipment')
  })

  it('links to App Launcher, named by the app and where it goes', () => {
    const el = render(<Brand name="Workwear & Equipment" to={{ href: '/apps/', label: 'App Launcher' }} />)
    const link = el.querySelector('a')
    expect(link?.getAttribute('href')).toBe('/apps/')
    expect(link?.title).toBe('App Launcher')
    // Its name comes from its text (web/AGENTS.md), never aria-label.
    expect(link?.hasAttribute('aria-label')).toBe(false)
    expect(link?.textContent).toBe('Workwear & Equipment, App Launcher')
  })
})

describe('the collapsed sidebar (WARE-75)', () => {
  it('leaves an item as it is until the sidebar is collapsed', () => {
    const el = render(
      <NavTip label="Orders">
        <a href="/orders">Orders</a>
      </NavTip>,
    )
    const link = el.querySelector('a')
    expect(link?.getAttribute('href')).toBe('/orders')
    expect(link?.hasAttribute('data-slot')).toBe(false)
  })

  it('names a collapsed item with a tooltip, its link unchanged', () => {
    const el = render(
      <NavNarrowContext value>
        <NavTip label="Orders">
          <a href="/orders">Orders</a>
        </NavTip>
      </NavNarrowContext>,
    )
    const link = el.querySelector('a')
    expect(link?.getAttribute('href')).toBe('/orders')
    expect(link?.getAttribute('data-slot')).toBe('tooltip-trigger')
  })

  it('keeps a section with screens a link to its first screen, its flyout closed until pointed at', () => {
    const el = render(
      <NavNarrowContext value>
        <NavFlyout label="Company Assets" screens={<a href="/assets/equipment">Equipment</a>}>
          <a href="/assets/sim-cards">Company Assets</a>
        </NavFlyout>
      </NavNarrowContext>,
    )
    expect(el.querySelector('a')?.getAttribute('href')).toBe('/assets/sim-cards')
    expect(document.querySelector('[data-slot=nav-flyout]')).toBeNull()
  })
})
