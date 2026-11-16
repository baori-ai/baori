import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { made, refundEvents, stepRef } from './events-support.js'
import { asked, clocked, heldRow, pendingRow, plan, started, startedRuns } from './page-support.js'
import {
  captionIs,
  captionOf,
  playStory,
  settled,
  statusIs,
  statusOf,
} from './story-page-support.js'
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

const replaying = async (page: Page): Promise<void> => {
  await page.locator('[data-run="run_done"]').click()
  await captionIs(page, TITLE)
  await playStory(page)
  await page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
}

const openReplay = (): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events: refundEvents() })

void test('AC-16: a finished run replays at story pace, a caption per beat, to the finish', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    let t = 0
    for (const beat of story.beats.slice(1)) {
      await page.clock.runFor(beat.start - t)
      t = beat.start
      await captionIs(page, beat.caption)
    }
    await page.clock.runFor(TOTAL - t)
    await statusIs(page, 'refundIssued', 'done')
    assert.equal(await captionOf(page), FINISH)
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-23: during a replay one polite caption region speaks, and the run state stays quiet', async () => {
  const { page, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(story.beats[2]?.start ?? 0)
    await captionIs(page, captions[2] ?? '')
    assert.equal(await page.locator('p[data-caption]').count(), 1)
    assert.equal(await page.locator('p[data-caption]').getAttribute('aria-live'), 'polite')
    assert.equal(await page.locator('[data-live]').textContent(), '')
  } finally {
    await done()
  }
})

void test('AC-17: a plans refresh after the finish neither restarts the story nor dispatches again', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
    const streams = guard.streams.length
    guard.set({ runs: [{ ...finishedRow, durationMs: 11 }] })
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), FINISH)
    assert.equal(guard.streams.length, streams)
  } finally {
    await done()
  }
})

void test('AC-18: choosing a live run mid-replay clears the caption and stops every old timer', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(story.beats[3]?.start ?? 0)
    guard.script([started(), asked(2)], {
      runs: [finishedRow, heldRow],
      approvals: [pendingRow],
    })
    await page.clock.runFor(2000)
    await page.locator('[data-run="run_fake"]').waitFor()
    await page.locator('[data-run="run_fake"]').click()
    await captionIs(page, '')
    await page.locator('[data-card="approval"]').waitFor()
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), '')
    assert.equal(await statusOf(page, 'type'), 'idle')
  } finally {
    await done()
  }
})

void test('AC-18: choosing another finished run mid-replay leaves no timer or caption of the first', async () => {
  const other = { ...finishedRow, id: 'run_other' }
  const { page, guard, done } = await clocked(browser, {
    runs: [finishedRow, other],
    events: refundEvents(),
  })
  try {
    await replaying(page)
    await page.clock.runFor(story.beats[5]?.start ?? 0)
    await captionIs(page, captions[5] ?? '')
    const streams = guard.streams.length
    await page.locator('[data-run="run_other"]').click()
    await captionIs(page, TITLE)
    assert.equal(guard.streams.length, streams + 1)
    await playStory(page)
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    let t = 0
    for (const beat of story.beats.slice(1, 7)) {
      await page.clock.runFor(beat.start - t - 1)
      await settled(page)
      assert.equal(await captionOf(page), captions[story.beats.indexOf(beat) - 1])
      await page.clock.runFor(1)
      t = beat.start
      await captionIs(page, beat.caption)
    }
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
    assert.equal(guard.streams.length, streams + 1)
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-19: choosing the same run again restarts the story at its start with one clock', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(story.beats[5]?.start ?? 0)
    await captionIs(page, captions[5] ?? '')
    const streams = guard.streams.length
    await page.locator('[data-run="run_done"]').click()
    await captionIs(page, TITLE)
    assert.equal(guard.streams.length, streams + 1)
    await page.clock.runFor(1000)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
  } finally {
    await done()
  }
})

void test('AC-20: Space pauses the story and Space again plays it on from the same beat', async () => {
  const { page, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(story.beats[2]?.start ?? 0)
    await captionIs(page, captions[2] ?? '')
    await page.keyboard.press('Space')
    const status = await statusOf(page, 'lookups')
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), captions[2])
    assert.equal(await statusOf(page, 'lookups'), status)
    await page.keyboard.press('Space')
    await page.clock.runFor((story.beats[3]?.start ?? 0) - (story.beats[2]?.start ?? 0))
    await captionIs(page, captions[3] ?? '')
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
  } finally {
    await done()
  }
})

void test('AC-20: Space on a replay that has ended is not taken by the story, so it plays as before', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    await page.clock.runFor(TOTAL)
    await captionIs(page, FINISH)
    await settled(page)
    assert.equal(startedRuns(guard), 0)
    await Promise.all([
      page.waitForResponse(
        (response) =>
          response.request().method() === 'POST' &&
          new URL(response.url()).pathname === '/api/runs',
      ),
      page.keyboard.press('Space'),
    ])
    assert.equal(startedRuns(guard), 1)
  } finally {
    await done()
  }
})

void test('AC-21: Space in a text field types, Space on a button only presses it, and a live run ignores it', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replaying(page)
    await page.evaluate(() => {
      const field = document.createElement('input')
      field.setAttribute('aria-label', 'Typed')
      const button = document.createElement('button')
      button.textContent = 'Pressed'
      button.addEventListener('click', () => {
        button.dataset.pressed = 'yes'
      })
      document.body.append(field, button)
    })
    await page.getByRole('textbox', { name: 'Typed' }).focus()
    await page.keyboard.press('Space')
    assert.equal(await page.getByRole('textbox', { name: 'Typed' }).inputValue(), ' ')
    await page.getByRole('button', { name: 'Pressed' }).focus()
    await page.keyboard.press('Space')
    assert.equal(
      await page.getByRole('button', { name: 'Pressed' }).getAttribute('data-pressed'),
      'yes',
    )
    await page.clock.runFor(story.beats[1]?.start ?? 0)
    await captionIs(page, captions[1] ?? '')
    guard.script([started(), asked(2)], { runs: [heldRow], approvals: [pendingRow] })
    await page.clock.runFor(2000)
    await page.locator('[data-run="run_fake"]').click()
    await page.locator('[data-card="approval"]').waitFor()
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    await page.keyboard.press('Space')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-22: a live run from Play lands each event as it arrives, with an empty caption of no height', async () => {
  const { page, guard, done } = await clocked(browser, { events: [started()] })
  try {
    await page.getByRole('button', { name: 'Play', exact: true }).click()
    guard.push(made(2, { type: 'STEP_STARTED', stepName: 'type', step: stepRef('type', 'ai') }))
    await statusIs(page, 'type', 'running')
    assert.equal(await captionOf(page), '')
    const height = await page.evaluate(
      () => document.querySelector('[data-caption]')?.getBoundingClientRect().height,
    )
    assert.equal(height, 0)
  } finally {
    await done()
  }
})

void test('AC-24: a replay whose events are empty or fail to load starts no clock and keeps the caption empty', async () => {
  const { page, guard, done } = await clocked(browser, { runs: [finishedRow], events: [] })
  try {
    await Promise.all([
      page.waitForResponse((response) => response.url().includes('/events')),
      page.locator('[data-run="run_done"]').click(),
    ])
    await page.clock.runFor(TOTAL)
    assert.equal(await captionOf(page), '')
    guard.drop()
    await page.waitForFunction(() =>
      document.querySelector('.main')?.textContent.includes('could not be read'),
    )
    assert.equal(await captionOf(page), '')
    assert.equal(await statusOf(page, 'type'), 'idle')
  } finally {
    await done()
  }
})
