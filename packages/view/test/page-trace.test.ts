import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, rmSync } from 'node:fs'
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
