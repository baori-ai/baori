import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { openShell, type ShellOptions } from './console-support.js'
import { refundEvents } from './events-support.js'
import { heldRow, plan, pickRun } from './page-support.js'
import { captionIs, playStory } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }
const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })
const SWITCH = 'Bao’s personality'

const openReplay = async (options: ShellOptions = {}): ReturnType<typeof openShell> => {
  const open = await openShell(browser, {
    ...options,
    clock: true,
    guard: { runs: [finishedRow], events: refundEvents() },
  })
  await open.page.locator('[data-sidebar]').waitFor()
  await open.page.clock.pauseAt(Date.now() + 60_000)
  return open
}

const go = async (page: Page, name: string, landed: string): Promise<void> => {
  await page.getByRole('navigation', { name: 'Pages' }).getByRole('link', { name }).click()
  await page.locator(landed).waitFor()
}

/** Plays the stored run until Bao is on the stage, and reads the personality he carries. */
const drawnOnStage = async (page: Page): Promise<string> => {
  await pickRun(page, 'run_done')
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  await page.clock.runFor((story.beats[2]?.start ?? 0) + 200)
  return (await page.locator('[data-bao-layer]').getAttribute('data-personality')) ?? ''
}

const cheersOf = (words: string): readonly string[] =>
  (words.split(' / ')[1] ?? '').split(' ').filter((cheer) => cheer !== '-')

void test('AC-68: switched off on Settings, the choice is kept as off and the Living view keeps only the fixed gestures', async () => {
  const { page, done } = await openReplay({ hash: '#settings' })
  try {
    const motion = page.getByRole('region', { name: 'Motion' })
    const toggle = motion.getByRole('switch', { name: SWITCH })
    assert.equal(await toggle.getAttribute('aria-checked'), 'true')
    assert.match(
      (await motion.textContent()) ?? '',
      /Little quirks on the way and different cheers\. The gestures that mean something never change\./,
    )
    await toggle.press('Space')
    assert.equal(await toggle.getAttribute('aria-checked'), 'false')
    assert.equal(await page.evaluate(() => localStorage.getItem('baori.view.personality')), 'off')
    await go(page, 'Living view', '[data-page="living-view"]')
    const plain = await drawnOnStage(page)
    assert.match(plain, /^trot( trot)* \//, 'a plain trot on every walk')
    assert.ok(cheersOf(plain).length > 0)
    assert.ok(
      cheersOf(plain).every((cheer) => cheer === 'wag'),
      'one plain wag',
    )
  } finally {
    await done()
  }
})

void test('AC-68: a stored value outside on or off counts as on, and draws different cheers', async () => {
  const { page, done } = await openReplay({ stored: { 'baori.view.personality': 'OFF' } })
  try {
    const drawn = await drawnOnStage(page)
    assert.ok(new Set(cheersOf(drawn)).size > 1, drawn)
    await go(page, 'Settings', '[data-page="settings"]')
    assert.equal(
      await page.getByRole('switch', { name: SWITCH }).getAttribute('aria-checked'),
      'true',
    )
  } finally {
    await done()
  }
})

/** Watches every change to the personality Bao carries. */
const watchDraw = (page: Page): Promise<void> =>
  page.evaluate(() => {
    const layer = document.querySelector('[data-bao-layer]')
    if (layer === null) throw new Error('no Bao on the stage')
    const seen = { changes: 0 }
    new MutationObserver((changes) => {
      seen.changes += changes.length
    }).observe(layer, { attributes: true, attributeFilter: ['data-personality'] })
    ;(globalThis as unknown as { drawSeen: typeof seen }).drawSeen = seen
  })

void test('AC-75: the seeded choices are drawn once when the story loads, never per frame, and a replay draws the same', async () => {
  const { page, done } = await openReplay()
  try {
    const first = await drawnOnStage(page)
    await watchDraw(page)
    await page.clock.runFor(6000)
    await page.getByRole('button', { name: 'Pause story', exact: true }).click()
    await page.getByRole('button', { name: 'Play story', exact: true }).click()
    await page.clock.runFor(3000)
    assert.equal(
      await page.evaluate(
        () => (globalThis as unknown as { drawSeen: { changes: number } }).drawSeen.changes,
      ),
      0,
    )
    assert.equal(await page.locator('[data-bao-layer]').getAttribute('data-personality'), first)
    await page.reload()
    await page.locator('[data-sidebar]').waitFor()
    assert.equal(await drawnOnStage(page), first, 'the same run draws the same')
  } finally {
    await done()
  }
})
