import assert from 'node:assert/strict'

import type { Page } from 'playwright'

import { measured, personClick } from './walk-support.js'

interface Span {
  readonly left: number
  readonly right: number
}

export interface StubSeen {
  readonly label: string
  readonly from: string
  readonly stepInView: boolean
  readonly hasLock: boolean
  readonly nameInside: boolean
  readonly lockInside: boolean
  readonly lineInside: boolean
}

/** Each stub the stage draws, and whether it, and the step it hangs from, sit inside the stage. */
export const stubsOnStage = async (page: Page): Promise<readonly StubSeen[]> => {
  const read = await page.evaluate(() =>
    Array.from(document.querySelectorAll('[data-stub]')).map((stub) => {
      const from = stub.getAttribute('data-from') ?? ''
      const spans: (Span | undefined)[] = []
      for (const part of [
        document.querySelector(`[data-step="${from}"]`),
        stub.querySelector('.end-label'),
        stub.querySelector('.lock'),
        stub.querySelector('.line'),
      ]) {
        const box = part?.getBoundingClientRect()
        spans.push(box === undefined ? undefined : { left: box.left, right: box.right })
      }
      const [step, name, lock, line] = spans
      return {
        label: stub.querySelector('.end-label')?.textContent ?? '',
        from,
        step,
        name,
        lock,
        line,
      }
    }),
  )
  const stage = await page.getByRole('region', { name: 'Diagram', exact: true }).boundingBox()
  assert.ok(stage !== null)
  const inside = (span: Span | undefined): boolean =>
    span !== undefined && span.left >= stage.x && span.right <= stage.x + stage.width
  return read.map(({ label, from, step, name, lock, line }) => ({
    label,
    from,
    hasLock: lock !== undefined,
    stepInView: inside(step),
    nameInside: inside(name),
    lockInside: inside(lock),
    lineInside: inside(line),
  }))
}

export const TOOLS = [
  'issue-refund',
  'lookup-customer',
  'lookup-order',
  'manual-refund',
  'recent-refunds',
  'slack',
  'slack',
]

const assertWhole = (stubs: readonly StubSeen[], width: number): void => {
  for (const stub of stubs.filter(({ stepInView }) => stepInView)) {
    assert.ok(stub.nameInside, `${String(width)}: ${stub.label} name is cut`)
    assert.ok(stub.lineInside, `${String(width)}: ${stub.label} line leaves the stage`)
    assert.equal(stub.hasLock && !stub.lockInside, false, `${String(width)}: ${stub.label} lock`)
  }
}

/** The card names the write at the hold: its tool and its lock, painted, on screen and uncovered. */
const assertCardNamesTheWrite = async (page: Page, width: number): Promise<void> => {
  const tool = page.locator('[data-card="approval"] [data-bound-write] [data-bound-tool]')
  const lock = page
    .locator('[data-card="approval"] [data-bound-write]')
    .getByRole('img', { name: 'Locked write' })
  assert.equal(await tool.textContent(), 'issue-refund', `${String(width)}: the write is unnamed`)
  assert.equal(await lock.locator('[data-lock="body"]').count(), 1, `${String(width)}: no lock`)
  for (const part of [tool, lock]) {
    const box = await part.boundingBox()
    assert.ok(box !== null && box.width > 0 && box.height > 0, `${String(width)}: not painted`)
    assert.ok(box.y >= 0 && box.y + box.height <= 1080, `${String(width)}: off the screen`)
    assert.ok(box.x >= 0 && box.x + box.width <= width, `${String(width)}: off the screen`)
    const onTop = await page.evaluate(
      ({ x, y }) => document.elementFromPoint(x, y)?.closest('[data-bound-write]') !== null,
      { x: box.x + box.width / 2, y: box.y + box.height / 2 },
    )
    assert.ok(onTop, `${String(width)}: covered`)
  }
}

/** What the hold's frame shows at one width, and that moving to a tool's step shows it whole. */
export const assertHoldStubs = async (page: Page, width: number): Promise<void> => {
  await page.setViewportSize({ width, height: 1080 })
  await measured(page, 'largeRefund')
  assert.equal(
    await page.locator('[data-end="tool"], [data-end="channel"]').count(),
    0,
    'a line to the edge',
  )
  const stubs = await stubsOnStage(page)
  assert.deepEqual(stubs.map(({ label }) => label).sort(), TOOLS)
  assertWhole(stubs, width)
  await assertCardNamesTheWrite(page, width)
  await page.locator('[data-step="fraud"]').focus()
  await measured(page, 'fraud')
  const reached = await stubsOnStage(page)
  assert.ok(reached.some(({ from, stepInView }) => from === 'fraud' && stepInView))
  assertWhole(reached, width)
  await page.locator('[data-step="largeRefund"]').focus()
  await measured(page, 'largeRefund')
  const fade = await page.evaluate(
    () =>
      getComputedStyle(document.querySelector('.stage') ?? document.body, '::before')
        .backgroundImage,
  )
  assert.match(fade, /gradient/, `${String(width)}: the cut edge has no fade`)
}

const OFF_CENTRE = [
  ['unlessFraudOk', 'Stop unless it looks clean'],
  ['fourEyes', 'When order total is over 1000'],
] as const

/** A person's click on each step off centre opens it, and one on the approval brings its card back. */
export const assertOffCentreClicks = async (page: Page, width: number): Promise<void> => {
  await page.setViewportSize({ width, height: 1080 })
  await measured(page, 'largeRefund')
  for (const [path, title] of OFF_CENTRE) {
    await personClick(page, path)
    await page.waitForFunction(
      (words) => document.querySelector('.panel-title')?.textContent.startsWith(words),
      title,
      { timeout: 3000 },
    )
    await personClick(page, 'largeRefund')
    await page.locator('[data-card="approval"]').waitFor({ timeout: 3000 })
  }
}
