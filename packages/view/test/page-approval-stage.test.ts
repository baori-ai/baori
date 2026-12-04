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

const replayTo = async (
  page: Page,
  events: ReturnType<typeof refundEvents>,
  { kind, reduced = false }: { readonly kind: string; readonly reduced?: boolean },
) => {
  const story = buildStory(plan, events, { pace: PACES.normal, reduced })
  const beat = story.beats.find((each) => each.kind === kind)
  assert.ok(beat !== undefined, kind)
  await page.locator('[data-run="run_done"]').click()
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  await page.clock.runFor(beat.start + beat.travel + 2000)
  await captionIs(page, beat.caption)
}

const openReplay = (events = refundEvents()): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events })

void test('AC-2: at the decision the card rises in the middle with the hold and the recorded answerer', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, refundEvents(), { kind: 'decision' })
    assert.equal(await page.locator('[data-scrim]').count(), 1)
    const card = (await page.locator('[data-stage-card] [data-card="replay"]').textContent()) ?? ''
    for (const word of ['A person decides', 'when order total is over 100', 'amount']) {
      assert.ok(card.includes(word), word)
    }
    const share = await page
      .locator('[data-hold-bar]')
      .evaluate((bar) => (bar as HTMLElement).style.transform)
    assert.match(share, /^scaleX\(0\.\d+\)$/)
    assert.match(
      (await page.locator('[data-hold]').textContent()) ?? '',
      /^Sara’s recorded answer plays in \d+ s\.$/,
    )
  } finally {
    await done()
  }
})

void test('AC-3: at the answer a stamp lands on the card, and a replay card has no buttons', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, refundEvents(), { kind: 'answer' })
    const stamp = (await page.locator('[data-stamp]').textContent()) ?? ''
    assert.ok(stamp.startsWith('Approved') && stamp.includes('Sara'), stamp)
    assert.equal(await page.locator('[data-stage-card]').getByRole('button').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-4: when nobody answers the stamp says so', async () => {
  const expired = eventsOf('events-expired.jsonl')
  const { page, done } = await openReplay(expired)
  try {
    await replayTo(page, expired, { kind: 'expired' })
    assert.equal(await page.locator('[data-stamp]').getAttribute('data-stamp'), 'No answer in time')
  } finally {
    await done()
  }
})

void test('AC-8: under reduced motion the card and the stamp fade in without moving', async () => {
  const { page, done } = await openReplay()
  try {
    await emulateMotion(page, 'reduce')
    await replayTo(page, refundEvents(), { kind: 'answer', reduced: true })
    for (const selector of ['[data-stage-card]', '[data-stamp]']) {
      const motion = await page.locator(selector).evaluate((element) => {
        const style = getComputedStyle(element)
        return [style.animationName, style.transitionDuration]
      })
      assert.deepEqual(motion, ['stage-fade', '0s'], selector)
    }
  } finally {
    await done()
  }
})
