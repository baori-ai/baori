import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { designedIn } from '../src/state/story/frame/frame-captions.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { packageRoot, requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, plan, startedRuns } from './page-support.js'
import {
  assertWide,
  blurFocus,
  captionIs,
  captionOf,
  dotsOf,
  focusedRun,
  onTitle,
  playButton,
  playStory,
  settled,
} from './story-page-support.js'
import { emulateMotion } from './console-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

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
const CREDITS = captions.at(-1) ?? ''
const TOTAL = totalOf(story.beats)
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openReplay = (options: Parameters<typeof clocked>[1] = {}): ReturnType<typeof clocked> =>
  clocked(browser, { runs: [finishedRow], events: refundEvents(), ...options })

const titled = (page: Page, run = 'run_done'): Promise<void> => onTitle(page, run, TITLE)

const toCredits = async (page: Page): Promise<void> => {
  await titled(page)
  await playStory(page)
  await page.clock.runFor(TOTAL)
  await captionIs(page, CREDITS)
  await page.locator('[data-card="credits"]').waitFor()
}

void test('AC-31: AC-35: the refund credits name the team, the owner and what was designed in, the poured dot gone', async () => {
  const { page, done } = await openReplay()
  try {
    await toCredits(page)
    const card = page.locator('[data-card="credits"]')
    assert.equal(await card.locator('[data-frame="eyebrow"]').textContent(), 'Built by')
    assert.equal(await card.locator('h2').textContent(), 'The support team')
    assert.equal(await card.locator('[data-frame="owned"]').textContent(), 'Sara · owner')
    assert.deepEqual(await card.locator('li').allTextContents(), designedIn(plan))
    assert.equal(await card.locator('[data-frame="baori"]').textContent(), 'Built with Baori')
    assert.equal(await card.getByRole('button', { name: 'Watch again' }).count(), 1)
    await assertWide(page, plan)
    await page.clock.runFor(100)
    const dots = await dotsOf(page)
    assert.ok(dots.length > 0 && dots.every(([, opacity]) => opacity === '0'))
    await page.clock.runFor(2000)
    assert.deepEqual(await dotsOf(page), dots)
  } finally {
    await done()
  }
})

void test('AC-32: Watch again plays the story at once from its title, the same run kept', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await toCredits(page)
    const streams = guard.streams.length
    await page.evaluate(() => {
      document.body.dataset.kept = 'yes'
    })
    await page.getByRole('button', { name: 'Watch again', exact: true }).click()
    await captionIs(page, TITLE)
    assert.equal(await playButton(page).count(), 0)
    assert.equal(await focusedRun(page), 'run_done')
    assert.equal(
      await page.locator('[data-picker="yes"]').getByLabel('Run', { exact: true }).inputValue(),
      'run_done',
    )
    await page.clock.runFor(6500)
    await captionIs(page, captions[1] ?? '')
    assert.equal(await page.locator('body').getAttribute('data-kept'), 'yes')
    assert.equal(guard.streams.length, streams + 1)
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-33: Space outside a button after a replay has ended plays the agent again', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await toCredits(page)
    await blurFocus(page)
    await page.keyboard.press('Space')
    await page.waitForFunction(() => document.querySelector('[data-card="credits"]') === null)
    assert.equal(startedRuns(guard), 1)
  } finally {
    await done()
  }
})

void test('AC-34: another run chosen on the title or mid-story opens paused on its own title', async () => {
  const other = { ...finishedRow, id: 'run_other' }
  const { page, done } = await openReplay({ runs: [finishedRow, other] })
  try {
    await titled(page)
    await titled(page, 'run_other')
    await playStory(page)
    await page.clock.runFor(story.beats[3]?.start ?? 0)
    await captionIs(page, captions[3] ?? '')
    await titled(page)
    await page.clock.runFor(60_000)
    await settled(page)
    assert.equal(await captionOf(page), TITLE)
    assert.equal(await playButton(page).count(), 1)
    assert.equal(await focusedRun(page), 'run_done')
  } finally {
    await done()
  }
})

const risen = (page: Page): Promise<unknown> =>
  page.waitForFunction(() =>
    (document.querySelector('.stage-frame')?.getAnimations() ?? []).every(
      (animation) => animation.playState === 'finished',
    ),
  )

void test('AC-35: AC-36: the title has no dot, and both cards pass axe with their buttons named', async () => {
  const { page, done } = await openReplay()
  try {
    await titled(page)
    await page.clock.runFor(100)
    assert.ok((await dotsOf(page)).every(([, opacity]) => opacity === '0'))
    await page.clock.resume()
    await risen(page)
    for (const colorScheme of ['dark', 'light'] as const) {
      await page.emulateMedia({ colorScheme })
      assert.deepEqual(await axeViolations(page), [], `title ${colorScheme}`)
    }
    assert.equal(await playButton(page).count(), 1)
    assert.equal(
      await page.getByRole('button', { name: 'Play a new sample', exact: true }).count(),
      1,
    )
    await playStory(page)
    await page.clock.runFor(TOTAL)
    await page.locator('[data-card="credits"]').waitFor()
    await risen(page)
    assert.deepEqual(await axeViolations(page), [], 'credits')
    assert.equal(await page.getByRole('button', { name: 'Watch again', exact: true }).count(), 1)
    assert.equal(
      await page.getByRole('button', { name: 'Play a new sample', exact: true }).count(),
      1,
    )
  } finally {
    await done()
  }
})

const animationOf = (page: Page): Promise<readonly string[]> =>
  page.locator('[data-stage-card]').evaluate((card) => {
    const style = getComputedStyle(card)
    return [style.animationName, style.animationDuration, style.animationTimingFunction]
  })

void test('AC-37: the cards rise on transform and opacity tokens, and only fade under reduced motion', async () => {
  const css = readFileSync(join(packageRoot, 'src/styles/frames.css'), 'utf8')
  assert.doesNotMatch(css, /@keyframes|\d+m?s\b/)
  for (const [, property] of css.matchAll(/transition: (?!none)(\S+)/g)) {
    assert.equal(property, 'transform')
  }
  const { page, done } = await openReplay()
  try {
    await titled(page)
    assert.deepEqual(await animationOf(page), ['card-rise', '0.48s', 'cubic-bezier(0, 0, 0.2, 1)'])
    await emulateMotion(page, 'reduce')
    assert.equal((await animationOf(page))[0], 'stage-fade')
    const camera = await page
      .locator('[data-scale]')
      .evaluate((view) => getComputedStyle(view).transitionDuration)
    assert.equal(camera, '0s')
  } finally {
    await done()
  }
})
