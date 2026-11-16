import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { existsSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { opened, settleTraces, TRACES } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const ignored = (path: string): boolean =>
  spawnSync('git', ['check-ignore', '-q', path], { cwd: import.meta.dirname }).status === 0

void test('AC-28: a failed page test keeps its Playwright trace in a git-ignored folder', async () => {
  const open = await opened(browser)
  await open.done()
  const [kept, ...more] = settleTraces('a forced failure', false)
  assert.equal(more.length, 0)
  assert.ok(kept !== undefined && existsSync(kept), 'no trace was kept')
  assert.ok(kept.startsWith(TRACES))
  assert.ok(ignored(kept), `${kept} is not git-ignored`)
  rmSync(kept)
})

void test('AC-28: a passed page test keeps no trace', async () => {
  const open = await opened(browser)
  await open.done()
  assert.deepEqual(settleTraces('a pass', true), [])
})

/** A page test that really fails, run on its own, through the shared opener in page-support.ts. */
const forcedFailure = (name: string): string => `
import { after, before, test } from 'node:test'
import { opened } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, 'page-support.ts')).href)}
import { openBrowser } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, 'walk-support.ts')).href)}
let browser
before(async () => { browser = await openBrowser() })
after(async () => { await browser.close() })
void test(${JSON.stringify(name)}, async () => {
  const open = await opened(browser)
  try {
    await open.page.getByRole('button', { name: 'A button the page never has' }).click({ timeout: 300 })
  } finally {
    await open.done()
  }
})
`

/** The environment without the marks of this test run, so the child runs its own test file and writes no coverage into it. */
const outsideThisRun = (): NodeJS.ProcessEnv =>
  Object.fromEntries(
    Object.entries(process.env).filter(
      ([key]) => !['NODE_TEST_CONTEXT', 'NODE_OPTIONS', 'NODE_V8_COVERAGE'].includes(key),
    ),
  )

const tracesNamed = (prefix: string): readonly string[] =>
  existsSync(TRACES) ? readdirSync(TRACES).filter((file) => file.startsWith(prefix)) : []

void test('AC-28: one forced failure in a real page test keeps its trace through page-support.ts', () => {
  const name = `forced failure ${randomUUID().slice(0, 8)}`
  const prefix = name.replace(/[^\w-]+/gu, '-')
  const scratch = mkdtempSync(join(tmpdir(), 'baori-forced-'))
  const file = join(scratch, 'forced.test.mts')
  writeFileSync(file, forcedFailure(name))
  try {
    const run = spawnSync('npx', ['tsx', '--test', file], {
      cwd: join(import.meta.dirname, '..'),
      encoding: 'utf8',
      env: outsideThisRun(),
    })
    assert.equal(run.status, 1, run.stdout + run.stderr)
    const kept = tracesNamed(prefix)
    assert.equal(kept.length, 1, `traces: ${kept.join(', ')}`)
    assert.ok(ignored(join(TRACES, kept[0] ?? '')))
    for (const trace of kept) rmSync(join(TRACES, trace))
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
})
