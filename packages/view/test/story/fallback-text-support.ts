import assert from 'node:assert/strict'

import type { Browser, Page } from 'playwright'

import type { Plan } from '@baori/contract'

import { recorded } from '../events-support.js'
import { plan } from '../page-support.js'
import { allUntrusted, checkAll } from './step-box-support.js'

/** A text of a step box whose fallback took over: how much of it is cut, how far it is past the box, and its size. */
interface BoxText {
  readonly part: string
  readonly cut: number
  readonly past: number
  readonly size: string
}

const textsIn = (page: Page): Promise<readonly BoxText[]> =>
  page
    .locator('[data-step]:has([data-journey="fallback"])')
    .locator('[data-journey], [data-journey-chip], [data-untrusted-mark="journey"]')
    .evaluateAll((texts) =>
      texts.map((text) => {
        const box = (text.closest('[data-step]') ?? text).getBoundingClientRect()
        const own = text.getBoundingClientRect()
        return {
          part: text.getAttribute('data-journey') ?? 'mark',
          cut: Math.max(text.scrollHeight - text.clientHeight, text.scrollWidth - text.clientWidth),
          past: Math.max(
            box.left - own.left,
            own.right - box.right,
            box.top - own.top,
            own.bottom - box.bottom,
          ),
          size: getComputedStyle(text).fontSize,
        }
      }),
    )

/** A browser rounds the two heights of a text apart, so a text may look one pixel cut. A line is at least 14. */
const ROUNDING = { fallback: 0, other: 1 }

const whole = ({ part, cut, past }: BoxText): boolean =>
  past <= 0 && cut <= (part === 'fallback' ? ROUNDING.fallback : ROUNDING.other)

/** The Fallback text, the title, the status and the mark of a box are whole, in the sizes they always had. */
const fallbackHolds = async (page: Page, caption: string): Promise<number> => {
  const texts = await textsIn(page)
  assert.deepEqual(
    texts.filter((text) => !whole(text)),
    [],
    caption,
  )
  const sizes = new Set(texts.map(({ part, size }) => `${part} ${size}`))
  const expected = texts.length === 0 ? [] : ['fallback 12px', 'mark 12px', 'title 14px']
  assert.deepEqual([...sizes].sort(), expected)
  assert.equal(texts.length % 4, 0, 'each box has a Fallback text, a title, a status and a mark')
  return texts.length / 4
}

/** The longest title of a fallback in the examples: the refund agent is the only one that has any. */
const LONGEST = plan.steps
  .flatMap(({ orUse }) => (orUse?.title === undefined ? [] : [orUse.title]))
  .reduce((one, other) => (other.length > one.length ? other : one))

/** A title that takes four lines. */
const FOUR_LINES = 'Ask a colleague of the finance team to pay this refund by hand'

/** The refund plan with another title on the fallback that takes over in the recorded run. */
export const withFallback = (title: string): Plan => ({
  ...plan,
  steps: plan.steps.map((step) =>
    step.id === 'refund' && step.orUse !== undefined
      ? { ...step, orUse: { ...step.orUse, title } }
      : step,
  ) as Plan['steps'],
})

/** In one browser, live and in the saved file, each Fallback text lies whole in its box with everything beside it. */
export const fallbacksHold = (browser: Browser): Promise<void> =>
  checkAll(
    browser,
    [LONGEST, FOUR_LINES].map((title) => ({
      events: allUntrusted(recorded('events-fallback.jsonl')),
      drawn: withFallback(title),
      holds: fallbackHolds,
      least: 1,
    })),
  )
