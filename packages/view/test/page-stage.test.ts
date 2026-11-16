import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { holdOpen } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

void test('FR-44: after a drag released outside the stage the first Enter on a step opens it', async () => {
  const { page, done } = await holdOpen(browser)
  try {
    const box = await page.getByRole('region', { name: 'Diagram', exact: true }).boundingBox()
    assert.ok(box !== null)
    const y = box.y + box.height - 10
    await page.mouse.move(box.x + box.width / 2, y)
    await page.mouse.down()
    await page.mouse.move(box.x + box.width / 2 - 50, y, { steps: 4 })
    await page.mouse.move(box.x - 30, y, { steps: 4 })
    await page.mouse.up()
    await page.locator('[data-step="unlessFraudOk"]').focus()
    await page.keyboard.press('Enter')
    await page.waitForFunction(
      () => document.querySelector('.panel-title')?.textContent.startsWith('Stop unless'),
      undefined,
      { timeout: 3000 },
    )
  } finally {
    await done()
  }
})
