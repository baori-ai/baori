import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { startDev, stopLeftovers, type Dev } from '../../../test/cli-harness.js'
import { requireFreshBundle } from './bundle-support.js'
import { axeViolations, openBrowser, play } from './walk-support.js'

let browser: Browser
let dev: Dev
let page: Page

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
  dev = startDev({ detached: true })
  await dev.serving()
  page = await browser.newPage({ viewport: { width: 1920, height: 1080 } })
  await page.goto(dev.value(/View: (\S+)/))
  await page.locator('.diagram').waitFor()
})

after(async () => {
  await browser.close()
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('a live story on the real page holds at the approval on the stage, not in the panel', async () => {
  await play(page)
  await page.locator('.stage-card .approve:not([disabled])').waitFor()
  assert.match((await page.locator('.stage').getAttribute('class')) ?? '', /is-journey/)
  assert.equal(await page.locator('.panel').count(), 0)
  assert.match((await page.locator('[data-caption]').textContent()) ?? '', /must say yes/)
})

void test('the story hold passes axe in both themes, its faded steps inert', async () => {
  assert.ok((await page.locator('.spot-node.is-dim[inert]').count()) > 0)
  for (const colorScheme of ['dark', 'light'] as const) {
    await page.emulateMedia({ colorScheme })
    assert.deepEqual(await axeViolations(page), [], colorScheme)
  }
})

void test('approving on the stage card finishes the run, and the story ends on its receipt', async () => {
  await page.locator('.stage-card #answer-by').fill('sara')
  await page.locator('.stage-card .approve').click()
  await page.waitForFunction(
    () => (document.querySelector('[data-caption]')?.textContent ?? '').startsWith('Refunded'),
    undefined,
    { timeout: 30_000 },
  )
  assert.equal(await page.locator('.stage-card [data-card="approval"]').count(), 0)
  assert.equal(await page.locator('[data-card="receipt"]').count(), 1)
})
