import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, plan, startedRuns, pickRun } from './page-support.js'
import { blurFocus, captionIs, captionOf, settled } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })
const TOTAL = totalOf(story.beats)
const captions = story.beats.map(({ caption }) => caption)
const TITLE = captions[0] ?? ''
const FINISH = captions.at(-1) ?? ''
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openReplay = (): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events: refundEvents() })

const onThePicker = (page: Page): Promise<boolean> =>
  page.evaluate(() => document.activeElement?.getAttribute('data-run-choice') === 'yes')

/** Picks the run in the title bar, then leaves the picker, where no single key acts, for the stage. */
const fromThePicker = async (page: Page): Promise<void> => {
  await pickRun(page, 'run_done')
  await captionIs(page, TITLE)
  assert.equal(await onThePicker(page), true)
  await blurFocus(page)
}

void test('Space after picking the run pauses the story and the run is read only once', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await fromThePicker(page)
    await page.keyboard.press('Space')
    await page.clock.runFor(story.beats[2]?.start ?? 0)
    await captionIs(page, captions[2] ?? '')
    const streams = guard.streams.length
    await page.keyboard.press('Space')
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), captions[2])
    assert.equal(guard.streams.length, streams)
  } finally {
    await done()
  }
})

void test('Space after picking the run again plays the story on to its finish and starts no run', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await fromThePicker(page)
    await page.keyboard.press('Space')
    await page.keyboard.press('Space')
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    await page.keyboard.press('Space')
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-54: Space with focus on the title bar picker leaves the story on its title', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await pickRun(page, 'run_done')
    await captionIs(page, TITLE)
    assert.equal(await onThePicker(page), true)
    const streams = guard.streams.length
    await page.keyboard.press('Space')
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    assert.equal(guard.streams.length, streams)
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})
