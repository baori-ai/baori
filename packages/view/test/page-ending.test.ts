import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { eventsOf, refundEvents } from './events-support.js'
import { clocked, heldRow, plan } from './page-support.js'
import { captionIs, playStory } from './story-page-support.js'
import { emulateMotion } from './console-support.js'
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
type Events = ReturnType<typeof refundEvents>

const replayTo = async (
  page: Page,
  events: Events,
  { kind, reduced = false }: { readonly kind: string; readonly reduced?: boolean },
) => {
  const story = buildStory(plan, events, { pace: PACES.normal, reduced })
  const beat = story.beats.find((each) => each.kind === kind)
  assert.ok(beat !== undefined, kind)
  await page.locator('[data-run="run_done"]').click()
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  await page.clock.runFor(beat.start + beat.travel + 500)
  await captionIs(page, beat.caption)
}

const openReplay = (events: Events = refundEvents()): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events })

void test('AC-4: the stage says the story speed and the real time, and the ticket gathers stamps', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, refundEvents(), { kind: 'step' })
    assert.equal(
      await page.locator('[data-speed]').textContent(),
      'Played at story speed · the real run took 63 seconds',
    )
    assert.equal(
      await page.locator('[data-ticket-name]').textContent(),
      'Ticket 4812 · Refund for order 1042',
    )
    assert.equal(await page.locator('[data-ticket-stamp="refund"]').count(), 1)
  } finally {
    await done()
  }
})

void test('AC-5: at a completed finish the well fills and the receipt rises beside it', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, refundEvents(), { kind: 'finish' })
    assert.equal(
      await page.getByRole('region', { name: 'Receipt' }).getByRole('heading').textContent(),
      'Refunded 120 EUR',
    )
    const rows = (await page.getByRole('region', { name: 'Receipt' }).textContent()) ?? ''
    assert.ok(rows.includes('0.0035 EUR of a 0.05 EUR budget'), rows)
    assert.equal(await page.locator('[data-step="output"]').getAttribute('data-well'), 'filled')
    const fill = await page
      .locator('[data-well-water]')
      .evaluate((water) => getComputedStyle(water).transitionDuration)
    assert.equal(fill, '2.4s')
  } finally {
    await done()
  }
})

void test('AC-6: a run that stopped leaves the well empty, says Stopped and changed nothing', async () => {
  const expired = eventsOf('events-expired.jsonl')
  const { page, done } = await openReplay(expired)
  try {
    await replayTo(page, expired, { kind: 'finish' })
    assert.equal(await page.locator('[data-step="output"]').getAttribute('data-well'), 'stopped')
    assert.match((await page.locator('[data-step="output"]').textContent()) ?? '', /Stopped/)
    assert.equal(
      await page.getByRole('region', { name: 'Receipt' }).getByRole('heading').textContent(),
      'Nothing changed',
    )
  } finally {
    await done()
  }
})

void test('AC-7: under reduced motion the well is full at once and the receipt does not move', async () => {
  const { page, done } = await openReplay()
  try {
    await emulateMotion(page, 'reduce')
    await replayTo(page, refundEvents(), { kind: 'finish', reduced: true })
    const fill = await page
      .locator('[data-well-water]')
      .evaluate((water) => getComputedStyle(water).transitionDuration)
    assert.equal(fill, '0s')
    const rise = await page
      .locator('[data-receipt-card]')
      .evaluate((card) => getComputedStyle(card).animationName)
    assert.equal(rise, 'stage-fade')
  } finally {
    await done()
  }
})
