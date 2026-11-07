import assert from 'node:assert/strict'

import type { Page } from 'playwright'

import { measured } from './walk-support.js'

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
  const stage = await page.locator('.stage').boundingBox()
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
]

const TOOLS_AT_HOLD: Readonly<Record<number, readonly string[]>> = { 1920: ['fraud'], 1280: [] }

const assertWhole = (stubs: readonly StubSeen[], width: number): void => {
  for (const stub of stubs.filter(({ stepInView }) => stepInView)) {
    assert.ok(stub.nameInside, `${String(width)}: ${stub.label} name is cut`)
    assert.ok(stub.lineInside, `${String(width)}: ${stub.label} line leaves the stage`)
    assert.equal(stub.hasLock && !stub.lockInside, false, `${String(width)}: ${stub.label} lock`)
  }
}

/** What the hold's frame shows at one width, and that moving to a tool's step shows it whole. */
export const assertHoldStubs = async (page: Page, width: number): Promise<void> => {
  await page.setViewportSize({ width, height: 1080 })
  await measured(page, 'largeRefund')
  assert.equal(await page.locator('.end-tool, .end-channel').count(), 0, 'a line to the edge')
  const stubs = await stubsOnStage(page)
  assert.deepEqual(stubs.map(({ label }) => label).sort(), TOOLS)
  assert.deepEqual(
    stubs.filter(({ stepInView }) => stepInView).map(({ from }) => from),
    TOOLS_AT_HOLD[width],
  )
  assertWhole(stubs, width)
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
