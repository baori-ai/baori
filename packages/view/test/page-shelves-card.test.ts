import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'
import { expect } from 'playwright/test'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { emulateMotion } from './console-support.js'
import { answerPosts, clocked, heldRow, plan, type Opened } from './page-support.js'
import { blurFocus, onTitle, settled } from './story-page-support.js'
import { HANG_LIMIT_MS, playsUntil } from './story/clock-support.js'
import { approves, held } from './story/replay-support.js'
import {
  answeredAfter,
  atTheCard,
  boxOf,
  gapOf,
  hasSize,
  LAST_LINE,
  shelved,
  shelves,
  toTheReceipt,
  within,
  type Box,
} from './story/shelves-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const PHONE = { width: 390, height: 844 }
const WIDE = { width: 1440, height: 900 }
const CLEAR = 8

const room = (page: Page): Locator => page.locator('[data-stage-room]')
const decision = (page: Page): Locator => page.getByRole('group', { name: 'The decision' })
const ending = (page: Page): Locator => page.getByRole('group', { name: 'The ending' })
const shelf = (page: Page, name: string): Locator => page.getByRole('region', { name, exact: true })

/** Every box has a size, is inside the stage and keeps clear of each of the others. */
const standApart = async (page: Page, parts: readonly Locator[]): Promise<readonly Box[]> => {
  const stage = await boxOf(room(page))
  const boxes: Box[] = []
  for (const part of parts) boxes.push(await boxOf(part))
  for (const [at, box] of boxes.entries()) {
    assert.ok(hasSize(box), `box ${String(at)} has a size`)
    assert.ok(within(box, stage), `box ${String(at)} is inside the stage`)
    for (const other of boxes.slice(at + 1))
      assert.ok(gapOf(box, other) >= CLEAR, `a gap of ${String(gapOf(box, other))}`)
  }
  return boxes
}

const bothShelves = (page: Page): readonly Locator[] => [
  shelf(page, 'Notebook'),
  shelf(page, 'Bookshelf'),
]

/** The stamp of the answer, held on the card: the story stands at the beat where it lands. */
const toTheStamp = async (open: Opened, events: ReturnType<typeof shelved>) => {
  const { page, guard } = open
  await approves(open)
  for (const event of answeredAfter(events)) guard.push(event)
  const stamp = page.locator('[data-stamp]')
  await playsUntil(page, stamp, { never: 'the stamp never landed', step: 100 })
  return stamp
}

void test('AC-51: at 1440 x 900 the waiting card, the Notebook and the Bookshelf stand apart and nothing dims the shelves', async () => {
  const events = shelved(2)
  const open = await atTheCard(browser, events)
  const { page, done } = open
  try {
    const [card] = await standApart(page, [decision(page), ...bothShelves(page)])
    const beside = await boxOf(shelves(page))
    assert.ok(card !== undefined && card.right < beside.left, 'the card is to the left')
    assert.ok(gapOf(await boxOf(page.locator('[data-scrim]')), beside) >= 0, 'no scrim on them')
    for (const pill of ['[data-speed]', '[data-cost]'])
      assert.ok(gapOf(await boxOf(page.locator(pill)), beside) >= 0, `${pill} is off the shelves`)
    const stamp = await toTheStamp(open, events)
    await standApart(page, [stamp, ...bothShelves(page)])
  } finally {
    await done()
  }
})

void test('AC-52: at the end the receipt, the Notebook and the Bookshelf stand apart', async () => {
  const events = shelved(2)
  const open = await atTheCard(browser, events)
  try {
    await toTheReceipt(open, events)
    await standApart(open.page, [ending(open.page), ...bothShelves(open.page)])
  } finally {
    await open.done()
  }
})

