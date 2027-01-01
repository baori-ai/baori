import assert from 'node:assert/strict'

import type { Locator, Page, Request } from 'playwright'
import { expect } from 'playwright/test'

/** Stops a test that would hang. It is real time, and far past what the slowest machine needs. */
export const HANG_LIMIT_MS = 30_000

/** How long a part gets to land in real time before the story's clock moves another step. */
const LANDING_MS = 25

const unanswered = new WeakMap<Page, Set<Request>>()

/** What a page asked and has no answer to yet, from the first look on. An event stream is never done, so it is left out. */
const openReads = (page: Page): ReadonlySet<Request> => {
  const known = unanswered.get(page)
  if (known !== undefined) return known
  const reads = new Set<Request>()
  const ended = (request: Request): void => {
    reads.delete(request)
  }
  page.on('request', (request) => {
    if (!new URL(request.url()).pathname.endsWith('/events')) reads.add(request)
  })
  page.on('requestfinished', ended)
  page.on('requestfailed', ended)
  unanswered.set(page, reads)
  return reads
}

/**
 * Moves the story's clock once the page has every answer it asked for. The page reads its lists again every 2 seconds
 * of that clock, so a clock that runs ahead queues more reads than a slow guard can answer.
 */
export const runsFor = async (page: Page, step: number): Promise<void> => {
  const reads = openReads(page)
  await expect.poll(() => reads.size, { timeout: HANG_LIMIT_MS, intervals: [10] }).toBe(0)
  await page.clock.runFor(step)
}

/** The count decides after the short wait, so a closed page or a broken selector still fails at once. */
const lands = (part: Locator): Promise<boolean> =>
  expect(part)
    .not.toHaveCount(0, { timeout: LANDING_MS })
    .then(
      () => true,
      async () => (await part.count()) > 0,
    )

interface Going {
  /** What a failure says when the part never comes. */
  readonly never: string
  /** How far the story's clock moves at a time, in milliseconds. */
  readonly step: number
}

/**
 * Moves the story on until a part is on the page. What the guard sends lands in real time, so no count of steps of the
 * story's own clock says that it will not come any more.
 */
export const playsUntil = async (
  page: Page,
  part: Locator,
  { never, step }: Going,
): Promise<void> => {
  const end = performance.now() + HANG_LIMIT_MS
  while (!(await lands(part))) {
    assert.ok(performance.now() < end, never)
    await runsFor(page, step)
  }
}
