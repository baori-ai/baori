import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { recorded } from './events-support.js'
import { clocked, heldRow } from './page-support.js'
import { withFallback } from './story/fallback-text-support.js'
import { onStage } from './story/step-box-support.js'
import { captionIs, onTitle } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

/** Longer than the six lines a step box of a story holds at most. */
const VERY_LONG =
  'Ask a colleague of the finance team to pay this refund by hand, write down who paid it and when, and tell the customer in the same mail how long the bank takes before the money is there'

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

void test('AC-128: a Fallback title too long for its step box is read in full in the step detail panel', async () => {
  const events = recorded('events-fallback.jsonl')
  const plan = withFallback(VERY_LONG)
  const { beats } = buildStory(plan, events, { pace: PACES.normal, reduced: false })
  const takesOver = beats.findIndex(({ caption }) => caption.includes('the fallback takes over'))
  assert.ok(takesOver > 0)
  const { page, done } = await clocked(browser, {
    mode: 'fakes',
    plan,
    runs: [finishedRow],
    events,
  })
  try {
    await page.setViewportSize({ width: 1440, height: 900 })
    await onTitle(page, 'run_done', beats[0]?.caption ?? '')
    await onStage(page)
    for (const beat of beats.slice(1, takesOver + 1)) {
      await page.keyboard.press('ArrowRight')
      await captionIs(page, beat.caption)
    }
    const text = page.locator('[data-step="refund"] [data-journey="fallback"]')
    assert.ok(
      await text.evaluate((shown) => shown.scrollHeight > shown.clientHeight),
      'the step box holds the start of it only',
    )
    await page.locator('[data-step="refund"]').click()
    const title = page
      .getByRole('complementary', { name: 'Step detail' })
      .getByText(VERY_LONG, { exact: true })
    assert.equal(await title.locator('..').innerText(), `Fallback\n${VERY_LONG}`)
    const { cut, hidden } = await title.evaluate((shown) => ({
      cut: shown.scrollHeight - shown.clientHeight,
      hidden: shown.scrollWidth - shown.clientWidth,
    }))
    assert.ok(cut <= 0 && hidden <= 0, `${String(cut)} by ${String(hidden)}`)
  } finally {
    await done()
  }
})
