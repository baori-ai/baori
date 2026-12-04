import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { checked, firstPaint, group, openShell, type ShellOptions } from './console-support.js'
import { refundEvents } from './events-support.js'
import { heldRow, plan } from './page-support.js'
import { captionIs, captionOf, onTitle, playStory } from './story-page-support.js'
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
const DIAGRAM = 'The living diagram of this agent'

const toSettings = async (page: Page): Promise<void> => {
  await page
    .getByRole('navigation', { name: 'Pages' })
    .getByRole('link', { name: 'Settings' })
    .click()
  await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
}

const toLivingView = async (page: Page): Promise<void> => {
  await page
    .getByRole('navigation', { name: 'Pages' })
    .getByRole('link', { name: 'Living view' })
    .click()
  await page.getByRole('group', { name: DIAGRAM }).waitFor()
}

const stored = (page: Page, key: string): Promise<string | null> =>
  page.evaluate((name) => localStorage.getItem(name), key)

const rootHas = (page: Page, name: string): Promise<string | null> =>
  page.locator('html').getAttribute(name)

const openReplay = async (options: ShellOptions = {}): ReturnType<typeof openShell> => {
  const open = await openShell(browser, {
    ...options,
    clock: true,
    guard: { runs: [finishedRow], events: refundEvents(), ...options.guard },
  })
  await open.page.locator('[data-sidebar]').waitFor()
  await open.page.clock.pauseAt(Date.now() + 60_000)
  return open
}

void test('AC-2: a stored Dark theme is on the root before the app mounts under a light computer', async () => {
  const { page, done } = await openShell(browser, {
    stored: { 'baori.view.theme': 'dark' },
    colorScheme: 'light',
  })
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.deepEqual(await firstPaint(page), { theme: 'dark', motion: null, mounted: false })
  } finally {
    await done()
  }
})

void test('AC-3 FR-3 FR-4: picking a theme applies at once, is kept in baori.view.theme, and shows from first paint after a reload', async () => {
  const { page, done } = await openShell(browser, { hash: '#settings', colorScheme: 'dark' })
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    await group(page, 'Appearance').getByRole('radio', { name: /Light/ }).click()
    assert.equal(await rootHas(page, 'data-theme'), 'light')
    const ground = await page.evaluate(() => getComputedStyle(document.body).backgroundColor)
    assert.equal(ground, 'rgb(252, 253, 253)')
    assert.equal(await stored(page, 'baori.view.theme'), 'light')
    await page.reload()
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal((await firstPaint(page)).theme, 'light')
    await group(page, 'Appearance')
      .getByRole('radio', { name: /System/ })
      .click()
    assert.equal(await rootHas(page, 'data-theme'), null)
    assert.equal(await stored(page, 'baori.view.theme'), 'system')
  } finally {
    await done()
  }
})

void test('AC-4 AC-21 FR-22: with storage blocked the view follows the computer, Dark applies for the visit and a quiet line says it is not kept', async () => {
  const { page, done } = await openShell(browser, { blocked: true, hash: '#settings' })
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal((await firstPaint(page)).theme, null)
    await group(page, 'Appearance').getByRole('radio', { name: /Dark/ }).click()
    assert.equal(await rootHas(page, 'data-theme'), 'dark')
    await group(page, 'Movement').getByRole('radio', { name: 'Reduced' }).click()
    assert.equal(await rootHas(page, 'data-motion'), 'reduced')
    const lost = page.locator('[data-settings="not-kept"]')
    await lost.waitFor()
    assert.match((await lost.textContent()) ?? '', /Not kept\. .*for this visit only/)
    assert.equal(await page.getByRole('alert').count(), 0)
    assert.deepEqual(errors, [])
  } finally {
    await done()
  }
})

void test('AC-5 INV-2: a stored theme outside the list behaves as System and appears nowhere in the page', async () => {
  const { page, done } = await openShell(browser, {
    stored: { 'baori.view.theme': 'neon"><b>planted</b>' },
    colorScheme: 'dark',
  })
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await rootHas(page, 'data-theme'), null)
    assert.equal((await page.content()).includes('planted'), false)
    await toSettings(page)
    assert.equal(await checked(page, 'Appearance'), 'system')
  } finally {
    await done()
  }
})

void test('AC-6: an unknown stored movement under a computer asking for reduced motion counts as Like my computer and stays reduced', async () => {
  const { page, done } = await openShell(browser, {
    stored: { 'baori.view.motion': 'sideways' },
    reducedMotion: 'reduce',
    hash: '#settings',
  })
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal((await firstPaint(page)).motion, 'reduced')
    assert.equal(await checked(page, 'Movement'), 'system')
  } finally {
    await done()
  }
})

void test('AC-8: Like my computer follows the computer both ways, and Full beats its request for reduced motion', async () => {
  const { page, done } = await openShell(browser, { hash: '#settings' })
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal(await rootHas(page, 'data-motion'), null)
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.waitForFunction(
      () => document.documentElement.getAttribute('data-motion') === 'reduced',
    )
    await page.emulateMedia({ reducedMotion: 'no-preference' })
    await page.waitForFunction(() => !document.documentElement.hasAttribute('data-motion'))
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await group(page, 'Movement').getByRole('radio', { name: 'Full' }).click()
    await page.waitForFunction(() => !document.documentElement.hasAttribute('data-motion'))
    assert.equal(await stored(page, 'baori.view.motion'), 'full')
    await toLivingView(page)
    const camera = await page
      .locator('.camera')
      .first()
      .evaluate((node) => getComputedStyle(node).transitionDuration)
    assert.notEqual(camera, '0s')
  } finally {
    await done()
  }
})

