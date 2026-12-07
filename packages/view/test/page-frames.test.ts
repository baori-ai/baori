import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, plan, started, startedRuns } from './page-support.js'
import {
  assertWide,
  blurFocus,
  captionIs,
  captionOf,
  focusedRun,
  onTitle,
  playButton,
  playStory,
  settled,
} from './story-page-support.js'
import { without } from './story-support.js'
import { openBrowser, play } from './walk-support.js'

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
const ENTER = captions[1] ?? ''
const SECOND = story.beats[2]?.start ?? 0
const TOTAL = totalOf(story.beats)
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openReplay = (options: Parameters<typeof clocked>[1] = {}): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events: refundEvents(), ...options })

const titled = (page: Page, run = 'run_done'): Promise<void> => onTitle(page, run, TITLE)

void test('AC-24: AC-35: a finished run opens paused on the title card, wide, and stays there', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await titled(page)
    assert.equal(await playButton(page).count(), 1)
    assert.equal(await focusedRun(page), 'run_done')
    await assertWide(page, plan)
    await page.clock.runFor(60_000)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    assert.equal(await playButton(page).count(), 1)
    assert.equal(await page.locator('[data-step="type"]').getAttribute('data-status'), 'idle')
    assert.equal(await focusedRun(page), 'run_done')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-25: Play the story starts it once, the title runs 6.5 s and the first step follows', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await titled(page)
    await playButton(page).click()
    await settled(page)
    assert.equal(await playButton(page).count(), 0)
    await page.clock.runFor(6499)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    await page.clock.runFor(1)
    await captionIs(page, ENTER)
    await page.clock.runFor(SECOND - 6500)
    await captionIs(page, captions[2] ?? '')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

const starts: readonly [string, (page: Page) => Promise<void>][] = [
  [
    'Space after picking the run',
    async (page) => {
      await blurFocus(page)
      await page.keyboard.press('Space')
    },
  ],
  ['Enter on Play the story', (page) => playButton(page).press('Enter')],
  ['Space on Play the story', (page) => playButton(page).press('Space')],
]

for (const [name, start] of starts) {
  void test(`AC-26: ${name} starts the story exactly once`, async () => {
    const { page, guard, done } = await openReplay()
    try {
      await titled(page)
      await start(page)
      await page.clock.runFor(6500)
      await captionIs(page, ENTER)
      await page.clock.runFor(SECOND - 6500)
      await captionIs(page, captions[2] ?? '')
      assert.equal(startedRuns(guard), 0)
    } finally {
      await done()
    }
  })
}

void test('AC-27: Space outside a button pauses a playing replay and plays it on from the same time', async () => {
  const { page, done } = await openReplay()
  try {
    await titled(page)
    await playStory(page)
    await blurFocus(page)
    await page.clock.runFor(SECOND)
    await captionIs(page, captions[2] ?? '')
    await page.keyboard.press('Space')
    await page.clock.runFor(TOTAL)
    await settled(page)
    assert.equal(await captionOf(page), captions[2])
    await page.keyboard.press('Space')
    await page.clock.runFor((story.beats[3]?.start ?? 0) - SECOND)
    await captionIs(page, captions[3] ?? '')
  } finally {
    await done()
  }
})

const focusedNow = (page: Page): Promise<string | undefined> =>
  page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80))

void test('AC-28: Play on fakes shows the title card without Play the story and moves on by itself', async () => {
  const { page, done } = await clocked(browser, { mode: 'fakes', events: [started()] })
  try {
    await play(page)
    await page.locator('[data-card="title"]').waitFor()
    assert.equal(await playButton(page).count(), 0)
    const focused = await focusedNow(page)
    await page.clock.runFor(7000)
    await page.locator('[data-card="title"]').waitFor({ state: 'detached' })
    assert.match(await captionOf(page), /^A ticket arrives/)
    assert.equal(await focusedNow(page), focused)
  } finally {
    await done()
  }
})

const itemsOf = (page: Page): Promise<readonly (readonly (string | null)[])[]> =>
  page
    .locator('[data-card="title"] ul')
    .evaluateAll((lists: HTMLUListElement[]) =>
      lists.map((list) => Array.from(list.querySelectorAll('li'), (item) => item.textContent)),
    )

void test('AC-29: the refund title card shows the whole promise and one Play the story', async () => {
  const { page, done } = await openReplay()
  try {
    await titled(page)
    const card = page.locator('[data-card="title"]')
    assert.equal(
      await card.locator('[data-frame="eyebrow"]').textContent(),
      'An agent by the support team',
    )
    assert.equal(await card.locator('h2').textContent(), 'Refund')
    assert.equal(await card.locator('[data-frame="job"]').textContent(), plan.manifest?.job)
    assert.deepEqual(await itemsOf(page), [plan.manifest?.success, plan.manifest?.never])
    assert.equal(
      await card.locator('[data-frame="owned"]').textContent(),
      'Owned by Sara · risk medium: moves money, reads personal data',
    )
    assert.equal(await card.getByRole('button').count(), 1)
  } finally {
    await done()
  }
})

void test('AC-30: AC-70: a plan with no manifest keeps the title, and the closing card names the agent', async () => {
  const { page, done } = await openReplay({ plan: without(plan, 'manifest') })
  try {
    await onTitle(page, 'run_done', 'Refund.')
    const card = page.locator('[data-card="title"]')
    assert.equal(await card.locator('h2').textContent(), 'Refund')
    assert.equal(
      await card.locator('h3, ul, [data-frame="eyebrow"], [data-frame="job"]').count(),
      0,
    )
    assert.doesNotMatch((await card.textContent()) ?? '', /undefined/)
    assert.equal(await playButton(page).count(), 1)
    await playStory(page)
    await page.clock.runFor(TOTAL)
    const credits = page.locator('[data-card="credits"]')
    await credits.waitFor()
    await captionIs(page, 'Built by Refund.')
    assert.equal(await credits.getByRole('heading').textContent(), 'Built by Refund')
    assert.doesNotMatch((await credits.textContent()) ?? '', /Built with Baori|undefined/)
    assert.equal(await credits.getByRole('button', { name: 'Watch again' }).count(), 1)
    assert.equal(await credits.locator('[data-frame="eyebrow"]').count(), 0)
  } finally {
    await done()
  }
})
