import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import type { Browser, Page } from 'playwright'

import type { Event } from '@baori/contract'

import { buildStory } from '../../src/state/story/story.js'
import { PACES } from '../../src/state/story/timing.js'
import { recorded, refundEvents } from '../events-support.js'
import { heldRow, opened, plan } from '../page-support.js'
import { captionIs, onTitle } from '../story-page-support.js'

/** A mark of a step box that is not wholly inside it, by how many pixels at most and how much of its words is cut. */
interface Outside {
  readonly step: string
  readonly mark: string
  readonly past: number
  readonly cut: number
}

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

/** Every step reads untrusted text here, so each size of box has to hold the mark. */
const allUntrusted = (events: readonly Event[]): Event[] =>
  events.map((event) => (event.type === 'STEP_FINISHED' ? { ...event, untrusted: true } : event))

const outside = (page: Page): Promise<readonly Outside[]> =>
  page
    .locator('[data-step]:has([data-untrusted-mark="journey"])')
    .locator('[data-untrusted-mark="journey"], [data-journey-chip]')
    .evaluateAll((marks) =>
      marks.flatMap((mark) => {
        const box = mark.closest('.node') ?? mark
        const room = box.getBoundingClientRect()
        const { left, right, top, bottom } = mark.getBoundingClientRect()
        const past = Math.max(
          room.left - left,
          right - room.right,
          room.top - top,
          bottom - room.bottom,
        )
        const cut = mark.scrollWidth - mark.clientWidth
        const step = box.textContent
        return past <= 0 && cut <= 0 ? [] : [{ step, mark: mark.classList.value, past, cut }]
      }),
    )

const marksIn = (page: Page): Promise<number> =>
  page.locator('[data-journey-head] [data-untrusted-mark]').count()

/** Steps through the whole story and checks each picture that shows an Untrusted mark. */
const holdsThroughout = async (page: Page, events: readonly Event[]): Promise<void> => {
  const { beats } = buildStory(plan, [...events], { pace: PACES.normal, reduced: false })
  let seen = 0
  for (const beat of beats.slice(1, -1)) {
    await page.keyboard.press('ArrowRight')
    await captionIs(page, beat.caption)
    seen = Math.max(seen, await marksIn(page))
    assert.deepEqual(await outside(page), [], beat.caption)
  }
  assert.ok(seen > 5, `only ${String(seen)} steps showed the mark`)
}

const onStage = async (page: Page): Promise<void> => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
}

const titleOf = (events: readonly Event[]): string =>
  buildStory(plan, [...events], { pace: PACES.normal, reduced: false }).beats[0]?.caption ?? ''

const checkSaved = async (browser: Browser, file: string, events: readonly Event[]) => {
  const page = await browser.newPage()
  try {
    await page.goto(pathToFileURL(file).href)
    await captionIs(page, titleOf(events))
    await onStage(page)
    await holdsThroughout(page, events)
  } finally {
    await page.close()
  }
}

const checkRecording = async (browser: Browser, events: readonly Event[], folder: string) => {
  const { page, done } = await opened(browser, {
    mode: 'fakes',
    runs: [finishedRow],
    events: [...events],
  })
  const file = join(folder, 'story.html')
  try {
    await onTitle(page, 'run_done', titleOf(events))
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByRole('button', { name: 'Save the story', exact: true }).click(),
    ])
    await download.saveAs(file)
    await onStage(page)
    await holdsThroughout(page, events)
  } finally {
    await done()
  }
  await checkSaved(browser, file, events)
}

/** In one browser, live and in the saved file, every Untrusted mark and status lies whole inside its step box. */
export const stepBoxesHold = async (browser: Browser): Promise<void> => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-step-box-'))
  try {
    for (const events of [refundEvents(), recorded('events-fallback.jsonl')])
      await checkRecording(browser, allUntrusted(events), folder)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}