const reducedStory = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: true })
const REDUCED_CAPTIONS = reducedStory.beats.map(({ caption }) => caption)

void test('AC-7 AC-9 FR-6: Movement Reduced under a computer that allows motion tells every step and word as reduced motion does, with no rise or glide', async () => {
  const { page, done } = await openReplay({
    stored: { 'baori.view.motion': 'reduced' },
    reducedMotion: 'no-preference',
  })
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await rootHas(page, 'data-motion'), 'reduced')
    await onTitle(page, 'run_done', REDUCED_CAPTIONS[0] ?? '')
    const rise = await page
      .locator('[data-stage-card]')
      .first()
      .evaluate((card) => getComputedStyle(card).animationName)
    assert.equal(rise, 'stage-fade')
    await playStory(page)
    await page.clock.runFor(totalOf(reducedStory.beats))
    await captionIs(page, REDUCED_CAPTIONS.at(-1) ?? '')
    const camera = await page
      .locator('[data-scale]')
      .evaluate((view) => getComputedStyle(view).transitionDuration)
    assert.equal(camera, '0s')
  } finally {
    await done()
  }
})

void test('AC-26 FR-16: a story playing when the person goes to Settings is paused there, and still paused at the same point on return', async () => {
  const { page, done } = await openReplay()
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    await page.locator('[data-run="run_done"]').click()
    await page.locator('[data-card="title"]').waitFor()
    await playStory(page)
    await page.clock.runFor(4000)
    await toSettings(page)
    const left = await page.evaluate(() => document.querySelector('[data-caption]')?.textContent)
    await page.clock.runFor(20_000)
    await toLivingView(page)
    assert.equal(await captionOf(page), left)
    await page.getByRole('button', { name: 'Play story' }).waitFor()
    await page.clock.runFor(5000)
    assert.equal(await captionOf(page), left)
  } finally {
    await done()
  }
})

void test('AC-17 AC-19 AC-20 FR-21: Dark, Reduced, 2x and Technical hold after a reload and the header and player bar show the same', async () => {
  const { page, done } = await openReplay({ hash: '#settings' })
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    await group(page, 'Appearance').getByRole('radio', { name: /Dark/ }).click()
    await group(page, 'Movement').getByRole('radio', { name: 'Reduced' }).click()
    await group(page, 'Speed').getByRole('radio', { name: 'Double speed' }).click()
    await group(page, 'Words').getByRole('radio', { name: 'Technical' }).click()
    await page.reload()
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.deepEqual(await firstPaint(page), { theme: 'dark', motion: 'reduced', mounted: false })
    assert.equal(await checked(page, 'Appearance'), 'dark')
    assert.equal(await checked(page, 'Movement'), 'reduced')
    assert.equal(await checked(page, 'Speed'), '2')
    assert.equal(await checked(page, 'Words'), 'technical')
    await toLivingView(page)
    const technical = page.locator('[data-switch="technical"]')
    assert.equal(await technical.getAttribute('aria-pressed'), 'true')
    await technical.click()
    await toSettings(page)
    assert.equal(await checked(page, 'Words'), 'plain')
    await toLivingView(page)
    await page.locator('[data-run="run_done"]').click()
    await page.locator('[data-card="title"]').waitFor()
    const speeds = page.getByRole('group', { name: 'Speed' })
    assert.equal(
      await speeds.getByRole('button', { name: 'Double speed' }).getAttribute('aria-pressed'),
      'true',
    )
    await speeds.getByRole('button', { name: 'Half speed' }).click()
    await toSettings(page)
    assert.equal(await checked(page, 'Speed'), '0.5')
  } finally {
    await done()
  }
})

void test('AC-18 FR-20: Speed changed on Settings during a play is kept, the play keeps its pace, and the player bar shows the new speed', async () => {
  const { page, done } = await openReplay()
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    await page.locator('[data-run="run_done"]').click()
    await page.locator('[data-card="title"]').waitFor()
    await playStory(page)
    for (
      let tries = 0;
      tries < 20 && (await page.locator('[data-speed]').count()) === 0;
      tries += 1
    ) {
      await page.clock.runFor(1000)
    }
    const pace = await page.locator('[data-speed]').textContent()
    await toSettings(page)
    assert.match(
      (await page.locator('.set', { hasText: 'Playback' }).textContent()) ?? '',
      /apply from the next play/,
    )
    await group(page, 'Speed').getByRole('radio', { name: 'Double speed' }).click()
    await page.getByRole('switch', { name: 'Real time' }).press('Space')
    assert.equal(
      await page.getByRole('switch', { name: 'Real time' }).getAttribute('aria-checked'),
      'true',
    )
    await page.getByRole('switch', { name: 'Real time' }).press('Space')
    assert.deepEqual(JSON.parse((await stored(page, 'baori.view.player')) ?? '{}'), {
      speed: 2,
      real: false,
    })
    await toLivingView(page)
    assert.equal(await page.locator('[data-speed]').textContent(), pace)
    assert.equal(
      await page
        .getByRole('group', { name: 'Speed' })
        .getByRole('button', { name: 'Double speed' })
        .getAttribute('aria-pressed'),
      'true',
    )
  } finally {
    await done()
  }
})
