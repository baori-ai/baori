import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { planParts } from '../src/state/parts/plan-parts.js'
import { decisionAt } from '../src/state/story/player/segments.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, opened, plan } from './page-support.js'
import { blurFocus, captionIs, captionOf, onTitle, settled } from './story-page-support.js'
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
const captions = story.beats.map(({ caption }) => caption)
const TITLE = captions[0] ?? ''
const DECISION = decisionAt(story.beats)
const FINISH = story.beats.findIndex(({ kind }) => kind === 'finish')
const CLASSIFY = story.beats.findIndex(({ focus }) => focus === 'type')
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openReplay = async (): Promise<Awaited<ReturnType<typeof clocked>>> => {
  const open = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  await onTitle(open.page, 'run_done', TITLE)
  await open.page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
  return open
}

const scrubTo = async (page: Page, index: number, past = 0): Promise<void> => {
  const beat = story.beats[index]
  await page
    .getByRole('slider', { name: 'Story position' })
    .fill(String(Math.round((beat?.start ?? 0) + (beat?.travel ?? 0) + past)))
  await captionIs(page, captions[index] ?? '')
}

const stamps = (page: Page): Promise<string[]> =>
  page.locator('[data-ticket-stamp]').evaluateAll((all) => all.map((one) => one.textContent))

void test('AC-8: a replay has the player: its chapters, a tick per beat, the decision and its time', async () => {
  const { page, done } = await openReplay()
  try {
    assert.equal(
      await page.getByRole('region', { name: 'Story player' }).locator('[data-tick]').count(),
      story.beats.length,
    )
    assert.equal(
      await page
        .getByRole('region', { name: 'Story player' })
        .locator('[data-tick="decision"]')
        .count(),
      1,
    )
    const names = await page.locator('[data-segment-name]').allTextContents()
    assert.deepEqual(names.slice(0, 2), ['Title', 'Understand'])
    assert.equal(await page.locator('[data-time]').textContent(), '0:00 / 1:25')
    assert.equal(
      await page.getByRole('slider', { name: 'Story position' }).getAttribute('aria-valuetext'),
      `Title · beat 1 of ${String(story.beats.length)}`,
    )
    await page.getByRole('button', { name: 'Technical', exact: true }).click()
    assert.equal(await page.getByRole('region', { name: 'Story player' }).count(), 1)
  } finally {
    await done()
  }
})

void test('AC-9: the arrows step beat by beat to settled moments and the story stays paused', async () => {
  const { page, done } = await openReplay()
  try {
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowLeft')
    await captionIs(page, captions[1] ?? '')
    await page.clock.runFor(totalOf(story.beats))
    await settled(page)
    assert.equal(await captionOf(page), captions[1])
    assert.equal(
      await page
        .getByRole('region', { name: 'Story player' })
        .getByRole('button', { name: 'Play story', exact: true })
        .count(),
      1,
    )
  } finally {
    await done()
  }
})

