import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { startFakeGuard } from './fake-guard.js'
import { heldRow, plan } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

void test('AC-38: the run page link of a card opens the run it names, not the live one', async () => {
  const guard = await startFakeGuard({ plan, mode: 'fakes', runs: [heldRow, finishedRow] })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(10_000)
  try {
    await page.goto(`${guard.url}?run=run_done`)
    await page.waitForFunction(
      () =>
        document.querySelector<HTMLSelectElement>(
          '[data-picker="yes"] select:has(option[data-run])',
        )?.value === 'run_done',
    )
    assert.notEqual(
      await page.locator('[data-picker="yes"]').getByLabel('Run', { exact: true }).inputValue(),
      'run_fake',
    )
  } finally {
    await page.close()
    await guard.close()
  }
})
