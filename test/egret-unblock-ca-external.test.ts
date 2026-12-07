// @obligation AC-80
// The second certificate authority item of the Egret unblock change: the server docs line and the progress entry that marks Egret 14.5 External.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const CHANGE = '01M985KK65DZ04KQKHY6E2M1X5'

const serverDoc = (): string => read('docs/drivers/server.md')

/** The progress section whose heading names this change. */
function progressSection(): string {
  const parts = read('docs/progress.md').split('\n### ')
  const found = parts.find((one) => (one.split('\n')[0] ?? '').includes(CHANGE))
  assert.ok(found !== undefined, 'no progress section for this change')
  return found
}

void test('AC-80: server docs say the TLS front takes a certificate from any CA by configuration', () => {
  const text = serverDoc()
  assert.match(
    text,
    /The TLS front \(nginx or the cloud front door\) can carry a certificate from any certificate authority, Google Trust Services included, by configuration\./,
  )
})

void test('AC-80: server docs say issuing the certificate is Egret 14.5, not Baori', () => {
  const text = serverDoc()
  assert.match(text, /issuing the certificate is Egret's step 14\.5, not Baori's\./)
})

void test('AC-80: progress records Egret 14.5 as External: Egret', () => {
  const text = progressSection()
  assert.match(text, /\*\*Egret 14\.5 \(second certificate authority\):\*\* External: Egret\./)
})

void test('AC-80: progress gives the reason and builds no ACME code', () => {
  const text = progressSection()
  assert.match(text, /Egret 14\.5 is Egret's own certificate queue/)
  assert.match(text, /Baori builds no ACME code/)
})