void test('AC-10: D skips to the decision and Home goes back to the waiting title', async () => {
  const { page, done } = await openReplay()
  try {
    await page.keyboard.press('d')
    await captionIs(page, captions[DECISION] ?? '')
    await page.locator('[data-hold]').waitFor()
    await page.keyboard.press('Home')
    await captionIs(page, TITLE)
    await page.getByRole('button', { name: 'Play the story', exact: true }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-11: scrubbing back takes the run back to that moment, and forward brings it again', async () => {
  const { page, done } = await openReplay()
  try {
    await scrubTo(page, FINISH, 200)
    await page.locator('[data-card="receipt"]').waitFor()
    const all = await stamps(page)
    await scrubTo(page, CLASSIFY, 200)
    await page.locator('[data-card="receipt"]').waitFor({ state: 'detached' })
    assert.ok((await stamps(page)).length < all.length)
    assert.equal(await page.locator('[data-step="refund"]').getAttribute('data-status'), 'idle')
    await scrubTo(page, FINISH, 200)
    await page.locator('[data-card="receipt"]').waitFor()
    assert.deepEqual(await stamps(page), all)
  } finally {
    await done()
  }
})

void test('AC-12: double speed plays a beat in half the time and says so on the pill', async () => {
  const { page, done } = await openReplay()
  try {
    await page.getByRole('button', { name: 'Double speed', exact: true }).click()
    assert.equal(
      await page.getByRole('button', { name: 'Double speed' }).getAttribute('aria-pressed'),
      'true',
    )
    await scrubTo(page, 2)
    assert.match(
      (await page.locator('[data-speed]').textContent()) ?? '',
      /^Played at double story speed · the real run took 63 seconds$/,
    )
    const from = story.beats[2]
    const next = story.beats[3]
    await page
      .getByRole('region', { name: 'Story player' })
      .getByRole('button', { name: 'Play story', exact: true })
      .click()
    await page.clock.runFor(
      ((next?.start ?? 0) - (from?.start ?? 0) - (from?.travel ?? 0)) / 2 + 20,
    )
    await captionIs(page, captions[3] ?? '')
  } finally {
    await done()
  }
})

void test('AC-13: Real time keeps the beat and stays paused, and speed and Real time are remembered', async () => {
  const { page, done } = await opened(browser, { runs: [finishedRow], events: refundEvents() })
  try {
    await onTitle(page, 'run_done', TITLE)
    await page.getByRole('button', { name: 'Next beat', exact: true }).click()
    await page.getByRole('button', { name: 'Next beat', exact: true }).click()
    await captionIs(page, captions[2] ?? '')
    await page.getByRole('button', { name: 'Real time', exact: true }).click()
    await page.getByRole('button', { name: 'Half speed', exact: true }).click()
    await captionIs(page, captions[2] ?? '')
    assert.equal(await page.locator('[data-speed]').textContent(), 'Played at half real time')
    await page.reload()
    await onTitle(page, 'run_done', TITLE)
    assert.equal(
      await page.getByRole('button', { name: 'Real time' }).getAttribute('aria-pressed'),
      'true',
    )
    assert.equal(
      await page.getByRole('button', { name: 'Half speed' }).getAttribute('aria-pressed'),
      'true',
    )
  } finally {
    await done()
  }
})

void test('AC-9: the player keys work once focus leaves the run chosen in the title bar picker', async () => {
  const { page, done } = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  try {
    await onTitle(page, 'run_done', TITLE)
    assert.equal(
      await page.evaluate(() => document.activeElement?.getAttribute('data-run-choice')),
      'yes',
    )
    await blurFocus(page)
    await page.keyboard.press('ArrowRight')
    await captionIs(page, captions[1] ?? '')
  } finally {
    await done()
  }
})

void test('AC-15: in a field or with a modifier held the player keys do nothing', async () => {
  const { page, done } = await openReplay()
  try {
    await page.keyboard.press('Meta+d')
    await page.keyboard.press('Control+f')
    await page.evaluate(() => {
      const field = document.createElement('input')
      field.id = 'typing'
      document.body.append(field)
      field.focus()
    })
    for (const key of ['d', 'f', 'ArrowRight', 'Home']) await page.keyboard.press(key)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    assert.equal(await page.locator('[data-presenting]').count(), 0)
  } finally {
    await done()
  }
})

const STEPS = planParts(plan).reduce((sum, part) => sum + part.steps.length, 0)

void test('AC-53: the right rail reads Step N of M · Part, names its bar, and announces each step once', async () => {
  const { page, done } = await openReplay()
  try {
    await scrubTo(page, CLASSIFY)
    const rail = page.getByRole('complementary', { name: 'This step' })
    const heading = `Step 3 of ${String(STEPS)} · Understand`
    assert.equal(await rail.locator('[aria-live="polite"]').textContent(), heading)
    const bar = rail.getByRole('progressbar', { name: `Step 3 of ${String(STEPS)}`, exact: true })
    assert.equal(await bar.getAttribute('aria-valuenow'), '3')
    assert.ok((await rail.getByRole('listitem').count()) >= 2)
    await rail.locator('[aria-live="polite"]').evaluate((live) => {
      const seen = { count: 0 }
      new MutationObserver(() => {
        seen.count += 1
      }).observe(live, { childList: true, characterData: true, subtree: true })
      ;(window as unknown as { seen: typeof seen }).seen = seen
    })
    await page.clock.runFor(300)
    await settled(page)
    const said = (): Promise<number> =>
      page.evaluate(() => (window as unknown as { seen: { count: number } }).seen.count)
    assert.equal(await said(), 0)
    const slider = page.getByRole('slider', { name: 'Story position' })
    await slider.focus()
    await page.keyboard.press('ArrowRight')
    await captionIs(page, captions[CLASSIFY + 1] ?? '')
    assert.match((await slider.getAttribute('aria-valuetext')) ?? '', /^Understand · beat/)
    assert.equal(await said(), 1)
    assert.match((await rail.locator('[aria-live="polite"]').textContent()) ?? '', /^Step 4 of/)
  } finally {
    await done()
  }
})
