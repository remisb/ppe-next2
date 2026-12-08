import { createHmac } from 'node:crypto'

import { type Page, expect, test } from '@playwright/test'

import { type ShellText, dictionaries } from '../packages/app-shell/src/text.ts'

/**
 * The second factor in the e2e run (A12-5b): whoever's roles need one (the
 * Administrator, a Personnel Documents clerk) sets up an authenticator app at
 * their first sign-in, and later sign-ins give its code, computed here as the
 * phone's app would (RFC 6238). The run is serial and starts on an empty
 * database, so the authenticators live in this module for the run.
 */
interface Authenticator {
  secret: Buffer
  /** The last 30-second step a code was given for: each is taken once. */
  last: number
  recovery: string[]
}

const authenticators = new Map<string, Authenticator>()

/** Options of a sign-in: text is the sign-in screen's words in its language (English unless given, as the guide's are not). */
interface SignInOptions {
  wrongCodeFirst?: boolean
  recoveryCode?: boolean
  text?: ShellText
}

function base32(text: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0
  let value = 0
  const out: number[] = []
  for (const ch of text.replace(/[\s=]/g, '').toUpperCase()) {
    value = (value << 5) | alphabet.indexOf(ch)
    bits += 5
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff)
      bits -= 8
    }
  }
  return Buffer.from(out)
}

/** The six-digit code for secret at a 30-second step (RFC 4226's HOTP). */
export function totp(secret: Buffer, step: number): string {
  const msg = Buffer.alloc(8)
  msg.writeBigUInt64BE(BigInt(step))
  const sum = createHmac('sha1', secret).update(msg).digest()
  const off = sum[sum.length - 1]! & 0x0f
  return String((sum.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

/**
 * A code not given before: for now, or the next step, which the server takes as
 * one step of drift; when both are used, it waits for the next step, the test's
 * time limit raised by as long (several sign-ins in one half-minute).
 */
async function nextCode(a: Authenticator): Promise<string> {
  let waited = false
  for (;;) {
    const now = Math.floor(Date.now() / 30_000)
    const step = Math.max(now, a.last + 1)
    if (step <= now + 1) {
      a.last = step
      return totp(a.secret, step)
    }
    // A limit of 0 is none: it stays so.
    if (!waited && test.info().timeout > 0) {
      waited = true
      test.info().setTimeout(test.info().timeout + 30_000)
    }
    await new Promise((r) => setTimeout(r, 1000))
  }
}

/**
 * Clicks Sign in (email and password filled) and, when the login answers that
 * the sign-in waits for its second factor, gives it as a person would: sets up
 * the authenticator app the first time, the code from it later (or, with
 * recoveryCode, one of the recovery codes). With wrongCodeFirst a wrong code is
 * tried first, and must be refused.
 */
export async function signInWith(page: Page, email: string, opts: SignInOptions = {}) {
  const t = opts.text ?? dictionaries.en
  const login = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/login') && r.request().method() === 'POST')
  await page.getByRole('button', { name: t.signIn }).click()
  const body = (await (await login).json().catch(() => ({}))) as { next?: string }
  if (body.next === 'enroll_totp') await enroll(page, email, t, opts)
  else if (body.next === 'totp' && opts.recoveryCode) await useRecoveryCode(page, email, t)
  else if (body.next === 'totp') await giveCode(page, email, t)
}

async function enroll(page: Page, email: string, t: ShellText, opts: SignInOptions) {
  await expect(page.getByRole('heading', { name: t.enrollTitle })).toBeVisible()
  // The QR code is the server's SVG as an image: it loads, Caddy's CSP included.
  const qr = page.getByRole('img', { name: t.qrAlt })
  await expect(qr).toBeVisible()
  await expect.poll(() => qr.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeGreaterThan(0)
  const key = ((await page.locator('code').first().textContent()) ?? '').replaceAll(' ', '')
  const a: Authenticator = { secret: base32(key), last: 0, recovery: [] }
  const code = page.getByLabel(t.code)
  if (opts.wrongCodeFirst) {
    await code.fill(totp(a.secret, Math.floor(Date.now() / 30_000) + 5))
    await page.getByRole('button', { name: t.continue }).click()
    await expect(page.getByText(t.wrongCode)).toBeVisible()
  }
  await code.fill(await nextCode(a))
  await page.getByRole('button', { name: t.continue }).click()
  const codes = page.getByRole('list', { name: t.codesTitle }).getByRole('listitem')
  await expect(codes).toHaveCount(10)
  a.recovery = await codes.allTextContents()
  authenticators.set(email.toLowerCase(), a)
  await page.getByRole('button', { name: t.savedThem }).click()
}

async function giveCode(page: Page, email: string, t: ShellText) {
  const a = authenticators.get(email.toLowerCase())
  if (!a) throw new Error(`${email} has an authenticator app this run did not set up`)
  await expect(page.getByRole('heading', { name: t.codeTitle })).toBeVisible()
  await page.getByLabel(t.code).fill(await nextCode(a))
  await page.getByRole('button', { name: t.continue }).click()
}

/** Signs in with one of email's recovery codes in place of the authenticator code (the sign-in waiting for it). */
async function useRecoveryCode(page: Page, email: string, t: ShellText) {
  const a = authenticators.get(email.toLowerCase())
  const code = a?.recovery.shift()
  if (!code) throw new Error(`${email} has no recovery code left in this run`)
  await expect(page.getByRole('heading', { name: t.codeTitle })).toBeVisible()
  await page.getByRole('button', { name: t.useRecoveryCode }).click()
  await page.getByLabel(t.recoveryCode).fill(code)
  await page.getByRole('button', { name: t.continue }).click()
}
