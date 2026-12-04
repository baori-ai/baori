import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { pathToFileURL } from 'node:url'

import type { Browser, Page } from 'playwright'

import { readStory, STORY_SLOT } from '../src/data/story-file.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { packageRoot, requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { heldRow, opened, pendingRow, plan, started, asked, pickRun } from './page-support.js'
import { captionIs, onTitle, playButton, playStory } from './story-page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser
let folder: string

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
  folder = mkdtempSync(join(tmpdir(), 'baori-story-'))
})

after(async () => {
  await browser.close()
  rmSync(folder, { recursive: true, force: true })
})

const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })
const TITLE = story.beats[0]?.caption ?? ''
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }
const saveButton = (page: Page) => page.getByRole('button', { name: 'Save the story', exact: true })

const savedStory = async (): Promise<string> => {
  const { page, done } = await opened(browser, {
    mode: 'fakes',
    runs: [finishedRow],
    events: refundEvents(),
  })
  try {
    await onTitle(page, 'run_done', TITLE)
    const [download] = await Promise.all([page.waitForEvent('download'), saveButton(page).click()])
    assert.equal(download.suggestedFilename(), 'refund-story-run_done.html')
    const path = join(folder, download.suggestedFilename())
    await download.saveAs(path)
    return path
  } finally {
    await done()
  }
}

void test('AC-4 AC-30: the template holds the slot, the code, the pre-paint script, the styles and the fonts, and loads nothing', () => {
  const template = readFileSync(join(packageRoot, 'static', 'assets', 'story.html'), 'utf8')
  assert.ok(template.includes(STORY_SLOT))
  assert.match(template, /<script type="module">/)
  assert.equal(template.split('url(data:font/ttf;base64,').length - 1, 2)
  assert.match(template, /<script>\(function\(\)\{[^<]*baori\.view\.theme/)
  assert.doesNotMatch(template, /(?:src|href)="\/assets\/|url\(\/assets\//)
})

void test('AC-5 AC-22 AC-23: a saved story opens offline on its title and plays, with no Play, no Save and no sidebar', async () => {
  const path = await savedStory()
  const context = await browser.newContext()
  const asked: string[] = []
  await context.route('**/*', async (route) => {
    const url = route.request().url()
    if (url.startsWith('file:')) {
      await route.continue()
      return
    }
    asked.push(url)
    await route.abort()
  })
  const page = await context.newPage()
  try {
    await page.goto(pathToFileURL(path).href)
    await captionIs(page, TITLE)
    await page.locator('[data-card="title"]').waitFor()
    const slot = await page.evaluate(() => document.getElementById('baori-story')?.textContent)
    assert.equal(readStory(slot)?.events.length, refundEvents().length)
    assert.equal(await page.title(), 'Refund: the story of one run')
    assert.equal(
      await page.locator('[data-sidebar]').count(),
      0,
      'AC-22: no sidebar in a story file',
    )
    assert.equal(
      await page.locator('[data-picker="yes"]').locator('[data-brand]').textContent(),
      'Baori',
      'AC-22: with no sidebar, the story file still names Baori',
    )
    assert.equal(
      await page
        .locator('[data-header]')
        .getByRole('button', { name: 'Play', exact: true })
        .count(),
      0,
    )
    assert.equal(await saveButton(page).count(), 0)
    assert.equal(await page.getByRole('region', { name: 'Story player' }).count(), 1)
    await page.waitForFunction(() =>
      Array.from(
        document.querySelectorAll<HTMLElement>('[data-stage-card], [data-stage-card] *'),
      ).every((one) =>
        one.getAnimations().every((animation) => animation.playState === 'finished'),
      ),
    )
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      assert.deepEqual(await axeViolations(page), [], colorScheme)
    }
    await playButton(page).click()
    await playButton(page).waitFor({ state: 'detached' })
    await captionIs(page, story.beats[1]?.caption ?? '')
    assert.deepEqual(asked, [])
  } finally {
    await context.close()
  }
})

void test('AC-6: a live story and a replay off fakes have no Save the story', async () => {
  const live = await opened(browser, {
    mode: 'fakes',
    runs: [heldRow],
    approvals: [pendingRow],
    events: [started(), asked(3)],
  })
  try {
    await pickRun(live.page, 'run_fake')
    await live.page.locator('[data-stage-card]').waitFor()
    assert.equal(await saveButton(live.page).count(), 0)
  } finally {
    await live.done()
  }
  const real = await opened(browser, { mode: 'live', runs: [finishedRow], events: refundEvents() })
  try {
    await onTitle(real.page, 'run_done', TITLE)
    assert.equal(await real.page.getByRole('region', { name: 'Story player' }).count(), 1)
    assert.equal(await saveButton(real.page).count(), 0)
  } finally {
    await real.done()
  }
})

void test('AC-5: Play the story in the saved file starts no run', async () => {
  const path = await savedStory()
  const page = await browser.newPage()
  try {
    await page.goto(pathToFileURL(path).href)
    await captionIs(page, TITLE)
    await playStory(page)
    assert.equal(
      await page.evaluate(async () => (await fetch('/api/runs', { method: 'POST' })).status),
      403,
    )
  } finally {
    await page.close()
  }
})

// @obligation AC-1304
void test('AC-1304: Save the story with the guard down says what to do, never Failed to fetch', async () => {
  const { page, done } = await opened(browser, {
    mode: 'fakes',
    runs: [finishedRow],
    events: refundEvents(),
  })
  try {
    await onTitle(page, 'run_done', TITLE)
    await page.route('**/assets/story.html*', (route) => route.abort())
    await saveButton(page).click()
    const text = async (): Promise<string> => (await page.locator('main').textContent()) ?? ''
    await page.getByText('The story was not saved', { exact: false }).waitFor()
    assert.match(
      await text(),
      /The story was not saved: the guard is not answering\. Start baori dev again, then press Save the story\./,
    )
    assert.doesNotMatch(await text(), /Failed to fetch/)
  } finally {
    await done()
  }
})

/** Plays a story on its page until Bao is on the stage, and reads the personality he carries. */
const drawnIn = async (page: Page): Promise<string | null> => {
  await playButton(page).click()
  await page.locator('[data-bao-layer]').waitFor({ state: 'attached' })
  return page.locator('[data-bao-layer]').getAttribute('data-personality')
}

void test('AC-69: a saved story opened on another computer replays the same seed, follows its reduced motion and has personality on', async () => {
  const path = await savedStory()
  const { page: replay, done } = await opened(browser, {
    mode: 'fakes',
    runs: [finishedRow],
    events: refundEvents(),
  })
  let drawn: string | null
  try {
    await onTitle(replay, 'run_done', TITLE)
    drawn = await drawnIn(replay)
  } finally {
    await done()
  }
  assert.match(drawn ?? '', / \/ .*\b(double-hop|play-bow|wiggle|proud-sit|spin)\b/, 'on')
  const elsewhere = await browser.newContext({ reducedMotion: 'reduce' })
  const page = await elsewhere.newPage()
  try {
    await page.goto(pathToFileURL(path).href)
    await captionIs(page, TITLE)
    assert.equal(await page.evaluate(() => localStorage.getItem('baori.view.personality')), null)
    assert.equal(await drawnIn(page), drawn, 'the same seed draws the same')
    assert.equal(await page.locator('html').getAttribute('data-motion'), 'reduced')
  } finally {
    await elsewhere.close()
  }
})
