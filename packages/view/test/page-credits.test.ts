import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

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
import { contrastOf, paintOf, rgbaOf } from './support/contrast-support.js'
import { motionSettled } from './support/motion-support.js'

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

void test('AC-31: AC-35: AC-70: the closing card says only Built by the support team with Watch again, the poured dot gone', async () => {
  const { page, done } = await openReplay()
  try {
    await toCredits(page)
    const card = page.locator('[data-card="credits"]')
    assert.equal(await card.getByRole('heading').textContent(), 'Built by the support team')
    assert.equal(CREDITS, 'Built by the support team.')
    assert.doesNotMatch(captions.join(' '), /Built with Baori/)
    assert.equal(await card.getByRole('heading').count(), 1)
    assert.doesNotMatch((await card.textContent()) ?? '', /Built with Baori|Sara|Designed in/)
    assert.equal(await card.getByRole('listitem').count(), 0)
    assert.equal(await card.getByRole('button', { name: 'Watch again' }).count(), 1)
    assert.equal(await card.getByRole('button').count(), 1)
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

void test('AC-58: AC-70: the closing card sits on its own surface, its words and Watch again at 4.5:1 in both themes', async () => {
  const { page, done } = await openReplay()
  try {
    await toCredits(page)
    await page.clock.resume()
    await risen(page)
    const card = page.locator('[data-card="credits"]')
    for (const colorScheme of ['dark', 'light'] as const) {
      await page.emulateMedia({ colorScheme })
      await motionSettled(page)
      const surface = await paintOf(card)
      assert.equal(surface.opacity, 1, `the card shows through in ${colorScheme}`)
      assert.equal(rgbaOf(surface.background)[3], 1, `the card has no surface in ${colorScheme}`)
      const title = await paintOf(card.getByRole('heading'))
      assert.ok(contrastOf(title.color, surface.background) >= 4.5, `Built by in ${colorScheme}`)
      const again = await paintOf(card.getByRole('button', { name: 'Watch again' }))
      assert.ok(contrastOf(again.color, again.background) >= 4.5, `Watch again in ${colorScheme}`)
    }
  } finally {
    await done()
  }
})