for (const size of [WIDE, PHONE]) {
  void test(`AC-53: with no shelves the card stands at the right edge as before (${String(size.width)})`, async () => {
    const { page, done } = await atTheCard(browser, held, size)
    try {
      assert.equal(await shelves(page).count(), 0)
      const stage = await boxOf(room(page))
      const card = await boxOf(page.locator('[data-stage-card]'))
      const across = stage.right - stage.left
      assert.ok(Math.abs(stage.right - card.right - 32) < 1, 'its gap to the edge')
      assert.ok(Math.abs(card.right - card.left - Math.min(544, across * 0.56)) < 1, 'its width')
      const middle = (card.top + card.bottom) / 2 - (stage.top + stage.bottom) / 2
      assert.ok(Math.abs(middle) < 1, 'the middle of the stage')
    } finally {
      await done()
    }
  })
}

/** A stage of 700 pixels in a window of 1440: a narrow column of a wide page. */
const narrowed = async (page: Page): Promise<void> => {
  await page.addStyleTag({ content: '.stage-room { max-inline-size: 700px; }' })
}

const small = [
  { name: 'a small window', size: PHONE, make: () => Promise.resolve() },
  { name: 'a narrow stage in a wide window', size: WIDE, make: narrowed },
]

const longShows = Object.fromEntries(
  Array.from({ length: 12 }, (_, at) => [`fact ${String(at + 1)}`, `value ${String(at + 1)}`]),
)

/** Brings the end of a box into sight with the End key alone, and waits until its last part is inside. */
const scrolledToEnd = async (page: Page, box: Locator, last: Locator): Promise<void> => {
  await page.keyboard.press('End')
  await expect
    .poll(async () => within(await boxOf(last), await boxOf(box)), { timeout: HANG_LIMIT_MS })
    .toBe(true)
}

/** Presses Tab until the box has focus. */
const tabOnto = async (page: Page, box: Locator): Promise<void> => {
  for (let at = 0; !(await box.evaluate((one) => one === document.activeElement)); at += 1) {
    assert.ok(at < 60, 'Tab never reached the box')
    await page.keyboard.press('Tab')
  }
}

const lastLine = (page: Page): Locator => shelves(page).getByText(LAST_LINE, { exact: true })

/** The last row of the receipt, which is its real time. */
const lastRow = (page: Page): Locator => ending(page).locator('dt:text-is("Real time") + dd')

const upperAndLower = async (page: Page, card: Locator): Promise<void> => {
  const [upper, lower] = await standApart(page, [card, shelves(page)])
  assert.ok(upper !== undefined && lower !== undefined && upper.bottom < lower.top)
}

for (const { name, size, make } of small) {
  void test(`AC-145: in ${name} the card stands over the shelves, and the approval can be answered`, async () => {
    const events = shelved(8, longShows)
    const open = await atTheCard(browser, events, size)
    const { page, guard, done } = open
    try {
      await make(page)
      await upperAndLower(page, decision(page))
      const buttons = await room(page).getByRole('button').allTextContents()
      assert.deepEqual(
        buttons.filter((words) => /shel|notebook|open|close/iu.test(words)),
        [],
      )
      await toTheReceipt(open, events)
      assert.equal(answerPosts(guard), 1)
      await upperAndLower(page, ending(page))
      await tabOnto(page, ending(page))
      await scrolledToEnd(page, ending(page), lastRow(page))
    } finally {
      await done()
    }
  })
}

for (const size of [WIDE, PHONE]) {
  void test(`AC-55: with the keyboard alone the shelves and a long card scroll to their last line (${String(size.width)})`, async () => {
    const { page, done } = await atTheCard(browser, shelved(8, longShows), size)
    try {
      const approve = decision(page).getByRole('button', { name: 'Approve', exact: true })
      assert.ok(!within(await boxOf(approve), await boxOf(decision(page))), 'the card is long')
      await tabOnto(page, decision(page))
      await scrolledToEnd(page, decision(page), approve)
      const named = shelf(page, 'What this run noted and looked up')
      assert.ok(!within(await boxOf(lastLine(page)), await boxOf(named)), 'the shelves are long')
      await tabOnto(page, named)
      await scrolledToEnd(page, named, lastLine(page))
    } finally {
      await done()
    }
  })

  void test(`AC-56: axe finds nothing with the card and the shelves on the stage, in both themes (${String(size.width)})`, async () => {
    const { page, done } = await atTheCard(browser, shelved(8, longShows), size)
    try {
      await page.clock.resume()
      await emulateMotion(page, 'reduce')
      for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme })
        assert.deepEqual(await axeViolations(page), [], colorScheme)
      }
    } finally {
      await done()
    }
  })
}

