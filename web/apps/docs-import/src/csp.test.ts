import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import { describe, expect, it } from 'vitest'

// Import Documents is published (ADR 0006): on the apps origin the API sends its page
// and files their profile's policy (cmd/api/apps-origin.go's appsPolicies: the
// foundation's, with the theme script allowed by its hash, themeScript). Its
// inline scripts must be the staff app's, byte for byte, and hash to that.
// cmd/api's TestAppsPoliciesAllowTheTheme checks the same from Go.
const read = (path: string) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8')
const indexHtml = read('../index.html')
const staffIndexHtml = read('../../workwear/index.html')
const themeScript = /const themeScript = "([^"]+)"/.exec(read('../../../../cmd/api/apps-origin.go'))?.[1] ?? ''

const inlineScripts = (html: string) => [...html.matchAll(/<script(?![^>]*\bsrc=)[^>]*>([\s\S]*?)<\/script>/g)].map((m) => m[1]!)
const hash = (s: string) => `'sha256-${createHash('sha256').update(s, 'utf8').digest('base64')}'`

describe('Content-Security-Policy', () => {
  it('carries <meta property="csp-nonce">, so ui-sdk adds its CSS as constructed sheets, not a blocked <style>', () => {
    expect(indexHtml).toMatch(/<meta property="csp-nonce" \/>/)
  })

  it("runs the staff app's inline scripts, byte for byte, allowed by the apps origin's hash", () => {
    expect(themeScript).not.toBe('')
    expect(inlineScripts(indexHtml)).toEqual(inlineScripts(staffIndexHtml))
    for (const s of inlineScripts(indexHtml)) expect(hash(s)).toBe(themeScript)
  })
})
