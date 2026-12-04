import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { startDev, stopLeftovers, type Dev } from '../../../test/cli-harness.js'
import { requireFreshBundle, UNDER_LOAD_MS } from './bundle-support.js'
import { playSampled } from './story-page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser
let dev: Dev
let page: Page

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
  dev = startDev({ detached: true })
  await dev.serving()
  page = await browser.newPage({
    viewport: { width: 1920, height: 1080 },
    reducedMotion: 'reduce',
  })
  page.setDefaultTimeout(UNDER_LOAD_MS)
  await page.goto(dev.value(/View: (\S+)/))
  await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
})

after(async () => {
  await browser.close()
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('a live story on the real page holds at the approval on the stage, not in the panel', async () => {
  await playSampled(page)
  await page
    .locator('[data-stage-card]')
    .getByRole('button', { name: 'Approve', exact: true, disabled: false })
    .waitFor()
  assert.match(
    (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ?? '',
    /is-journey/,
  )
  assert.equal(await page.getByRole('complementary', { name: 'Step detail' }).count(), 0)
  assert.match((await page.locator('[data-caption]').textContent()) ?? '', /must say yes/)
})

/** settled waits for the spot transition a theme switch starts to end, so axe reads the final colours (AC-1403). */
const settled = async (): Promise<void> => {
  await page.evaluate(
    () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
  )
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every((one) => !(one instanceof CSSTransition) || one.playState === 'finished'),
  )
}

// @obligation AC-1403
void test('AC-1403: the story hold passes axe in both themes after the spot transition ends, its faded steps inert', async () => {
  assert.ok((await page.locator('[data-node][inert]').count()) > 0)
  for (const colorScheme of ['dark', 'light'] as const) {
    await page.emulateMedia({ colorScheme })
    await settled()
    assert.deepEqual(await axeViolations(page), [], colorScheme)
  }
})

void test('approving on the stage card finishes the run, and the story ends on its receipt', async () => {
  await page.locator('[data-stage-card]').getByLabel('Your name in approvers.json').fill('sara')
  await page
    .locator('[data-stage-card]')
    .getByRole('button', { name: 'Approve', exact: true })
    .click()
  await page.waitForFunction(
    () => (document.querySelector('[data-caption]')?.textContent ?? '').startsWith('Refunded'),
    undefined,
    { timeout: UNDER_LOAD_MS },
  )
  assert.equal(await page.locator('[data-stage-card] [data-card="approval"]').count(), 0)
  assert.equal(await page.locator('[data-card="receipt"]').count(), 1)
})
