import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { custom, made, stepRef } from './events-support.js'
import { answerPosts, asked, clocked, heldRow, pendingRow, plan, started } from './page-support.js'
import { captionIs } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const begun = made(2, {
  type: 'STEP_STARTED',
  stepName: 'largeRefund',
  step: stepRef('largeRefund', 'approval'),
})
const held = [started(), begun, asked(3)]
const answered = [
  custom(4, 'approval.answered', {
    approvalId: 'apr_1',
    decision: 'approved',
    by: 'local developer',
  }),
  made(5, {
    type: 'STEP_FINISHED',
    stepName: 'largeRefund',
    step: stepRef('largeRefund', 'approval'),
    status: 'done',
  }),
  made(6, { type: 'RUN_FINISHED', outcome: 'completed', durationMs: 3000 }),
]

const openHeld = (mode: string): ReturnType<typeof clocked> =>
  clocked(browser, { mode, runs: [heldRow], approvals: [pendingRow], events: held })

/** The held run's events may land after a stretch of story time, so the clock moves until the card holds. */
const toTheHold = async (page: Page): Promise<void> => {
  await page.locator('[data-run="run_fake"]').click()
  const approve = page
    .locator('[data-stage-card]')
    .getByRole('button', { name: 'Approve', exact: true, disabled: false })
  for (let ran = 0; (await approve.count()) === 0; ran += 500) {
    assert.ok(ran < 10_000, 'the card never held on the stage')
    await page.clock.runFor(500)
  }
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
    await page.locator('[data-run="run_fake"]').click()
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
void test('AC-1303: a live story that has ended opens its replay when its row is pressed, no reload', async () => {
  const { page, guard, done } = await openHeld('fakes')
  try {
    await toTheHold(page)
    await page
      .locator('[data-stage-card]')
      .getByRole('button', { name: 'Approve', exact: true })
      .click()
    await page.clock.runFor(1000)
    guard.set({ runs: [{ ...heldRow, state: 'completed', pendingApprovals: 0 }], approvals: [] })
    for (const event of answered) guard.push(event)
    await page.clock.runFor(60_000)
    await page.locator('[data-run="run_fake"]').click()
    await page.clock.runFor(2000)
    await page.getByRole('button', { name: 'Play the story', exact: true }).waitFor()
  } finally {
    await done()
  }
})
