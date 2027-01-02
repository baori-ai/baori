import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import type { Browser, Page } from 'playwright'

import type { Event, Plan } from '@baori/contract'

import { buildStory } from '../../src/state/story/story.js'
import { PACES } from '../../src/state/story/timing.js'
import { recorded, refundEvents } from '../events-support.js'
import { heldRow, opened, plan } from '../page-support.js'
import { captionIs, onTitle, saveStory } from '../story-page-support.js'

/** A mark of a step box that is not wholly inside it, by how many pixels at most and how much of its words is cut. */
interface Outside {
  readonly step: string
  readonly mark: string
  readonly past: number
  readonly cut: number
}

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

/** Every step reads untrusted text here, so each size of box has to hold the mark. */
export const allUntrusted = (events: readonly Event[]): Event[] =>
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

/** A story to show: its events, the plan it is drawn from, and what each of its pictures has to hold. */
interface Shown {
  readonly events: readonly Event[]
  readonly drawn: Plan
  readonly holds: (page: Page, caption: string) => Promise<number>
  /** How many of them one picture has to show at least. */
  readonly least: number
}

const beatsOf = ({ drawn, events }: Shown) =>
  buildStory(drawn, [...events], { pace: PACES.normal, reduced: false }).beats

/** Steps through the whole story and checks each of its pictures. */
const holdsThroughout = async (page: Page, shown: Shown): Promise<void> => {
  let seen = 0
  for (const beat of beatsOf(shown).slice(1, -1)) {
    await page.keyboard.press('ArrowRight')
    await captionIs(page, beat.caption)
    seen = Math.max(seen, await shown.holds(page, beat.caption))
  }
  assert.ok(seen >= shown.least, `one picture showed ${String(seen)} at most`)
}

const marksHold = async (page: Page, caption: string): Promise<number> => {
  assert.deepEqual(await outside(page), [], caption)
  return marksIn(page)
}

/** Takes the focus off the controls, so that the arrow keys step the story. */
export const onStage = async (page: Page): Promise<void> => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
}

const titleOf = (shown: Shown): string => beatsOf(shown)[0]?.caption ?? ''

const checkSaved = async (browser: Browser, file: string, shown: Shown) => {
  const page = await browser.newPage()
  try {
    await page.goto(pathToFileURL(file).href)
    await captionIs(page, titleOf(shown))
    await onStage(page)
    await holdsThroughout(page, shown)
  } finally {
    await page.close()
  }
}

const checkRecording = async (browser: Browser, shown: Shown, folder: string) => {
  const { page, done } = await opened(browser, {
    mode: 'fakes',
    plan: shown.drawn,
    runs: [finishedRow],
    events: [...shown.events],
  })
  const file = join(folder, 'story.html')
  try {
    await onTitle(page, 'run_done', titleOf(shown))
    const download = await saveStory(page)
    await download.saveAs(file)
    await onStage(page)
    await holdsThroughout(page, shown)
  } finally {
    await done()
  }
  await checkSaved(browser, file, shown)
}

/** Shows each of the stories live and from its saved file, in one browser. */
export const checkAll = async (browser: Browser, stories: readonly Shown[]): Promise<void> => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-step-box-'))
  try {
    for (const shown of stories) await checkRecording(browser, shown, folder)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

/** In one browser, live and in the saved file, every Untrusted mark and status lies whole inside its step box. */
export const stepBoxesHold = (browser: Browser): Promise<void> =>
  checkAll(
    browser,
    [refundEvents(), recorded('events-fallback.jsonl')].map((events) => ({
      events: allUntrusted(events),
      drawn: plan,
      holds: marksHold,
      least: 6,
    })),
  )
