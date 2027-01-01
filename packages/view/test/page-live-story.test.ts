import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { replayOffered } from '../src/state/replay.js'
import { emptyRun, type RunStatus } from '../src/state/run-state.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { requireFreshBundle } from './bundle-support.js'
import { made } from './events-support.js'
import {
  answerPosts,
  clocked,
  heldRow,
  pendingRow,
  plan,
  started,
  pickRun,
  runInState,
} from './page-support.js'
import {
  answered,
  endedStory,
  held,
  replayButton,
  replaysByClick,
  replaysByKey,
  toTheCard,
} from './story/replay-support.js'
import { captionIs, playButton } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const openHeld = (mode: string, events = held): ReturnType<typeof clocked> =>
  clocked(browser, { mode, runs: [heldRow], approvals: [pendingRow], events })

/** The held run's events may land after a stretch of story time, so the clock moves until the card holds. */
const toTheHold = async (page: Page): Promise<void> => {
  await pickRun(page, 'run_fake')
  await toTheCard(page)
}

void test('AC-5: a live story on fakes holds the card on the stage until the real answer', async () => {
  const { page, done } = await openHeld('fakes')
  try {
    await toTheHold(page)
    await page.clock.runFor(60_000)
    assert.equal(
      await page
        .locator('[data-stage-card]')
        .getByRole('button', { name: 'Approve', exact: true })
        .count(),
      1,
    )
    assert.equal(
      await page
        .locator('[data-stage-card]')
        .getByRole('button', { name: 'Decline', exact: true })
        .count(),
      1,
    )
    assert.equal(await page.getByRole('complementary', { name: 'Step detail' }).count(), 0)
    assert.equal(await page.locator('[data-step="wait"]').getAttribute('data-status'), 'idle')
  } finally {
    await done()
  }
})

void test('AC-6: answering on the stage card sends one answer, and the story plays on to its finish', async () => {
  const { page, guard, done } = await openHeld('fakes')
  try {
    await toTheHold(page)
    await page
      .locator('[data-stage-card]')
      .getByRole('button', { name: 'Approve', exact: true })
      .click()
    await page.clock.runFor(1000)
    assert.equal(answerPosts(guard), 1)
    for (const event of answered) guard.push(event)
    const story = buildStory(plan, [...held, ...answered], {
      pace: PACES.normal,
      reduced: false,
      real: true,
    })
    await page.clock.runFor(60_000)
    await captionIs(page, story.beats.at(-1)?.caption ?? '')
  } finally {
    await done()
  }
})

void test('AC-7: a live run off fakes opens the side panel on the hold and tells no story', async () => {
  const { page, done } = await openHeld('live')
  try {
    await pickRun(page, 'run_fake')
    await page
      .getByRole('complementary', { name: 'Step detail' })
      .locator('[data-card="approval"]')
      .waitFor()
    assert.doesNotMatch(
      (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ??
        '',
      /is-journey/,
    )
    assert.equal(await page.locator('[data-stage-card]').count(), 0)
  } finally {
    await done()
  }
})

// @obligation AC-1303
void test('AC-1303: a live story that has ended opens its replay when it is picked again, no reload', async (context) => {
  await context.test('AC-43: with the mouse', () => replaysByClick(browser))
  await context.test('AC-44: with Tab and Enter', () => replaysByKey(browser, 'Enter'))
  await context.test('AC-44: with Tab and Space', () => replaysByKey(browser, 'Space'))
})

void test('AC-50: the proof of the replay uses real clicks and keys, and no choice or event of its own', () => {
  const here = readFileSync(import.meta.filename, 'utf8')
  const at = here.indexOf("void test('AC-1303: a live story that has ended")
  const proof = here.slice(at, here.indexOf('\n})\n', at))
  assert.match(proof, /replaysByClick[\s\S]*replaysByKey/u)
  const shared = readFileSync(join(import.meta.dirname, 'story/replay-support.ts'), 'utf8')
  for (const source of [proof, shared])
    assert.doesNotMatch(
      source,
      /selectOption|pickRun|dispatchEvent|new \w*Event\(|evaluate\([^)]*click/u,
    )
})

const ends = [
  ['completed', made(3, { type: 'RUN_FINISHED', outcome: 'completed', durationMs: 3 })],
  ['stopped', made(3, { type: 'RUN_FINISHED', outcome: 'stopped', durationMs: 3 })],
  ['failed', made(3, { type: 'RUN_ERROR', message: 'the step failed' })],
] as const

for (const [state, last] of ends) {
  void test(`AC-46: Replay shows once a run is ${state}`, async () => {
    const { page, guard, done } = await openHeld('live', [started()])
    try {
      await runInState(page, 'waiting')
      assert.equal(await replayButton(page).count(), 0, 'not while it goes on')
      guard.push(last)
      await replayButton(page).waitFor()
    } finally {
      await done()
    }
  })
}

void test('AC-46: no run, a run that goes on, waits its turn or is held, a replay and a story file offer no Replay', () => {
  const ended: ViewState = {
    ...emptyView,
    runId: 'run_fake',
    run: { ...emptyRun, status: 'completed' },
  }
  const { runId, ...none } = ended
  const of = (status: RunStatus): ViewState => ({ ...ended, run: { ...emptyRun, status } })
  assert.equal(runId, 'run_fake')
  assert.deepEqual([ended, of('failed'), of('stopped')].map(replayOffered), [true, true, true])
  const others = (['idle', 'running', 'waiting', 'parked', 'queued', 'held'] as const).map(of)
  for (const state of [none, ...others, { ...ended, replay: true }, { ...ended, mode: 'story' }])
    assert.equal(replayOffered(state), false, JSON.stringify(state))
})

for (const state of ['running', 'waiting']) {
  void test(`AC-47: a run that ended on screen opens as a replay while the list still says ${state}`, async () => {
    const { page, done } = await endedStory(browser, { ...heldRow, state })
    try {
      await runInState(page, state)
      await replayButton(page).click()
      await playButton(page).waitFor()
      assert.equal(await page.locator('[data-badge="replay"]').count(), 1)
    } finally {
      await done()
    }
  })
}

void test('AC-48: a guard that does not answer leaves the finished story, says why, and Replay can be pressed again', async () => {
  const { page, done } = await endedStory(browser)
  try {
    const read = '**/api/runs/run_fake'
    await page.route(read, (route) => route.abort())
    await replayButton(page).click()
    await page.getByText('The guard is not answering. Is baori dev still running?').waitFor()
    assert.equal(await page.locator('[data-card="credits"]').count(), 1)
    assert.equal(await page.locator('[data-badge="replay"]').count(), 0)
    assert.ok(await replayButton(page).evaluate((button) => button === document.activeElement))
    await page.unroute(read)
    await replayButton(page).click()
    await playButton(page).waitFor()
    assert.equal(await page.getByText('Is baori dev still running?').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-49: Watch again on the closing card of a live story plays its replay at once', async () => {
  const { page, done } = await endedStory(browser)
  try {
    await page.getByRole('button', { name: 'Watch again', exact: true }).click()
    await page.locator('[data-badge="replay"]').waitFor()
    await page.getByRole('button', { name: 'Pause story', exact: true }).waitFor()
    assert.equal(await playButton(page).count(), 0, 'it does not wait on its title')
    assert.ok(
      await page
        .locator('[data-run-choice="yes"]')
        .evaluate((one) => one === document.activeElement),
    )
  } finally {
    await done()
  }
})
