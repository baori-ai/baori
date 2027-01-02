import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, opened, pendingRow, plan, pickRun } from './page-support.js'
import { held, toTheCard } from './story/replay-support.js'
import { captionIs, onTitle, settled } from './story-page-support.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { axeViolations, openBrowser } from './walk-support.js'
import { tokenValue } from './tokens-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })
const TITLE = story.beats[0]?.caption ?? ''
const IDLE = Number.parseFloat(tokenValue('--duration-idle'))
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openReplay = async (): Promise<Awaited<ReturnType<typeof clocked>>> => {
  const open = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  await onTitle(open.page, 'run_done', TITLE)
  await open.page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
  return open
}

const presenting = (page: Page): Promise<number> => page.locator('[data-presenting]').count()

const ratioOf = (page: Page): Promise<number> =>
  page.getByRole('main').evaluate((main) => {
    const { width, height } = main.getBoundingClientRect()
    return width / height
  })

void test('AC-14: F presents the story 16:9 on black, the bar fades when idle and Escape leaves', async () => {
  const { page, done } = await openReplay()
  try {
    await page.keyboard.press('f')
    assert.equal(await presenting(page), 1)
    assert.equal(await page.locator('[data-picker="yes"]').isVisible(), false)
    assert.equal(await page.locator('[data-header]').isVisible(), false)
    assert.ok(Math.abs((await ratioOf(page)) - 16 / 9) < 0.01)
    assert.equal(
      await page.locator('[data-app]').evaluate((app) => getComputedStyle(app).backgroundColor),
      'rgb(0, 0, 0)',
    )
    await page.clock.runFor(IDLE + 50)
    await page.locator('[data-app][data-idle]').waitFor()
    await page.waitForFunction(
      () => getComputedStyle(document.querySelector('.player') ?? document.body).opacity === '0',
    )
    await page.mouse.move(40, 40)
    await page.locator('[data-app]:not([data-idle])').waitFor()
    await page.keyboard.press('Escape')
    assert.equal(await presenting(page), 0)
    assert.equal(await page.locator('[data-picker="yes"]').isVisible(), true)
  } finally {
    await done()
  }
})

const presenterButton = (page: Page) =>
  page.getByRole('button', { name: 'Presenter mode', exact: true })

/** Everything Tab reaches in one full cycle: whether it sits in the player, and its own words. */
const tabCycle = async (page: Page): Promise<readonly string[]> => {
  const reached: string[] = []
  for (let at = 0; at < 60; at += 1) {
    await page.keyboard.press('Tab')
    const held = await page.evaluate(() => {
      const active = document.activeElement
      if (active === null || active === document.body) return ''
      const place = active.closest('.player') === null ? 'outside' : 'player'
      return `${place}: ${active.getAttribute('aria-label') ?? active.textContent}`
    })
    if (held !== '' && held === reached[0]) return reached
    if (held !== '') reached.push(held)
  }
  throw new Error(`Tab never came round: ${reached.join(', ')}`)
}

// @obligation AC-126
for (const width of [1440, 1024]) {
  void test(`AC-5: presenter mode takes the sidebar away and Tab stays in the player (${String(width)})`, async () => {
    const { page, done } = await openReplay()
    try {
      await page.setViewportSize({ width, height: 900 })
      await page.keyboard.press('ArrowRight')
      await captionIs(page, story.beats[1]?.caption ?? '')
      await page.locator('[data-sidebar]').getByRole('link', { name: 'Living view' }).focus()
      await presenterButton(page).evaluate((button) => {
        ;(button as HTMLButtonElement).click()
      })
      assert.equal(await presenting(page), 1)
      assert.equal(await page.locator('[data-sidebar]').count(), 0)
      assert.equal((await page.locator('[data-app]').boundingBox())?.x, 0)
      assert.equal((await page.getByRole('main').boundingBox())?.x, 0)
      assert.equal(
        await presenterButton(page).evaluate((button) => button === document.activeElement),
        true,
        'the focus of the sidebar moved to the presenter button',
      )
      const reached = await tabCycle(page)
      assert.ok(reached.length > 3)
      assert.deepEqual(
        reached.filter((held) => !held.startsWith('player: ')),
        [],
      )
      await page.keyboard.press('Escape')
      await page.locator('[data-sidebar]').waitFor()
      assert.equal(await presenting(page), 0)
      await captionIs(page, story.beats[1]?.caption ?? '')
    } finally {
      await done()
    }
  })
}

