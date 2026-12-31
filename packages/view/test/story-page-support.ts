import assert from 'node:assert/strict'
import { setTimeout as pause } from 'node:timers/promises'

import type { Download, Locator, Page } from 'playwright'

import type { Plan } from '@baori/contract'

import { agentPaths, journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { rowsLayout } from '../src/diagram/journey/rows.js'
import { planParts } from '../src/state/parts/plan-parts.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { rowsFrame } from '../src/diagram/journey/spot-frame.js'
import { pickRun } from './page-support.js'

export { runInState } from './page-support.js'

export const captionOf = async (page: Page): Promise<string> =>
  (await page.locator('[data-caption]').textContent()) ?? ''

export const statusOf = (page: Page, path: string): Promise<string | null> =>
  page.locator(`[data-step="${path}"]`).getAttribute('data-status')

export const captionIs = async (page: Page, text: string): Promise<void> => {
  await page.waitForFunction(
    (want) => document.querySelector('[data-caption]')?.textContent === want,
    text,
  )
}

export const statusIs = async (page: Page, path: string, status: string): Promise<void> => {
  await page.locator(`[data-step="${path}"][data-status="${status}"]`).waitFor()
}

export const settled = async (page: Page): Promise<void> => {
  for (let round = 0; round < 3; round += 1) {
    await page.evaluate(
      () =>
        new Promise((done) => {
          const channel = new MessageChannel()
          channel.port1.onmessage = () => {
            done(null)
          }
          channel.port2.postMessage(null)
        }),
    )
  }
}

/** Plays a replay that waits on its title card, as a person does with Play the story. */
export const playStory = async (page: Page): Promise<void> => {
  await page.getByRole('button', { name: 'Play the story', exact: true }).click()
  await playButton(page).waitFor({ state: 'detached' })
}

export const playButton = (page: Page): Locator =>
  page.getByRole('button', { name: 'Play the story', exact: true })

/**
 * Saving covers the click, the redraw, the page's reads and the download. On a busy CI machine the page alone can take
 * most of the usual 10 seconds before it handles the click, so a save has a longer limit of its own.
 */
const SAVE_LIMIT_MS = 30_000

export const saveButton = (page: Page): Locator =>
  page.getByRole('button', { name: 'Save the story', exact: true })

/** Reading the page has no limit in Playwright, and a page too busy to save may be too busy to answer. */
const NOTICE_LIMIT_MS = 3_000

/** What the page's notices say, or nothing when it does not answer in time. */
const noticesOf = (page: Page): Promise<readonly string[]> =>
  Promise.race([
    page
      .locator('[data-notice="attention"]')
      .allTextContents()
      .catch(() => []),
    pause(NOTICE_LIMIT_MS, [], { ref: false }),
  ])

/** Clicks Save the story and waits for its file. A failure carries what the page's notices say. */
export const saveStory = async (page: Page): Promise<Download> => {
  try {
    const [download] = await Promise.all([
      page.waitForEvent('download', { timeout: SAVE_LIMIT_MS }),
      saveButton(page).click({ timeout: SAVE_LIMIT_MS }),
    ])
    return download
  } catch (error) {
    const notices = await noticesOf(page)
    if (notices.length === 0) throw error
    throw new Error(`No story file came. The page says: ${notices.join(' ')}`, { cause: error })
  }
}

/** Opens a stored run and waits on its title card. */
export const onTitle = async (page: Page, run: string, title: string): Promise<void> => {
  await pickRun(page, run)
  await captionIs(page, title)
  await page.locator('[data-card="title"]').waitFor()
}

export const focusedRun = (page: Page): Promise<string | null | undefined> =>
  page.evaluate(() => {
    const active = document.activeElement
    if (active instanceof HTMLSelectElement && active.getAttribute('aria-label') === 'Run')
      return active.value
    return active?.getAttribute('data-run')
  })

export const blurFocus = (page: Page): Promise<void> =>
  page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })

/** Each dot's transform and opacity as painted now. */
export const dotsOf = (page: Page): Promise<readonly (readonly [string, string])[]> =>
  page
    .locator('[data-dot]')
    .evaluateAll((all) =>
      all.map(
        (dot) =>
          [(dot as SVGGElement).style.transform, (dot as SVGGElement).style.opacity] as const,
      ),
    )

export interface Seen {
  readonly room: { readonly width: number; readonly height: number }
  readonly frame: readonly number[]
}

/** The stage's room inside its padding and the camera's translate and scale. */
export const cameraOf = async (page: Page): Promise<Seen> => {
  const room = await page
    .getByRole('region', { name: 'Diagram', exact: true })
    .evaluate((stage) => {
      const style = getComputedStyle(stage)
      const [left, right, top, bottom] = ['left', 'right', 'top', 'bottom'].map((side) =>
        Number.parseFloat(style.getPropertyValue(`padding-${side}`)),
      )
      return {
        width: stage.clientWidth - (left ?? 0) - (right ?? 0),
        height: stage.clientHeight - (top ?? 0) - (bottom ?? 0),
      }
    })
  const transform = (await page.locator('[data-scale]').getAttribute('style')) ?? ''
  const found = /translate\(([-\d.]+)px, ([-\d.]+)px\) scale\(([-\d.]+)\)/.exec(transform)
  return { room, frame: (found?.slice(1) ?? []).map(Number) }
}

/** The camera on the whole drawing of a story, at the rows frame's readable floor, with no story HUD over it. */
export const assertWide = async (page: Page, plan: Plan): Promise<void> => {
  const drawing = rowsLayout(
    journeyGraph(planGraph(plan, new Set(agentPaths(plan.steps)))),
    planParts(plan),
  )
  const { room, frame } = await cameraOf(page)
  const { x, y, scale } = rowsFrame(drawing, room, { rect: undefined })
  assert.deepEqual(
    frame.map((value) => value.toFixed(2)),
    [x, y, scale].map((value) => value.toFixed(2)),
  )
  assert.equal(await page.locator('[data-speed]').count(), 0)
  assert.equal(await page.getByRole('region', { name: 'The ticket' }).count(), 0)
}

/**
 * The page chooses its first agent as soon as the agents are listed and moves to the first one with samples only once
 * the plans arrive, so a Play before then starts an agent that has none. This waits for that move to land.
 */
const sampledAgentChosen = async (target: Page, agent = 'refund'): Promise<void> => {
  const chosen = target.locator('[data-picker="yes"]').getByLabel('Agent', { exact: true })
  await chosen.locator(`option[value="${agent}"]`).waitFor({ state: 'attached' })
  await target.waitForFunction(
    (name) =>
      document.querySelector<HTMLSelectElement>('[data-picker="yes"] select')?.value === name,
    agent,
  )
}

/** Clicks Play once the agent with samples is chosen. */
export const playSampled = async (target: Page): Promise<void> => {
  await sampledAgentChosen(target)
  await target.getByRole('button', { name: 'Play', exact: true }).click()
}

/** Presses Space on the empty page once the agent with samples is chosen, which the rail marks as current. */
export const spaceToPlay = async (page: Page): Promise<void> => {
  await page.locator('[data-empty="yes"]').waitFor()
  await sampledAgentChosen(page)
  await page.keyboard.press('Space')
}
