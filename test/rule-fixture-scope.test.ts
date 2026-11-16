import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'

import {
  baori,
  inTemp,
  judgedIn,
  put,
  rulesRoot,
  shortName,
} from './rule-support/rule-temp-project.js'

const rulesOnDisk = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    if (['__fixtures__', '.history', '.cache'].includes(entry.name)) return []
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return rulesOnDisk(path)
    return entry.name.endsWith('.mjs') ? [path] : []
  })

void test('AC-6: no rule script leaves out a __fixtures__ folder but a rule script own', () => {
  const own = /\\*\.paqad\\*\/scripts\\*\/rules\\*\/\.\*\\*\/__fixtures__/g
  const stated = [
    'baori/code-shape/004-code-under-app.mjs',
    'baori/code-shape/005-cross-module-import.mjs',
    'baori/code-shape/006-no-direct-fake-import.mjs',
    'baori/security-by-default/003-env-outside-config.mjs',
    'baori/testing/003-test-location.mjs',
  ]
  const loose = rulesOnDisk(rulesRoot)
    .filter((script) => !stated.includes(relative(rulesRoot, script)))
    .filter((script) => readFileSync(script, 'utf8').replace(own, '').includes('__fixtures__'))
  assert.deepEqual(loose.map(shortName), [])
})

const VIEW_FIXTURE = 'packages/view/src/__fixtures__/Bad.ts'
const SEEN_UNDER_FIXTURES: readonly (readonly [string, string])[] = [
  ['constitution/001-no-em-dash', `export const a = 1 ${String.fromCodePoint(0x2014)} 2\n`],
  ['typescript/003-node-prefix', "import fs from 'fs'\nexport const a = fs\n"],
  ['typescript/002-named-exports', 'export default 1\n'],
  ['code-shape/001-no-code-comments-ts', 'export const a = 1 // trailing\n'],
  [
    'security-by-default/001-no-provider-keys',
    `export const k = '${['AKIA', 'ABCDEFGHIJKLMNOP'].join('')}'\n`,
  ],
]

for (const [script, text] of SEEN_UNDER_FIXTURES) {
  void test(`AC-6: ${script} judges a file under packages/view/src/__fixtures__`, () => {
    inTemp((dir) => {
      put(dir, VIEW_FIXTURE, text)
      const findings = judgedIn(dir, baori(script), [VIEW_FIXTURE])
      assert.ok(
        findings.some((finding) => finding.file === VIEW_FIXTURE),
        JSON.stringify(findings),
      )
    })
  })
  void test(`AC-6: ${script} leaves out a rule script own fixture`, () => {
    inTemp((dir) => {
      const file = '.paqad/scripts/rules/demo/001-a/__fixtures__/fail/Bad.ts'
      put(dir, file, text)
      assert.deepEqual(judgedIn(dir, baori(script), [file]), [])
    })
  })
}

const NESTED_FIXTURE = 'nested/.paqad/scripts/rules/x/__fixtures__/Bad.ts'

for (const [script, text] of SEEN_UNDER_FIXTURES) {
  void test(`AC-6: ${script} judges a nested path shaped like a rule script fixture`, () => {
    inTemp((dir) => {
      put(dir, NESTED_FIXTURE, text)
      const findings = judgedIn(dir, baori(script), [NESTED_FIXTURE])
      assert.ok(
        findings.some((finding) => finding.file === NESTED_FIXTURE),
        JSON.stringify(findings),
      )
    })
  })
}

void test('AC-6: no rule script lets a nested path through as a rule script fixture', () => {
  const unanchored = /\(\^\|\\*\/\)\([^)]*__fixtures__/
  const loose = rulesOnDisk(rulesRoot).filter((script) =>
    unanchored.test(readFileSync(script, 'utf8')),
  )
  assert.deepEqual(loose.map(shortName), [])
})

const PLAYWRIGHT_SPEC = "import { test } from '@playwright/test'\ntest('a', async ({ page }) => {\n"
const PLAYWRIGHT_CALLS: readonly (readonly [string, string, string])[] = [
  ['testing/007-locator-actions', 'click', "'#a'"],
  ['testing/008-no-wait-for-selector', 'waitForSelector', "'#a'"],
  ['testing/009-locator-evaluate', '$eval', "'#a', (el) => el.id"],
]

for (const [script, method, args] of PLAYWRIGHT_CALLS) {
  const text = `${PLAYWRIGHT_SPEC}  await page.${method}(${args})\n})\n`
  void test(`AC-6: ${script} judges a Playwright spec under a project __fixtures__ folder`, () => {
    inTemp((dir) => {
      const file = 'packages/view/test/__fixtures__/bad.spec.ts'
      put(dir, file, text)
      const findings = judgedIn(dir, baori(script), [file])
      assert.ok(
        findings.some((finding) => finding.file === file),
        JSON.stringify(findings),
      )
    })
  })
  void test(`AC-6: ${script} leaves out a Playwright spec in a rule script own fixture`, () => {
    inTemp((dir) => {
      const file = '.paqad/scripts/rules/demo/001-a/__fixtures__/fail/bad.spec.ts'
      put(dir, file, text)
      assert.deepEqual(judgedIn(dir, baori(script), [file]), [])
    })
  })
}
