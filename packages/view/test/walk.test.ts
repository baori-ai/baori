import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser, BrowserContext, Page } from 'playwright'

import { startDev, stopLeftovers, type Dev } from '../../../test/cli-harness.js'
import { requireFreshBundle } from './bundle-support.js'
import { playSampled, spaceToPlay } from './story-page-support.js'
import {
  axeViolations,
  technicalView,
  liveWord,
  measured,
  openBrowser,
  outlineOfFocused,
  pressAtStage,
  shootFrames,
  tabTo,
} from './walk-support.js'
import { assertHoldStubs, assertOffCentreClicks, stubsOnStage } from './walk-stubs-support.js'

// The keyboard walk starts a second dev beside the first, so under a loaded full run each wait is given more time
// and each focus move is waited for rather than read at once.
const UNDER_LOAD_MS = 90_000

const focusOn = (target: Page, id: string): Promise<unknown> =>
  target.waitForFunction((wanted) => document.activeElement?.id === wanted, id)

const shots = process.env.BAORI_WALK_SHOTS ?? join(tmpdir(), 'baori-walk-shots')
const THEMES = ['dark', 'light'] as const

let browser: Browser
let dev: Dev
let view = ''
let context: BrowserContext
let page: Page
const foreign: string[] = []

const stage = async (name: string): Promise<void> => {
  for (const colorScheme of THEMES) {
    await page.emulateMedia({ colorScheme })
    const path = join(shots, `${colorScheme}-${name}.png`)
    await page.screenshot({ path })
    assert.ok(existsSync(path))
    assert.deepEqual(await axeViolations(page), [], `${colorScheme} ${name}`)
  }
}

before(async () => {
  requireFreshBundle()
  mkdirSync(shots, { recursive: true })
  browser = await openBrowser()
  dev = startDev({ detached: true })
  await dev.serving()
  view = dev.value(/View: (\S+)/)
  context = await browser.newContext({
    viewport: { width: 1920, height: 1080 },
    deviceScaleFactor: 2,
  })
  await context.addInitScript(technicalView)
  page = await context.newPage()
  page.on('request', (request) => {
    if (!request.url().startsWith(view)) foreign.push(request.url())
  })
})

after(async () => {
  await browser.close()
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('AC-10: the diagram is drawn in under one second of navigation time', async () => {
  await page.goto(view)
  await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
  await page.locator('[data-empty="yes"]').waitFor()
  const spent = await page.evaluate(() => performance.now())
  assert.ok(spent < 1000, `it took ${String(spent)} ms`)
})

void test('AC-9: the empty state passes axe in both themes', async () => {
  await stage('1-empty')
})

void test('AC-8: play holds at the approval on the real page, with the card and its condition', async () => {
  await playSampled(page)
  await page.locator('[data-card="approval"]').waitFor()
  await page.waitForFunction(
    () => document.querySelector<HTMLButtonElement>('.approve')?.disabled === false,
  )
  const step = page.locator('[data-step="largeRefund"]')
  assert.equal(await step.getAttribute('data-status'), 'waiting')
  assert.match((await step.textContent()) ?? '', /when order total is over 100/)
  await liveWord(page, 'The run is holding at the approval.')
})

void test('AC-9: the hold passes axe in both themes', async () => {
  await stage('2-hold')
})

void test('AC-55: the view moving focus to the card heading draws no focus box', async () => {
  await page.locator('[data-step="largeRefund"]').focus()
  await page.keyboard.press('Enter')
  assert.equal(await page.evaluate(() => document.activeElement?.className), 'card-title')
  assert.equal(await outlineOfFocused(page), 'none')
})

const WIDTHS = [1920, 1280] as const

void test('AC-51: with the panel open the hold is centred at a readable size', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: 1080 })
    await page.waitForFunction(() => document.querySelector('.panel') !== null)
    const seen = await measured(page, 'largeRefund')
    assert.ok(Math.abs(seen.aimMiddleX - seen.stageMiddleX) < 2, `${String(width)}: not centred`)
    assert.ok(seen.scale >= 1, `${String(width)}: below readable`)
  }
  await page.setViewportSize({ width: 1920, height: 1080 })
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

