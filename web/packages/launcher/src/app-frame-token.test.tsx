import type { LauncherAppView } from '@ppe/api-client'
import type { AppContext } from '@remisb/foundation-core'
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// A published app on the apps origin, signed in by its token: useApi gives
// the foundation's app client, whose context is the page's.
const api = vi.hoisted(() => ({ value: {} as Record<string, unknown> }))
vi.mock('@ppe/app-shell', async (actual) => ({ ...(await actual<object>()), useApi: () => api.value }))

const { AppFrame } = await import('./app-frame.tsx')

// React warns unless it is told this is a test environment for act().
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const replace = vi.fn()
let unmount = () => {}
beforeEach(() => {
  replace.mockReset()
  vi.stubGlobal('location', { ...window.location, pathname: '/sim-scan/review', search: '?q=1', replace })
})
afterEach(() => {
  unmount()
  vi.unstubAllGlobals()
})

const ctx = (more: Partial<AppContext> = {}): AppContext => ({
  slug: 'sim-scan', mount: '/sim-scan/', files: '/files/sim-scan/2026.12.09-a/', version: '2026.12.09-a', channel: 'stable', api: 'https://work.example.com/api/v1', ...more,
})

async function frame(context: AppContext, forApp: () => Promise<LauncherAppView>) {
  api.value = {
    appClient: { context },
    client: { launcher: { forApp: vi.fn(forApp), mine: vi.fn(() => new Promise(() => {})) } },
    session: { userId: 'u1' },
    signOut: vi.fn(),
  }
  const el = document.body.appendChild(document.createElement('div'))
  const root = createRoot(el)
  unmount = () => {
    act(() => root.unmount())
    el.remove()
  }
  await act(async () =>
    root.render(
      <AppFrame name="Scan SIMs" navLabel="Scan SIMs">
        <p>screen</p>
      </AppFrame>,
    ),
  )
  return el
}

const beta = { name: 'beta' as const, version: '2026.12.08-b', published_at: '2026-12-08T09:00:00Z' }
const stable = { name: 'stable' as const, version: '2026.12.09-a', published_at: '2026-12-09T09:00:00Z' }

describe('AppFrame on the apps origin', () => {
  it("sends a tester who opened Stable on to the channel they chose, on the same screen, and shows the way to the launcher for several apps", async () => {
    const el = await frame(ctx(), async () => ({ several: true, preview: true, channels: [stable, beta], channel: 'beta' }))
    expect(replace).toHaveBeenCalledWith('/sim-scan/~beta/review?q=1')
    expect(el.querySelector('a[aria-label="Apps"]')).not.toBeNull()
  })

  it('keeps Stable, with no way to the launcher, for someone with one app', async () => {
    const el = await frame(ctx(), async () => ({ several: false, preview: false, channels: [] }))
    expect(replace).not.toHaveBeenCalled()
    // Its token may not read the launcher: the frame never asks.
    expect((api.value['client'] as { launcher: { mine: ReturnType<typeof vi.fn> } }).launcher.mine).not.toHaveBeenCalled()
    expect(el.textContent).toContain('screen')
    expect(el.querySelector('a[aria-label="Apps"]')).toBeNull()
  })

  it('sends a channel its user is not given back to Stable, and fails closed when the view cannot be read', async () => {
    vi.stubGlobal('location', { ...window.location, pathname: '/sim-scan/~beta/review', search: '', replace })
    let el = await frame(ctx({ mount: '/sim-scan/~beta/', channel: 'beta' }), async () => ({ several: true, preview: false, channels: [] }))
    expect(replace).toHaveBeenCalledWith('/sim-scan/~stable/review')
    expect(el.textContent).not.toContain('screen')
    unmount()
    replace.mockReset()
    el = await frame(ctx({ mount: '/sim-scan/~beta/', channel: 'beta' }), async () => {
      throw new Error('offline')
    })
    expect(replace).toHaveBeenCalledWith('/sim-scan/~stable/review')
  })

  it("shows a tester on Beta the stripe, and lets them stay", async () => {
    vi.stubGlobal('location', { ...window.location, pathname: '/sim-scan/~beta/', search: '', replace })
    const el = await frame(ctx({ mount: '/sim-scan/~beta/', channel: 'beta', version: '2026.12.08-b' }), async () => ({ several: true, preview: true, channels: [stable, beta], channel: 'beta' }))
    expect(replace).not.toHaveBeenCalled()
    expect(el.querySelector('[role="note"]')?.textContent).toContain('2026.12.08-b')
    expect(el.textContent).toContain('screen')
  })
})
