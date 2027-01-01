import assert from 'node:assert/strict'

import type { Browser, Locator, Page } from 'playwright'

import type { Event } from '@baori/contract'

import { custom, made, stepRef } from '../events-support.js'
import { clocked, heldRow, pendingRow, started, type Opened } from '../page-support.js'
import { answered, toTheCard } from './replay-support.js'

const recalled = (seq: number): Event =>
  custom(seq, 'memory.recalled', {
    step: stepRef('recall-notes', 'memory'),
    memory: `customer-notes-${String(seq)}`,
    verb: 'recall',
    subjectKind: 'customer',
    subjectDigest: 'hmac-sha256:3f2a',
    fields: ['lastTopic', 'contacts'],
    dataClasses: { lastTopic: 'personal' },
    untrusted: ['lastTopic'],
    store: 'fakes',
  })

const searched = (seq: number, last: string): Event =>
  custom(seq, 'knowledge.searched', {
    step: stepRef('policies', 'knowledge'),
    set: 'policies',
    passages: [
      { id: 'refunds.md#refund-policy', version: 'sha256:1', source: 'knowledge/policies' },
      { id: last, version: 'sha256:1', source: 'knowledge/policies' },
    ],
  })

/** The name of the last passage on the Bookshelf, below everything else the shelves hold. */
export const LAST_LINE = 'the-last-passage.md'

/** A run that used its memory and its knowledge and now stands at its approval; each recall is one line more. */
export const shelved = (
  recalls: number,
  shows: Readonly<Record<string, unknown>> = {},
): Event[] => {
  const lines = Array.from({ length: recalls }, (_, at) => recalled(at + 2))
  const at = recalls + 2
  return [
    started(),
    ...lines,
    searched(at, LAST_LINE),
    made(at + 1, {
      type: 'STEP_STARTED',
      stepName: 'largeRefund',
      step: stepRef('largeRefund', 'approval'),
    }),
    custom(at + 2, 'approval.requested', {
      approvalId: 'apr_1',
      step: { ...stepRef('largeRefund', 'approval'), title: 'x' },
      approvers: ['lead'],
      count: 1,
      shows: { amount: 140, ...shows },
      proposed: { amount: 140 },
      canChange: ['amount'],
      expiresAt: Date.now() + 3_600_000,
    }),
  ]
}

/** What the guard sends after the answer, numbered on from the events before. */
export const answeredAfter = (events: readonly Event[]): Event[] =>
  answered.map((event, at) => ({ ...event, seq: events.length + at + 1 }))

/** A live story on fakes that holds at its approval, in a window of this size. */
export const atTheCard = async (
  browser: Browser,
  events: readonly Event[],
  size = { width: 1440, height: 900 },
): Promise<Opened> => {
  const open = await clocked(browser, {
    mode: 'fakes',
    runs: [heldRow],
    approvals: [pendingRow],
    events,
  })
  await open.page.setViewportSize(size)
  await toTheCard(open.page)
  await open.page.clock.runFor(3000)
  return open
}

/** Answers the held card and plays on until the receipt is on the stage. */
export const toTheReceipt = async (
  { page, guard }: Opened,
  events: readonly Event[],
): Promise<void> => {
  await page
    .locator('[data-stage-card]')
    .getByRole('button', { name: 'Approve', exact: true })
    .click()
  await page.clock.runFor(1000)
  guard.set({ approvals: [] })
  for (const event of answeredAfter(events)) guard.push(event)
  const receipt = page.locator('[data-receipt-card]')
  for (let ran = 0; (await receipt.count()) === 0; ran += 250) {
    assert.ok(ran < 30_000, 'the receipt never came')
    await page.clock.runFor(250)
  }
  await page.clock.runFor(1000)
}

export interface Box {
  readonly left: number
  readonly right: number
  readonly top: number
  readonly bottom: number
}

/** The drawn box of one part, at its rest: every animation that runs is brought to its end first. */
export const boxOf = (part: Locator): Promise<Box> =>
  part.evaluate((one) => {
    for (const moving of document.getAnimations())
      if (moving.effect?.getComputedTiming().iterations !== Infinity) moving.finish()
    const { left, right, top, bottom } = one.getBoundingClientRect()
    return { left, right, top, bottom }
  })

/** How far two boxes stand apart, along the side where they are farthest; below zero when they meet. */
export const gapOf = (one: Box, other: Box): number =>
  Math.max(
    other.left - one.right,
    one.left - other.right,
    other.top - one.bottom,
    one.top - other.bottom,
  )

export const within = (inner: Box, outer: Box): boolean =>
  inner.left >= outer.left &&
  inner.right <= outer.right &&
  inner.top >= outer.top &&
  inner.bottom <= outer.bottom

export const hasSize = ({ left, right, top, bottom }: Box): boolean => right > left && bottom > top

export const shelves = (page: Page): Locator => page.locator('[data-shelves]')