void test('AC-55: at the hold the card names the write with its lock and tool, and no tool line leaves the stage', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  for (const width of WIDTHS) await assertHoldStubs(page, width)
  await page.setViewportSize({ width: 1920, height: 1080 })
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

for (const reducedMotion of ['reduce', 'no-preference'] as const) {
  void test(`FR-32: with the panel open a plain click on a step off centre opens it, motion ${reducedMotion}`, async () => {
    await page.emulateMedia({ reducedMotion })
    for (const width of WIDTHS) await assertOffCentreClicks(page, width)
    await page.setViewportSize({ width: 1920, height: 1080 })
    await page.emulateMedia({ reducedMotion: 'no-preference' })
  })
}

void test('FR-56: at 1024 wide with the card open the page does not scroll and the hold stays usable', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize({ width: 1024, height: 768 })
  const seen = await measured(page, 'largeRefund')
  assert.equal(seen.pageScrolls, false)
  assert.ok(seen.aimInside, 'the approval is off the stage')
  assert.ok(seen.scale >= 1)
  const approve = await page.getByRole('button', { name: 'Approve', exact: true }).boundingBox()
  assert.ok(approve !== null && approve.x + approve.width <= 1024)
  await page.setViewportSize({ width: 1920, height: 1080 })
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

void test('AC-52: keyboard and pointer reach what sits off the stage', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const output = await measured(page, 'output')
  assert.equal(output.aimInside, false)
  await page.locator('[data-step="output"]').focus()
  assert.equal((await measured(page, 'output')).aimInside, true)
  await page.locator('[data-step="largeRefund"]').focus()
  const before = await measured(page, 'largeRefund')
  await page.keyboard.press('ArrowRight')
  const arrowed = await measured(page, 'largeRefund')
  assert.ok(arrowed.aimMiddleX < before.aimMiddleX, 'the arrow key moved nothing')
  await pressAtStage(page, -200)
  const pulled = await measured(page, 'largeRefund')
  assert.ok(pulled.aimMiddleX < arrowed.aimMiddleX, 'the drag moved nothing')
  assert.equal(await page.locator('[data-card="approval"]').count(), 1)
  await page.locator('[data-step="largeRefund"]').focus()
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

void test('AC-50: with the panel closed the whole drawing fits inside its padding', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.keyboard.press('Escape')
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: 1080 })
    await page.waitForFunction(() => document.querySelector('.panel') === null)
    const seen = await measured(page, 'output')
    assert.ok(seen.drawingInside, `${String(width)}: the drawing is cut`)
    assert.ok(
      (await page.locator('[data-end="tool"]').count()) > 0,
      'AC-55: tools left the right edge',
    )
    assert.equal((await stubsOnStage(page)).length, 0, 'AC-55: a stub with the panel closed')
  }
  await page.setViewportSize({ width: 1920, height: 1080 })
  await page.locator('[data-step="largeRefund"]').click({ force: true })
  await page.locator('[data-card="approval"]').waitFor()
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

void test('AC-47: the hold is shot in both themes, at both widths, panel open and closed', async () => {
  await shootFrames(page, shots, 'hold')
  await page.locator('[data-card="approval"]').waitFor()
})

void test('AC-9: under reduced motion no animation runs and the hold stays legible', async () => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const running = await page.evaluate(
    () => document.getAnimations().filter((animation) => animation.playState === 'running').length,
  )
  assert.equal(running, 0)
  assert.match((await page.locator('[data-step="largeRefund"]').textContent()) ?? '', /waiting/)
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})

void test('FR-53: the real guard refusing an amount reads as the rule, with no prefix or id', async () => {
  await page.getByLabel('Your name in approvers.json').fill('sara')
  await page.getByLabel('Change amount').fill('99999')
  await page.getByRole('button', { name: 'Approve', exact: true }).click()
  await page.locator('[data-refused]').waitFor()
  const said = (await page.locator('[data-refused]').textContent()) ?? ''
  assert.match(said, /^a change must keep a number between zero and what was proposed/)
  assert.match(said, /not 99999/)
  assert.doesNotMatch(said, /answering|apr_/)
  assert.equal(await page.getByLabel('Change amount').inputValue(), '99999')
  await page.getByRole('button', { name: 'Read the values again' }).click()
  await page.waitForFunction(() => document.querySelector('[data-refused]') === null)
})

void test('AC-8: approving with a changed amount finishes, with proposed and approved side by side', async () => {
  await page.getByLabel('Change amount').fill('120')
  await page.getByRole('button', { name: 'Approve', exact: true }).click()
  await liveWord(page, 'The run finished.')
  assert.equal(await page.locator('[data-proposed="amount"]').textContent(), '140')
  assert.equal(await page.locator('[data-approved="amount"]').textContent(), '120')
  await page.locator('[data-rail="runs"] [data-state="completed"]').waitFor()
})

void test('AC-9: the finish passes axe in both themes', async () => {
  await stage('3-finish')
})

