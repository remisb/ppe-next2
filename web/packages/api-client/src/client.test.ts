import { describe, expect, it, vi } from 'vitest'

import { CSRF_HEADER, RECENT_SIGN_IN_REQUIRED, attachmentName, createClient, historyQueryString } from './client.ts'
import { ApiError, NetworkError } from './errors.ts'

function fakeFetch(status: number, body: string) {
  return vi.fn(async (_url: string, _init?: RequestInit) => new Response(status === 204 ? null : body, { status }))
}

describe('createClient', () => {
  it('sends the JSON body', async () => {
    const f = fakeFetch(200, '{"lines":[],"orderable":false}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.orders.resolve({ employee_id: 'e1', lines: [] })
    const [url, init] = f.mock.calls[0]!
    expect(url).toBe('/api/v1/orders/resolve')
    expect(init?.method).toBe('POST')
    expect(init?.body).toBe('{"employee_id":"e1","lines":[]}')
  })

  it('signed in by the session cookie: no Authorization, the CSRF header on every request and download', async () => {
    const f = fakeFetch(200, '{"id":"u1"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.me()
    await client.orders.resolve({ employee_id: 'e1', lines: [] })
    const g = vi.fn(async () => new Response('x', { status: 200 }))
    await createClient({ fetch: g as unknown as typeof fetch }).orders.recordPDF('o1')
    for (const [, init] of [...f.mock.calls, ...(g.mock.calls as unknown as [string, RequestInit][])]) {
      const headers = init?.headers as Record<string, string>
      expect(headers['Authorization']).toBeUndefined()
      expect(headers[CSRF_HEADER]).toBe('fetch')
    }
  })

  it('signed in by an app token (csrfHeader false): no CSRF header, which the apps origin\'s CORS does not allow', async () => {
    const f = fakeFetch(200, '{"id":"u1"}')
    const client = createClient({ fetch: f as unknown as typeof fetch, csrfHeader: false, app: 'sim-scan' })
    await client.orders.resolve({ employee_id: 'e1', lines: [] })
    const headers = f.mock.calls[0]![1]?.headers as Record<string, string>
    expect(headers[CSRF_HEADER]).toBeUndefined()
    expect(headers['X-PPE-App']).toBe('sim-scan')
  })

  it('keeps a server error\'s reference', async () => {
    const f = fakeFetch(500, '{"error":"internal error","reference":"9f2c1a7e-0000-4000-8000-000000000000"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    const err = await client.overview().catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).reference).toBe('9f2c1a7e-0000-4000-8000-000000000000')
    expect((err as ApiError).shortReference).toBe('9f2c1a7e')
    const plain = await createClient({ fetch: fakeFetch(400, '{"error":"invalid"}') as unknown as typeof fetch })
      .overview()
      .catch((e: unknown) => e)
    expect((plain as ApiError).reference).toBeUndefined()
    expect((err as ApiError).code).toBeUndefined()
  })

  it("reads a problem (App Launcher's routes, the foundation's): its detail, else its title, and its code", async () => {
    const problem = '{"title":"Unprocessable Entity","status":422,"detail":"names an unknown action: x","code":"launcher.invalid","errors":[{"location":"audience","message":"names an unknown action: x"}]}'
    const err = (await createClient({ fetch: fakeFetch(422, problem) as unknown as typeof fetch })
      .apps.create({} as never)
      .catch((e: unknown) => e)) as ApiError
    expect(err.message).toBe('names an unknown action: x')
    expect(err.code).toBe('launcher.invalid')
    expect(err.isValidation).toBe(true)
    const bare = (await createClient({ fetch: fakeFetch(404, '{"title":"Not Found","status":404}') as unknown as typeof fetch })
      .apps.get('x')
      .catch((e: unknown) => e)) as ApiError
    expect(bare.message).toBe('Not Found')
  })

  it("calls App Launcher's routes under /api/v1/launcher, unwrapping its lists", async () => {
    const f = fakeFetch(200, '{"apps":[{"slug":"workwear"}]}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    expect(await client.apps.list()).toEqual([{ slug: 'workwear' }])
    expect(f.mock.calls[0]![0]).toBe('/api/v1/launcher/apps')
    const g = fakeFetch(204, '')
    await createClient({ fetch: g as unknown as typeof fetch }).launcher.chooseChannel('sim-scan', 'beta')
    expect(g.mock.calls[0]![0]).toBe('/api/v1/launcher/channels/sim-scan')
  })

  it('names the asset a number conflict is with, and sends the register\'s filters', async () => {
    const f = fakeFetch(409, '{"error":"SIM number already registered","code":"asset.sim_no_taken","existing_id":"a1"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    const err = await client.assets.create({ kind: 'SIM', inventory_no: 'SIM-000002', comment: '' }).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).isConflict).toBe(true)
    expect((err as ApiError).existingId).toBe('a1')
    expect((err as ApiError).code).toBe('asset.sim_no_taken')
    const g = fakeFetch(200, '{"assets":[],"page":1,"page_size":50,"total":0}')
    await createClient({ fetch: g as unknown as typeof fetch }).assets.list({ kind: 'SIM', held: true, q: '612 40' })
    expect(g.mock.calls[0]![0]).toBe('/api/v1/assets?kind=SIM&held=true&q=612+40')
  })
  it('uploads a signed copy as multipart form data, the file under "file"', async () => {
    const f = fakeFetch(201, '{"id":"c1","file_name":"scan.pdf"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    const file = new File(['%PDF-1.7'], 'scan.pdf', { type: 'application/pdf' })
    expect((await client.assets.uploadSignedCopy('a1', 'g1', file)).id).toBe('c1')
    const [url, init] = f.mock.calls[0]!
    expect(url).toBe('/api/v1/assets/a1/assignments/g1/signed-copies')
    expect((init?.headers as Record<string, string>)['Content-Type']).toBeUndefined()
    expect((init?.body as FormData).get('file')).toBeInstanceOf(File)
  })

  it('reports an app\'s error and reads System', async () => {
    const f = fakeFetch(204, '')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.reportError({ message: 'TypeError', path: '/orders' })
    expect(f.mock.calls[0]![0]).toBe('/api/v1/client-errors')
    expect(f.mock.calls[0]![1]?.method).toBe('POST')
    const g = fakeFetch(200, '{"errors":[],"next":null}')
    await createClient({ fetch: g as unknown as typeof fetch }).system.errors({ kind: 'client' })
    expect(g.mock.calls[0]![0]).toBe('/api/v1/system/errors?kind=client')
  })

  it('downloads an export with the name the API gives it', async () => {
    const f = vi.fn(
      async (_url: string, _init?: RequestInit) =>
        new Response('occurred_at,event\n', { status: 200, headers: { 'Content-Disposition': 'attachment; filename="audit-log-2026-10-01-2026-10-07.csv"' } }),
    )
    const client = createClient({ fetch: f as unknown as typeof fetch })
    const file = await client.audit.export('csv', { from: '2026-10-01', to: '2026-10-07', area: 'orders' })
    expect(f.mock.calls[0]![0]).toBe('/api/v1/audit-events/export?from=2026-10-01&to=2026-10-07&area=orders&format=csv')
    expect(file.filename).toBe('audit-log-2026-10-01-2026-10-07.csv')
    expect(await file.blob.text()).toBe('occurred_at,event\n')
    const refused = createClient({ fetch: fakeFetch(400, '{"error":"invalid audit filter: from and to are required"}') as unknown as typeof fetch })
    await expect(refused.audit.export('csv', {})).rejects.toThrow('from and to are required')
  })

  it('posts Mark as Ordered to /orders', async () => {
    const f = fakeFetch(201, '{"id":"o1","record_number":"WE-000001"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    const o = await client.orders.markAsOrdered({ employee_id: 'e', lines: [{ catalogue_item_id: 'i', quantity: 2, size: null }] })
    expect(o.record_number).toBe('WE-000001')
    expect(f.mock.calls[0]![0]).toBe('/api/v1/orders')
    expect(f.mock.calls[0]![1]?.method).toBe('POST')
  })

  it('sends confirmation tokens in the body, never the path', async () => {
    const f = fakeFetch(200, '{}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.confirmations.confirm('secret-token')
    expect(f.mock.calls[0]![0]).toBe('/api/v1/confirmations/confirm')
    expect(f.mock.calls[0]![1]?.body).toBe('{"token":"secret-token","confirmed":true}')
  })

  it('changes the own password with the current one', async () => {
    const f = fakeFetch(204, '')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await expect(client.changeOwnPassword('old-pass-1', 'new-pass-1')).resolves.toBeUndefined()
    expect(f.mock.calls[0]![0]).toBe('/api/v1/users/me/password')
    expect(f.mock.calls[0]![1]?.method).toBe('PUT')
    expect(f.mock.calls[0]![1]?.body).toBe('{"current_password":"old-pass-1","new_password":"new-pass-1"}')
  })

  it('updates a user with a full replace and resets a password by id', async () => {
    const f = fakeFetch(200, '{"id":"u1"}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.users.update('u1', { email: 'a@b.c', name: 'A', role_ids: ['r1'], is_active: false })
    expect(f.mock.calls[0]![0]).toBe('/api/v1/users/u1')
    expect(f.mock.calls[0]![1]?.method).toBe('PUT')
    expect(f.mock.calls[0]![1]?.body).toBe('{"email":"a@b.c","name":"A","role_ids":["r1"],"is_active":false}')
    await client.users.setPassword('u1', 'new-pass-1')
    expect(f.mock.calls[1]![0]).toBe('/api/v1/users/u1/password')
    expect(f.mock.calls[1]![1]?.body).toBe('{"password":"new-pass-1"}')
  })

  it('reads the dashboard', async () => {
    const f = fakeFetch(200, '{"months":[]}')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.dashboard()
    expect(f.mock.calls[0]![0]).toBe('/api/v1/dashboard')
    expect(f.mock.calls[0]![1]?.method).toBe('GET')
    await client.managerDashboard()
    expect(f.mock.calls[1]![0]).toBe('/api/v1/dashboard/manager')
    await client.employeeDashboard()
    expect(f.mock.calls[2]![0]).toBe('/api/v1/dashboard/employee')
  })

  it('encodes path segments', async () => {
    const f = fakeFetch(200, '[]')
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.employees.search('a/b c')
    expect(f.mock.calls[0]![0]).toBe('/api/v1/employees/by-name/a%2Fb%20c')
  })

  it('surfaces the API error message and calls onUnauthenticated on 401', async () => {
    const onUnauth = vi.fn()
    const client = createClient({
      onUnauthenticated: onUnauth,
      fetch: fakeFetch(401, 'unauthorized: invalid token') as unknown as typeof fetch,
    })
    const err = await client.me().catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).isUnauthenticated).toBe(true)
    expect((err as ApiError).message).toBe('unauthorized: invalid token')
    expect(onUnauth).toHaveBeenCalledOnce()
  })

  it('reads the JSON error field', async () => {
    const client = createClient({ fetch: fakeFetch(409, '{"error":"catalogue item name already in use"}') as unknown as typeof fetch })
    const err = (await client.catalogue.create({} as never).catch((e: unknown) => e)) as ApiError
    expect(err.isConflict).toBe(true)
    expect(err.message).toBe('catalogue item name already in use')
  })

  it('returns undefined for 204', async () => {
    const client = createClient({ fetch: fakeFetch(204, '') as unknown as typeof fetch })
    await expect(client.employees.remove('x')).resolves.toBeUndefined()
  })

  it('wraps network failures', async () => {
    const f = vi.fn(async () => {
      throw new TypeError('Failed to fetch')
    })
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await expect(client.me()).rejects.toBeInstanceOf(NetworkError)
  })
})

describe('sign-in', () => {
  /** Answers each call with the next of responses. */
  function sequence(...responses: [number, string][]) {
    return vi.fn(async (_url: string, _init?: RequestInit) => {
      const [status, body] = responses.shift()!
      return new Response(status === 204 ? null : body, { status })
    })
  }

  it('signs in with Keep me signed in; a wrong password neither renews nor signs out', async () => {
    const renew = vi.fn(async () => true)
    const onUnauth = vi.fn()
    const f = sequence([401, '{"error":"unauthenticated"}'])
    const client = createClient({ renew, onUnauthenticated: onUnauth, fetch: f as unknown as typeof fetch })
    await expect(client.login('a@b.c', 'pw', true)).rejects.toBeInstanceOf(ApiError)
    expect(f.mock.calls[0]![1]?.body).toBe('{"email":"a@b.c","password":"pw","keep_signed_in":true,"second_factor":true}')
    expect(renew).not.toHaveBeenCalled()
    expect(onUnauth).not.toHaveBeenCalled()
  })

  it('takes the second factor: login answers what comes next, and a wrong code neither renews nor signs out', async () => {
    const renew = vi.fn(async () => true)
    const onUnauth = vi.fn()
    const f = sequence(
      [200, '{"next":"enroll_totp"}'],
      [200, '{"uri":"otpauth://totp/x","qr_svg":"<svg/>","secret":"ABCD"}'],
      [400, '{"error":"the code is wrong or was used already","code":"identity.wrong_code"}'],
      [200, '{"user":{"id":"u"},"recovery_codes":["a","b"]}'],
      [401, '{"error":"unauthenticated"}'],
    )
    const client = createClient({ renew, onUnauthenticated: onUnauth, fetch: f as unknown as typeof fetch })
    expect(await client.login('a@b.c', 'pw', false)).toEqual({ next: 'enroll_totp' })
    expect((await client.totp.enroll()).secret).toBe('ABCD')
    await expect(client.totp.confirm('000000')).rejects.toMatchObject({ status: 400 })
    expect((await client.totp.confirm('123456')).recovery_codes).toEqual(['a', 'b'])
    await expect(client.totp.verify({ recovery_code: 'abcd-efgh' })).rejects.toMatchObject({ status: 401 })
    expect(f.mock.calls.map((c) => c[0])).toEqual([
      '/api/v1/auth/login',
      '/api/v1/auth/totp/enroll',
      '/api/v1/auth/totp/confirm',
      '/api/v1/auth/totp/confirm',
      '/api/v1/auth/totp',
    ])
    expect(f.mock.calls[3]![1]?.body).toBe('{"code":"123456"}')
    expect(f.mock.calls[4]![1]?.body).toBe('{"recovery_code":"abcd-efgh"}')
    // Confirm your password with the code, for someone with a second factor.
    const g = sequence([200, '{"user":{"id":"u"}}'])
    const again = createClient({ renew, onUnauthenticated: onUnauth, fetch: g as unknown as typeof fetch })
    await again.reauthenticateWithCode({ code: '123456' })
    expect(g.mock.calls[0]![0]).toBe('/api/v1/auth/reauth')
    expect(g.mock.calls[0]![1]?.body).toBe('{"code":"123456"}')
    expect(renew).not.toHaveBeenCalled()
    expect(onUnauth).not.toHaveBeenCalled()
  })

  it('recovers the sign-in on a 401 and sends the request again', async () => {
    const renew = vi.fn(async () => true)
    const onUnauth = vi.fn()
    const f = sequence([401, 'unauthenticated'], [200, '{"id":"u1"}'])
    const client = createClient({ renew, onUnauthenticated: onUnauth, fetch: f as unknown as typeof fetch })
    await expect(client.me()).resolves.toEqual({ id: 'u1' })
    expect(f).toHaveBeenCalledTimes(2)
    expect(onUnauth).not.toHaveBeenCalled()
  })

  it('signs out when the sign-in cannot be recovered', async () => {
    const onUnauth = vi.fn()
    const client = createClient({ renew: async () => false, onUnauthenticated: onUnauth, fetch: sequence([401, 'invalid token']) as unknown as typeof fetch })
    await expect(client.me()).rejects.toBeInstanceOf(ApiError)
    expect(onUnauth).toHaveBeenCalledOnce()
  })

  it('asks for the password when the server wants a recent sign-in, then tries again', async () => {
    const confirmPassword = vi.fn(async () => true)
    const f = sequence([403, '{"error":"recent sign-in required"}'], [201, '{"id":"u2"}'])
    const client = createClient({ confirmPassword, fetch: f as unknown as typeof fetch })
    await expect(client.users.create({ email: 'n@b.c', name: 'N', password: 'pw-123456', role_ids: ['r1'] })).resolves.toEqual({ id: 'u2' })
    expect(confirmPassword).toHaveBeenCalledOnce()
    expect(f).toHaveBeenCalledTimes(2)
  })

  it('leaves the 403 when the password is not confirmed, and asks for no other 403', async () => {
    const confirmPassword = vi.fn(async () => false)
    const client = createClient({ confirmPassword, fetch: sequence([403, '{"error":"recent sign-in required"}'], [403, 'forbidden']) as unknown as typeof fetch })
    const err = (await client.users.create({} as never).catch((e: unknown) => e)) as ApiError
    expect(err.status).toBe(403)
    expect(err.message).toBe(RECENT_SIGN_IN_REQUIRED)
    await expect(client.dashboard()).rejects.toBeInstanceOf(ApiError)
    expect(confirmPassword).toHaveBeenCalledOnce()
  })

  it('lists and signs out devices', async () => {
    const f = sequence([200, '[]'], [204, ''], [204, ''])
    const client = createClient({ fetch: f as unknown as typeof fetch })
    await client.sessions.list()
    await client.sessions.end('s1')
    await client.sessions.endOthers()
    expect(f.mock.calls.map((c) => `${c[1]?.method} ${c[0]}`)).toEqual([
      'GET /api/v1/auth/sessions',
      'DELETE /api/v1/auth/sessions/s1',
      'DELETE /api/v1/auth/sessions',
    ])
  })
})

describe('historyQueryString', () => {
  it('leaves out empty filters', () => {
    expect(historyQueryString({})).toBe('')
    expect(historyQueryString({ status: 'GIVEN', from: '', page: 2 })).toBe('?status=GIVEN&page=2')
    expect(historyQueryString({ sort: 'total', dir: 'desc' })).toBe('?sort=total&dir=desc')
    expect(historyQueryString({ catalogue_item_id: 'i1', page_size: 100 })).toBe('?catalogue_item_id=i1&page_size=100')
  })
})

describe('attachmentName', () => {
  it('reads the name however Go writes it', () => {
    // mime.FormatMediaType leaves a plain name bare, quotes one with spaces and encodes one beyond ASCII.
    expect(attachmentName('attachment; filename=assignment-form-SIM-000001-2026-10-10.pdf')).toBe('assignment-form-SIM-000001-2026-10-10.pdf')
    expect(attachmentName('attachment; filename="audit log.csv"')).toBe('audit log.csv')
    expect(attachmentName('attachment; filename="say \\"hi\\".pdf"')).toBe('say "hi".pdf')
    expect(attachmentName("attachment; filename*=utf-8''Kazlauskien%C4%97.pdf")).toBe('Kazlauskienė.pdf')
    expect(attachmentName('attachment')).toBe('download')
    expect(attachmentName(null)).toBe('download')
  })
})
