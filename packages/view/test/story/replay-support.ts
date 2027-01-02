import assert from 'node:assert/strict'

import type { Browser, Locator, Page } from 'playwright'
import { expect } from 'playwright/test'

import type { Event } from '@baori/contract'

import { buildStory } from '../../src/state/story/story.js'
import { PACES } from '../../src/state/story/timing.js'
import { custom, made, stepRef } from '../events-support.js'
import {
  answerPosts,
  asked,
  clocked,
  heldRow,
  pendingRow,
  plan,
  started,
  type Opened,
} from '../page-support.js'
import { captionIs, playButton } from '../story-page-support.js'
import { clicks } from '../support/still-support.js'
import { HANG_LIMIT_MS, playsUntil, runsFor } from './clock-support.js'

const approval = stepRef('largeRefund', 'approval')

/** A run that stands at its approval. */
export const held: readonly Event[] = [
  started(),
  made(2, { type: 'STEP_STARTED', stepName: 'largeRefund', step: approval }),
  asked(3),
]

/** What the guard sends once that approval is answered: the run ends. */
export const answered: readonly Event[] = [
  custom(4, 'approval.answered', {
    approvalId: 'apr_1',
    decision: 'approved',
    by: 'local developer',
  }),
  made(5, { type: 'STEP_FINISHED', stepName: 'largeRefund', step: approval, status: 'done' }),
  made(6, { type: 'RUN_FINISHED', outcome: 'completed', durationMs: 3000 }),
]

const finishedRow = { ...heldRow, state: 'completed', pendingApprovals: 0 }

export const replayButton = (page: Page): Locator =>
  page.getByRole('button', { name: 'Replay', exact: true })

const approveOnStage = (page: Page): Locator =>
  page
    .locator('[data-stage-card]')
    .getByRole('button', { name: 'Approve', exact: true, disabled: false })

/** Moves the story on until the approval card holds the stage with its real buttons. */
export const toTheCard = (page: Page): Promise<void> =>
  playsUntil(page, approveOnStage(page), { never: 'the card never held on the stage', step: 500 })

/** Approves on the stage card with a real click, and waits until the guard has the one answer. */
export const approves = async ({ page, guard }: Opened): Promise<void> => {
  await clicks(page, approveOnStage(page))
  await page.clock.runFor(1000)
  await expect.poll(() => answerPosts(guard), { timeout: HANG_LIMIT_MS }).toBe(1)
}

/** Plays on to the credits, and past the next read of the run list. */
export const toTheCredits = async (page: Page): Promise<void> => {
  const credits = page.locator('[data-card="credits"]')
  await playsUntil(page, credits, { never: 'the credits never came', step: 500 })
  await runsFor(page, 3000)
}

const playsToItsEnd = async (open: Opened, listed: object): Promise<void> => {
  const { page, guard } = open
  await toTheCard(page)
  assert.equal(await replayButton(page).count(), 0, 'no Replay while the run waits')
  await approves(open)
  guard.set({ runs: [listed], approvals: [] })
  for (const event of answered) guard.push(event)
  await toTheCredits(page)
}

/**
 * Plays a live story on fakes to its credits: the page opens the waiting run by itself, and a real click answers it.
 * The run list may stay behind the story, as it does until its next read. A story that never gets there closes its
 * page, which keeps its trace.
 */
export const endedStory = async (
  browser: Browser,
  listed: object = finishedRow,
): Promise<Opened> => {
  const open: Opened = await clocked(browser, {
    mode: 'fakes',
    runs: [heldRow],
    approvals: [pendingRow],
    events: held,
  })
  await playsToItsEnd(open, listed).catch(async (error: unknown) => {
    await open.done()
    throw error
  })
  return open
}

const { beats } = buildStory(plan, [...held, ...answered], { pace: PACES.normal, reduced: false })

/** The replay waits on its title card, says it spends nothing and has its player, and the page never loaded again. */
const waitsOnTitle = async (page: Page): Promise<void> => {
  await playButton(page).waitFor()
  await captionIs(page, beats[0]?.caption ?? '')
  assert.equal(
    await page.locator('[data-badge="replay"]').textContent(),
    'Replay · no tokens spent',
  )
  await page.getByRole('region', { name: 'Story player' }).waitFor()
  assert.equal(await replayButton(page).count(), 0, 'a replay offers no Replay')
  assert.equal(await page.evaluate(() => 'sameLoad' in globalThis), true)
}

const marked = (page: Page): Promise<void> =>
  page.evaluate(() => {
    Reflect.set(globalThis, 'sameLoad', true)
  })

const playsFromTheFirstBeat = async (page: Page): Promise<void> => {
  await playButton(page).waitFor({ state: 'detached' })
  const first = beats[1]
  assert.ok(first !== undefined)
  await page.clock.runFor(first.start + 100)
  await captionIs(page, first.caption)
}

/** With the mouse: one click on Replay opens the replay, one on Play the story plays it. */
export const replaysByClick = async (browser: Browser): Promise<void> => {
  const { page, done } = await endedStory(browser)
  try {
    await marked(page)
    await clicks(page, replayButton(page))
    await waitsOnTitle(page)
    await clicks(page, playButton(page))
    await playsFromTheFirstBeat(page)
  } finally {
    await done()
  }
}

/** Safari on a Mac keeps Tab for fields and moves over every control with Option and Tab. */
const tabOf = (browser: Browser): string =>
  browser.browserType().name() === 'webkit' && process.platform === 'darwin' ? 'Alt+Tab' : 'Tab'

const focusedWords = (page: Page): Promise<string> =>
  page.evaluate(() => {
    const active = document.activeElement
    return active?.getAttribute('aria-label') ?? active?.textContent ?? ''
  })

/** Presses Tab until the control with these words has focus; gives what Tab reached on the way. */
const tabTo = async (page: Page, tab: string, words: string): Promise<readonly string[]> => {
  const reached: string[] = []
  while (reached.at(-1) !== words) {
    assert.ok(reached.length < 60, `Tab never reached ${words}: ${reached.join(', ')}`)
    await page.keyboard.press(tab)
    reached.push(await focusedWords(page))
  }
  return reached
}

/** With the keyboard: Tab and one key open the replay, and focus goes on from the title of the page. */
export const replaysByKey = async (browser: Browser, key: 'Enter' | 'Space'): Promise<void> => {
  const { page, done } = await endedStory(browser)
  const tab = tabOf(browser)
  try {
    await marked(page)
    const before = await tabTo(page, tab, 'Replay')
    assert.equal(before.at(-2), 'Run', 'Replay comes right after the run picker')
    await page.keyboard.press(key)
    await waitsOnTitle(page)
    const title = page.locator('[data-page-title="living-view"]')
    assert.ok(await title.evaluate((one) => one === document.activeElement), 'focus on the title')
    const after = await tabTo(page, tab, 'Play the story')
    assert.equal(after[0], 'Agent', 'Tab goes on from the title, not from the top of the page')
    await page.keyboard.press(key)
    await playsFromTheFirstBeat(page)
  } finally {
    await done()
  }
}
