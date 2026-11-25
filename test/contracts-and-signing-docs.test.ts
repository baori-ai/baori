import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')

/** The section of a Markdown file from a heading to the next heading of the same level. */
const section = (text: string, heading: string): string => {
  const start = text.indexOf(heading)
  assert.ok(start >= 0, `no section ${heading}`)
  const level = /^#+/.exec(heading)?.[0] ?? '##'
  const next = text.indexOf(`\n${level} `, start + heading.length)
  return next < 0 ? text.slice(start) : text.slice(start, next)
}

const RULINGS = [
  'D-01M89J1Y9J27K3QZC7N2CGHR8Q',
  'D-01M89J861PAZ1V9QCG8SNQM5HV',
  'D-01M89JXZ00WMMNBHZ20TN6MSXR',
  'D-01M89JY069RPR1DRYWR85G1Q0J',
  'D-01M89JY16R6GZMYFFN9W3E393P',
  'D-01M89JY2A2M5WJFF04HEAKB6MZ',
  'D-01M89JY3AJDRN0AMY3X2ZJEMT0',
  'D-01M89JY4AS1CKV7MSNBN77CX0N',
  'D-01M89JY5BG3NZKNYCQV51887KB',
  'D-01M89JY6C9F3DV5Y9YWM1HNM5A',
  'D-01M89JY7CZD7GT6GNJH706B40E',
  'D-01M89KW8Y9GSV0KKKTFNQQQM5B',
  'D-01M89M0EXX9QD9BS560ADA1P2X',
]

// @obligation AC-67
void test('AC-67: docs record the rulings', () => {
  const decisions = section(
    read('docs/decisions-during-build.md'),
    '## 2026-11-25: contracts and signing',
  )
  for (const id of RULINGS)
    assert.ok(decisions.includes(id), `decisions-during-build.md lacks ${id}`)
  for (const said of [
    'Question 4',
    'Question 5',
    'https://learn.microsoft.com/en-us/windows/apps/develop/security/windows-hello',
    'https://learn.microsoft.com/en-us/uwp/api/windows.security.credentials.keycredentialmanager.openasync',
    "It affects only Egret's own test server",
    'the runtime and Egret switch together',
    'The Go type generator',
    '`mark`',
    'The publish set',
    '`oras`',
  ]) {
    assert.ok(decisions.includes(said), `decisions-during-build.md does not say ${said}`)
  }
  const design = read('docs/design/ai-first.md')
  for (const item of ['### I1.', '### I2.', '### I3.', '### I4.']) {
    assert.match(
      section(design, item),
      /- \*\*Today:\*\* Built 25 November 2026 \(change 01M89HTRXP29V1Q0SWGP814FR5\)/,
      `${item} Today line`,
    )
  }
  const questions = section(design, '## 6. Open questions')
  assert.match(questions, /4\. \*\*Launch-path schemas \(I1\)\. Closed 25 November 2026/)
  assert.match(questions, /5\. \*\*Baori state \(I1, I2\)\. Closed 25 November 2026/)
  const progress = read('docs/progress.md')
  for (const id of ['I1', 'I2', 'I3', 'I4']) {
    assert.match(
      progress,
      new RegExp(`^\\| ${id} +\\|[^\\n]*\\| Built +\\|[^\\n]*Built 25 November 2026`, 'm'),
    )
  }
  assert.match(progress, /^\| \(E\) +\| The public npm release pipeline +\| Built /m)
  const pending = section(progress, '### Pending a person after I1 to I4')
  for (const said of [
    'S6',
    '`contract-v1.0.0`',
    'npm trusted publisher',
    '`npm-publish`',
    'trusted-root refresh key',
    'refusals counted by reason',
  ]) {
    assert.ok(pending.includes(said), `progress.md does not list ${said} as pending a person`)
  }
  assert.match(
    read('docs/site-map/journeys/console-sign-in-from-egret.md'),
    /jws-refused[^\n]*fresh sign-in/,
  )
  assert.match(read('docs/site-map/journeys/step-up.md'), /document-replay/)
  assert.match(read('docs/site-map/journeys/connector-enrolment.md'), /DSSE/)
})
