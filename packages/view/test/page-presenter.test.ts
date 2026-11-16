import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import { asked, clocked, heldRow, opened, pendingRow, plan, started } from './page-support.js'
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
    assert.equal(await page.getByRole('navigation', { name: 'Agents and runs' }).isVisible(), false)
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
    assert.equal(await page.getByRole('navigation', { name: 'Agents and runs' }).isVisible(), true)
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
    events: [started(), asked(3)],
  })
  try {
    await page.locator('[data-run="run_fake"]').click()
    await page.clock.runFor(3000)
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
