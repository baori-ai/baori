import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import type { Event } from '@baori/contract'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { recorded } from './events-support.js'
import { markColors, emulateMotion } from './console-support.js'
import { heldRow, opened, plan } from './page-support.js'
import { captionIs, onTitle } from './story-page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

/** Opens a recorded story and moves it to a beat's landing, as the timeline does. */
const toBeat = async (
  page: Page,
  events: Event[],
  { kind, focus, reduced = false }: { kind: string; focus: string; reduced?: boolean },
): Promise<void> => {
  const story = buildStory(plan, events, { pace: PACES.normal, reduced })
  const beat = story.beats.find((one) => one.kind === kind && one.focus === focus)
  assert.ok(beat !== undefined, `${kind} ${focus}`)
  await onTitle(page, 'run_done', story.beats[0]?.caption ?? '')
  await page
    .getByRole('slider', { name: 'Story position' })
    .fill(String(Math.round(beat.start + beat.travel + 300)))
  await captionIs(page, beat.caption)
}

/** The ticket's stamps have landed, so their colours are their own. */
const stampsLanded = (page: Page): Promise<unknown> =>
  page.waitForFunction(() =>
    Array.from(document.querySelectorAll<HTMLElement>('.story-stamp')).every((one) =>
      one.getAnimations().every((animation) => animation.playState === 'finished'),
    ),
  )

const layer = (page: Page, name: string): Promise<string | null> =>
  page.locator('[data-dots]').getAttribute(name)

const shown = (page: Page, selector: string): Promise<string> =>
  page.locator(`[data-dot="0"] ${selector}`).evaluate((part) => getComputedStyle(part).opacity)

const replayOf = (name: string) => {
  const events = recorded(name)
  return { events, open: () => opened(browser, { runs: [finishedRow], events }) }
}

void test('AC-5 AC-29: past the classify step the dot carries the untrusted ring and the step its Untrusted mark in the warning colour', async () => {
  const { events } = replayOf('events-untrusted.jsonl')
  const { page, done } = await opened(browser, { runs: [finishedRow], events })
  try {
    await toBeat(page, events, { kind: 'gate', focus: 'unlessType' })
    await page.locator('[data-dots][data-untrusted]').waitFor()
    await stampsLanded(page)
    assert.equal(await shown(page, '[data-dot-part="untrusted"]'), '1')
    const classify = page.locator('[data-step="type"]')
    const mark = classify.locator('[data-untrusted-mark="journey"]')
    assert.equal(await mark.textContent(), 'Untrusted')
    assert.equal(await mark.locator('svg').count(), 1)
    assert.equal(await mark.evaluate((node) => getComputedStyle(node).borderStyle), 'dashed')
    assert.deepEqual(await markColors(mark), { attention: true, danger: false })
    assert.equal(await classify.evaluate((node) => getComputedStyle(node).borderStyle), 'dashed')
    const ticketMark = page.locator('[data-ticket-stamp="untrusted text"]')
    assert.equal(await ticketMark.locator('svg').count(), 1)
    assert.equal(await ticketMark.evaluate((node) => getComputedStyle(node).borderStyle), 'dashed')
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      assert.deepEqual(await axeViolations(page), [], colorScheme)
    }
  } finally {
    await done()
  }
})

void test('AC-6: on the fallback the dot shows its ! and the step says Failed with its fallback', async () => {
  const { events, open } = replayOf('events-fallback.jsonl')
  const { page, done } = await open()
  try {
    await toBeat(page, events, { kind: 'fallback', focus: 'refund' })
    await page.locator('[data-dots][data-mark="failed"]').waitFor()
    assert.equal(await shown(page, '[data-dot-part="badge"]'), '1')
    assert.equal(await shown(page, '[data-dot-part="stop"]'), '0')
    const refund = page.locator('[data-step="refund"]')
    assert.equal(await refund.locator('[data-chip]').textContent(), 'Failed')
    assert.equal(
      await refund.locator('[data-journey="fallback"]').textContent(),
      'Fallback: Queue a manual refund',
    )
    assert.equal(await layer(page, 'data-untrusted'), null)
  } finally {
    await done()
  }
})

void test('AC-7 AC-29: once the fraud gate has stopped the run the dot is grey with its stop square and the fraud risk stamp is solid, not untrusted', async () => {
  const { events, open } = replayOf('events-fraud.jsonl')
  const { page, done } = await open()
  try {
    await toBeat(page, events, { kind: 'gate', focus: 'unlessFraudOk' })
    await page.locator('[data-dots][data-mark="stopped"]').waitFor()
    assert.equal(await shown(page, '[data-dot-part="stop"]'), '1')
    assert.equal(await shown(page, '[data-dot-part="bang"]'), '0')
    await stampsLanded(page)
    const risk = page.locator('[data-ticket-stamp="fraud risk"]')
    assert.equal(await risk.evaluate((node) => getComputedStyle(node).borderStyle), 'solid')
    assert.equal(await risk.locator('svg').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-7: under reduced motion the marks are the same', async () => {
  const { events, open } = replayOf('events-fraud.jsonl')
  const { page, done } = await open()
  try {
    await emulateMotion(page, 'reduce')
    await toBeat(page, events, { kind: 'finish', focus: 'end', reduced: true })
    await page.locator('[data-dots][data-mark="stopped"]').waitFor()
    if (process.env.BAORI_SHOTS !== undefined) {
      await page.screenshot({ path: `${process.env.BAORI_SHOTS}/fraud-finish.png` })
    }
  } finally {
    await done()
  }
})