void test('AC-47: the finish is shot in both themes, at both widths, panel open and closed', async () => {
  await shootFrames(page, shots, 'finish')
})

void test('AC-9: explain mode passes axe in both themes', async () => {
  await page.getByRole('button', { name: 'Explain', exact: true }).click()
  await page.locator('[data-explain]').waitFor()
  await stage('4-explain')
  await page.getByRole('button', { name: 'Explain', exact: true }).click()
})

const playAndApprove = async (amount: string): Promise<void> => {
  await playSampled(page)
  await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
  assert.equal(await page.locator('[data-card="approval"]').count(), 1)
  await page.getByLabel('Change amount').fill(amount)
  await page.getByRole('button', { name: 'Approve', exact: true }).click()
  await page.locator('[data-card="answered"]').waitFor()
}

for (const [order, proposed, amount] of [
  ['A-1003', '150', '120'],
  ['A-1004', '180', '120'],
  ['A-1005', '220', '120'],
] as const) {
  void test(`AC-48: another Play refunds a fresh order, ${order}, and the same answer lands`, async () => {
    await playAndApprove(amount)
    await liveWord(page, 'The run finished.')
    assert.equal(await page.locator('[data-proposed="amount"]').textContent(), proposed)
    assert.equal(await page.locator('[data-approved="amount"]').textContent(), amount)
  })
}

void test('AC-49: when the samples run out the failure line teaches the rule and the restart', async () => {
  await playAndApprove('120')
  await liveWord(page, 'The run failed.')
  const line = (await page.locator('[data-notice]:not([data-controls] *)').textContent()) ?? ''
  assert.match(line, /already done once for order A-1001/)
  assert.match(line, /unique rule on issue-refund/)
  assert.match(line, /removing storage\/baori\.db resets it/)
  assert.equal(await page.locator('[data-done]').count(), 0)
  assert.equal(await page.locator('[data-run-ended]').count(), 1)
  const intoWrite = page.locator('[data-edge="refund>tool:issue-refund"]')
  assert.equal(await intoWrite.getAttribute('data-line'), 'dashed')
  await stage('5-failed')
})

void test('AC-14: the walk loaded nothing from another host', () => {
  assert.deepEqual(foreign, [])
})

void test('AC-8: the flow is done once by keyboard alone', async () => {
  const second = startDev({ detached: true })
  await second.serving()
  const keyboard = await browser.newPage({ viewport: { width: 1600, height: 960 } })
  keyboard.setDefaultTimeout(UNDER_LOAD_MS)
  await keyboard.addInitScript(technicalView)
  try {
    await keyboard.goto(second.value(/View: (\S+)/))
    await spaceToPlay(keyboard)
    await keyboard.locator('[data-card="approval"]').waitFor()
    await keyboard.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
    await keyboard.keyboard.press('Tab')
    assert.equal(await outlineOfFocused(keyboard), 'solid', 'AC-55: keyboard focus is hidden')
    await tabTo(keyboard, 'change-amount')
    await keyboard.keyboard.press('ControlOrMeta+a')
    await keyboard.keyboard.type('110')
    await keyboard.keyboard.press('Tab')
    await focusOn(keyboard, 'answer-comment')
    await keyboard.keyboard.type('Partial refund')
    await keyboard.keyboard.press('Tab')
    await focusOn(keyboard, 'answer-by')
    await keyboard.keyboard.type('sara')
    await keyboard.keyboard.press('Tab')
    await keyboard.waitForFunction(() => document.activeElement?.textContent === 'Approve')
    await keyboard.keyboard.press('Enter')
    await liveWord(keyboard, 'The run finished.')
    assert.equal(await keyboard.locator('[data-approved="amount"]').textContent(), '110')
    assert.match(
      (await keyboard.locator('[data-card="answered"]').textContent()) ?? '',
      /Partial refund/,
    )
    await keyboard.keyboard.press('Escape')
    await keyboard.waitForFunction(() => document.querySelectorAll('[data-card]').length === 0)
    await keyboard.waitForFunction(
      () => document.activeElement?.getAttribute('data-step') === 'largeRefund',
    )
  } finally {
    await keyboard.close()
    process.kill(-(second.child.pid ?? 0), 'SIGINT')
    await second.ended
  }
})

void test('AC-38: with no Chromium the walk fails with one sentence naming the install, and nothing skips', async () => {
  await assert.rejects(openBrowser({ executablePath: '/nonexistent/chromium' }), {
    message: 'Chromium is not installed for the walk: run npx playwright install chromium',
  })
})
