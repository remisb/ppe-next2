import type { AppClient, AppMe } from '@remisb/foundation-core'
import { act } from 'react'
import { type Root, createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { type ApiContext, useApi } from './context.ts'
import { TokenApiProvider } from './token-api.tsx'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const API = 'https://workwear.test/api/v1'

const me: AppMe = {
  user: { id: 'u1', email: 'r@ppe.test', name: 'Rūta', locale: 'lt' },
  app: 'sim-scan',
  actions: ['asset.sim.read', 'not.a.permission'],
}

type Seen = { url: string; headers: Headers }

/** The foundation's app client as a fake: its hand-over's answer, its /apps/me, and the requests its fetch was given. */
function fakeApp(result: 'signed-in' | 'redirected' | 'fail', answer: (url: string) => Response = () => new Response('{}', { status: 200 })) {
  const seen: Seen[] = []
  let onSignedOut: (() => void) | undefined
  const c = {
    context: { slug: 'sim-scan', mount: '/sim-scan/', files: '/', version: 'v', channel: 'stable', api: API },
    signIns: 0,
    signOuts: 0,
    signedIn: false,
    async signIn() {
      c.signIns++
      if (result === 'fail') throw new Error('the code was used')
      if (result === 'signed-in') c.signedIn = true
      return result
    },
    meFails: 0,
    async me() {
      if (c.meFails > 0) {
        c.meFails--
        throw new TypeError('Failed to fetch')
      }
      return me
    },
    async signOut() {
      c.signOuts++
    },
    on(next: { onSignedOut?: () => void }) {
      onSignedOut = next.onSignedOut
    },
    async fetch(input: RequestInfo | URL, init?: RequestInit) {
      const url = String(input)
      seen.push({ url, headers: new Headers(init?.headers) })
      return answer(url)
    },
    // As the app client does: the token is dropped, then onSignedOut.
    endSession: () => {
      c.signedIn = false
      onSignedOut?.()
    },
    seen,
  }
  return c
}

let root: Root
let host: HTMLDivElement
let api: ApiContext | null
beforeEach(() => {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  api = null
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
})

function Probe() {
  api = useApi()
  return <p>{api.session ? `${api.session.name} ${api.status}` : api.status}</p>
}

async function settle() {
  for (let i = 0; i < 5; i++) await act(async () => await new Promise((r) => setTimeout(r, 0)))
}

function render(c: ReturnType<typeof fakeApp>) {
  const langs: string[] = []
  act(() =>
    root.render(
      <TokenApiProvider api={API} app="sim-scan" setLanguage={(l) => langs.push(l)} createApp={() => c as unknown as AppClient}>
        <Probe />
      </TokenApiProvider>,
    ),
  )
  return langs
}

describe('a published app on the apps origin (TokenApiProvider)', () => {
  it('signs in by hand-over: the session is /apps/me, the app actions held its permissions, in their language', async () => {
    const c = fakeApp('signed-in')
    const langs = render(c)
    await settle()
    expect(c.signIns).toBe(1)
    expect(host.textContent).toBe('Rūta ready')
    expect([...api!.session!.permissions]).toEqual(['asset.sim.read'])
    expect(api!.session!.can('asset.sim.read')).toBe(true)
    expect(api!.session!.authTime).toBe('')
    expect(langs.at(-1)).toBe('lt')
    expect(api!.passwordPrompt).toBeNull()
    await expect(api!.signIn('a@b.c', 'x', true)).rejects.toThrow(/hand-over/)
  })

  it("runs PPE's client on the app client's fetch: the staff origin's API, no CSRF header, the app named", async () => {
    const c = fakeApp('signed-in', (url) =>
      url.endsWith('.pdf') ? new Response('%PDF', { status: 200, headers: { 'Content-Disposition': 'attachment; filename="r.pdf"' } }) : new Response('{"x":1}', { status: 200 }),
    )
    render(c)
    await settle()
    await api!.client.settings()
    const file = await api!.client.orders.recordPDF('o1')
    expect(file.filename).toBe('r.pdf')
    expect(await file.blob.text()).toBe('%PDF')
    expect(c.seen.map((s) => s.url)).toEqual(['https://workwear.test/api/v1/settings', 'https://workwear.test/api/v1/orders/o1/record.pdf'])
    for (const s of c.seen) {
      expect(s.headers.get('X-Requested-With')).toBeNull()
      expect(s.headers.get('X-PPE-App')).toBe('sim-scan')
    }
  })

  it('waits while the browser goes for a code; a failed hand-over offers Try again, which starts a new one', async () => {
    const leaving = fakeApp('redirected')
    render(leaving)
    await settle()
    expect(host.textContent).toBe('starting')
    act(() => root.unmount())
    root = createRoot(host)
    const failing = fakeApp('fail')
    render(failing)
    await settle()
    expect(host.textContent).toBe('offline')
    await act(async () => api!.retry())
    await settle()
    expect(failing.signIns).toBe(2)
  })

  it('after a failed /apps/me, Try again reads it again with the token it has: no new hand-over', async () => {
    const c = fakeApp('signed-in')
    c.meFails = 1
    render(c)
    await settle()
    expect(host.textContent).toBe('offline')
    await act(async () => api!.retry())
    await settle()
    expect([c.signIns, host.textContent]).toEqual([1, 'Rūta ready'])
  })

  it('a 401 on /apps/me hands over again without showing Offline', async () => {
    const c = fakeApp('signed-in')
    c.me = async () => {
      c.endSession()
      throw new Error('unauthenticated')
    }
    render(c)
    await settle()
    expect([c.signIns, host.textContent]).toEqual([2, 'starting'])
  })

  it('after a failed hand-over when the token ends, one Try again starts a new one', async () => {
    const c = fakeApp('signed-in')
    render(c)
    await settle()
    c.signIn = async () => {
      c.signIns++
      throw new Error('storage refused')
    }
    await act(async () => c.endSession())
    await settle()
    expect([c.signIns, host.textContent]).toEqual([2, 'offline'])
    await act(async () => api!.retry())
    await settle()
    expect(c.signIns).toBe(3)
  })

  it('hands over again when the token ends, or a request is refused 401', async () => {
    const c = fakeApp('signed-in', () => new Response('{"error":"unauthenticated"}', { status: 401 }))
    render(c)
    await settle()
    await act(async () => c.endSession())
    await settle()
    expect(c.signIns).toBe(2)
    expect(api!.session).toBeNull()
    expect(api!.status).toBe('starting')
    await act(async () => {
      await api!.client.settings().catch(() => {})
    })
    await settle()
    expect(c.signIns).toBe(3)
  })

  it('signs the app out, not the staff sign-in, and goes back to App Launcher', async () => {
    const assigned: string[] = []
    const original = window.location
    Object.defineProperty(window, 'location', { configurable: true, value: { ...original, assign: (h: string) => assigned.push(h) } })
    try {
      const c = fakeApp('signed-in')
      let out = ''
      act(() =>
        root.render(
          <TokenApiProvider api={API} app="sim-scan" setLanguage={() => {}} onSignOut={(id) => (out = id)} createApp={() => c as unknown as AppClient}>
            <Probe />
          </TokenApiProvider>,
        ),
      )
      await settle()
      await act(async () => api!.signOut())
      expect([out, c.signOuts, assigned]).toEqual(['u1', 1, ['/apps/']])
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: original })
    }
  })
})