const WINDOWS = [
  { shape: 'usual', width: 1440, height: 900 },
  { shape: 'smaller', width: 1024, height: 900 },
  { shape: 'wide and low', width: 1600, height: 480 },
  { shape: 'tall and narrow', width: 600, height: 1200 },
]

/** How far a stage is past each edge of its window, in pixels; below zero is inside. */
const pastTheWindow = (page: Page) =>
  page.getByRole('main').evaluate((main) => {
    const { left, top, right, bottom, width, height } = main.getBoundingClientRect()
    const past = [-left, -top, right - innerWidth, bottom - innerHeight]
    return { past, sized: width > 0 && height > 0 }
  })

for (const { shape, width, height } of WINDOWS) {
  void test(`AC-125: in a ${shape} window presenter mode shows the whole stage (${String(width)} x ${String(height)})`, async () => {
    const { page, done } = await openReplay()
    try {
      await page.setViewportSize({ width, height })
      await page.keyboard.press('f')
      assert.equal(await presenting(page), 1)
      const { past, sized } = await pastTheWindow(page)
      assert.ok(sized, 'the stage has a size')
      assert.deepEqual(
        past.filter((by) => by > 1),
        [],
        `left, top, right, bottom: ${past.join(', ')}`,
      )
    } finally {
      await done()
    }
  })
}

void test('AC-6: with full screen refused the sidebar is still away and axe finds nothing', async () => {
  const { page, done } = await opened(browser, { runs: [finishedRow], events: refundEvents() })
  try {
    await onTitle(page, 'run_done', TITLE)
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    await page.evaluate(() => {
      document.documentElement.requestFullscreen = () => Promise.reject(new TypeError('no'))
    })
    await page.keyboard.press('f')
    assert.equal(await presenting(page), 1)
    assert.equal(await page.evaluate(() => document.fullscreenElement), null)
    assert.equal(await page.locator('[data-sidebar]').count(), 0)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-14: the Presenter mode button presents and says it is pressed', async () => {
  const { page, done } = await openReplay()
  try {
    await page.getByRole('button', { name: 'Presenter mode', exact: true }).click()
    assert.equal(await presenting(page), 1)
    assert.equal(
      await page.getByRole('button', { name: 'Presenter mode' }).getAttribute('aria-pressed'),
      'true',
    )
    await page.getByRole('button', { name: 'Presenter mode', exact: true }).click()
    assert.equal(await presenting(page), 0)
  } finally {
    await done()
  }
})

void test('AC-8: a live story has no player bar, and F still presents it', async () => {
  const { page, done } = await clocked(browser, {
    mode: 'fakes',
    runs: [heldRow],
    approvals: [pendingRow],
    events: held,
  })
  try {
    await pickRun(page, 'run_fake')
    await toTheCard(page)
    await settled(page)
    assert.equal(await page.getByRole('region', { name: 'Story player' }).count(), 0)
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    await page.keyboard.press('f')
    assert.equal(await presenting(page), 1)
  } finally {
    await done()
  }
})

void test('in the built bundle the bar stays until the idle time has passed, in whichever unit the styles write it', async () => {
  const { page, done } = await openReplay()
  try {
    await page.keyboard.press('f')
    assert.equal(await presenting(page), 1)
    await page.clock.runFor(IDLE / 4)
    assert.equal(await page.locator('[data-app][data-idle]').count(), 0)
    await page.clock.runFor(IDLE)
    await page.locator('[data-app][data-idle]').waitFor()
  } finally {
    await done()
  }
})

void test('AC-17: the player and presenter mode pass axe in both themes', async () => {
  const { page, done } = await opened(browser, { runs: [finishedRow], events: refundEvents() })
  try {
    await onTitle(page, 'run_done', TITLE)
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    await page.keyboard.press('ArrowRight')
    await captionIs(page, story.beats[1]?.caption ?? '')
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      assert.deepEqual(await axeViolations(page), [], colorScheme)
    }
    await page.keyboard.press('f')
    assert.deepEqual(await axeViolations(page), [], 'presenting')
  } finally {
    await done()
  }
})