const STORED = shelved(12)
const storedEvents = [...STORED, ...answeredAfter(STORED)]
const TITLE =
  buildStory(plan, storedEvents, { pace: PACES.normal, reduced: false }).beats[0]?.caption ?? ''

/**
 * A stored story that opens presenter mode in its window: a test browser takes a while to move into the full screen,
 * and takes no wheel and no finger until it has.
 */
const onTheBigScreen = async (): Promise<Opened> => {
  const row = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }
  const open = await clocked(browser, { mode: 'fakes', runs: [row], events: storedEvents })
  await onTitle(open.page, 'run_done', TITLE)
  await open.page.evaluate(() => {
    document.documentElement.requestFullscreen = () => Promise.reject(new TypeError('no'))
  })
  return open
}

/**
 * One stroke of a finger from a point straight up. Each touch is sent by hand, since Chrome's own scroll gesture
 * sends no move between its first and its last touch on Linux, so nothing scrolls there.
 */
const strokeUp = async (page: Page, { x, y }: { x: number; y: number }): Promise<void> => {
  const session = await page.context().newCDPSession(page)
  await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
  for (let up = 10; up <= 250; up += 10)
    await session.send('Input.dispatchTouchEvent', {
      type: 'touchMove',
      touchPoints: [{ x, y: y - up }],
    })
  await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await session.detach()
}

/** One turn of the mouse wheel over the middle of the shelves, or one stroke of a finger up over them. */
const strokeOver = async (page: Page, by: 'mouse' | 'touch'): Promise<void> => {
  const { left, top, right, bottom } = await boxOf(shelves(page))
  const at = { x: (left + right) / 2, y: (top + bottom) / 2 }
  if (by === 'mouse') {
    await page.mouse.move(at.x, at.y)
    await settled(page)
    await page.mouse.wheel(0, 300)
    return
  }
  await strokeUp(page, at)
}

/** Scrolls the shelves with the mouse or a finger until they go no further. */
const scrolledBy = async (page: Page, by: 'mouse' | 'touch'): Promise<void> => {
  const atEnd = (): Promise<boolean> =>
    shelves(page).evaluate((box) => box.scrollTop + box.clientHeight >= box.scrollHeight - 1)
  const end = performance.now() + HANG_LIMIT_MS
  while (!(await atEnd())) {
    assert.ok(performance.now() < end, `the shelves do not scroll by ${by}`)
    await strokeOver(page, by)
  }
}

for (const by of ['mouse', 'touch'] as const) {
  void test(`AC-146: on the big screen the shelves of a stored story scroll by ${by}, and Tab stays in the player`, async () => {
    const { page, done } = await onTheBigScreen()
    try {
      await blurFocus(page)
      await page.keyboard.press('d')
      await page.keyboard.press('f')
      await page.locator('[data-presenting]').waitFor()
      await shelves(page).waitFor()
      assert.ok(!within(await boxOf(lastLine(page)), await boxOf(shelves(page))), 'they are long')
      await scrolledBy(page, by)
      const last = await boxOf(lastLine(page))
      assert.ok(within(last, await boxOf(shelves(page))))
      const player = await boxOf(page.getByRole('region', { name: 'Story player' }))
      assert.ok(gapOf(last, player) >= 0, 'the player does not cover the last line')
      for (let at = 0; at < 20; at += 1) {
        await page.keyboard.press('Tab')
        assert.ok(
          await page.evaluate(
            () =>
              document.activeElement === document.body ||
              document.activeElement?.closest('.player') !== null,
          ),
          'Tab stays in the player',
        )
      }
    } finally {
      await done()
    }
  })
}
