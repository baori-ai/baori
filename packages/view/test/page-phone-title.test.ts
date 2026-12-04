import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { refundEvents } from './events-support.js'
import { heldRow, pendingRow } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

void test('AC-27 FR-26: at 390 px the Living view title bar hides its counters and keeps Explain, Technical and Play on one row', async () => {
  const { page, done } = await openShell(browser, {
    width: 390,
    hash: '#living-view',
    guard: { runs: [heldRow], approvals: [pendingRow], events: refundEvents() },
  })
  try {
    const header = page.locator('[data-header="yes"]')
    const play = header.getByRole('button', { name: 'Play', exact: true })
    await play.waitFor()
    assert.equal(await header.locator('[data-counter="steps"]').isVisible(), false)
    assert.equal(await header.locator('[data-clock="run"]').isVisible(), false)
    const boxes = await Promise.all(
      [
        header.getByRole('button', { name: 'Explain' }),
        header.getByRole('button', { name: 'Technical' }),
        play,
      ].map((button) => button.boundingBox()),
    )
    const middles = boxes.map((box) => {
      assert.ok(box !== null)
      return box.y + box.height / 2
    })
    for (const middle of middles) assert.ok(Math.abs(middle - (middles[0] ?? 0)) <= 1, 'one row')
    const [agent, run] = await Promise.all([
      header.getByLabel('Agent').boundingBox(),
      header.getByLabel('Run', { exact: true }).boundingBox(),
    ])
    assert.ok(agent !== null && run !== null)
    assert.equal(agent.y, run.y, 'the agent and run choices share one row')
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
      true,
    )
  } finally {
    await done()
  }
})
