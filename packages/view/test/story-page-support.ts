import assert from 'node:assert/strict'

import type { Locator, Page } from 'playwright'

import type { Plan } from '@baori/contract'

import { agentPaths, journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { fittedFrame } from '../src/diagram/stage/frame.js'

export const captionOf = async (page: Page): Promise<string> =>
  (await page.textContent('[data-caption]')) ?? ''

export const statusOf = (page: Page, path: string): Promise<string | null> =>
  page.locator(`[data-step="${path}"]`).getAttribute('data-status')

export const captionIs = async (page: Page, text: string): Promise<void> => {
  await page.waitForFunction(
    (want) => document.querySelector('[data-caption]')?.textContent === want,
    text,
  )
}

export const statusIs = async (page: Page, path: string, status: string): Promise<void> => {
  await page.waitForSelector(`[data-step="${path}"][data-status="${status}"]`)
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
  await page.waitForSelector('[data-card="title"] .frame-button', { state: 'detached' })
}

export const playButton = (page: Page): Locator =>
  page.getByRole('button', { name: 'Play the story', exact: true })

/** Opens a stored run and waits on its title card. */
export const onTitle = async (page: Page, run: string, title: string): Promise<void> => {
  await page.click(`[data-run="${run}"]`)
  await captionIs(page, title)
  await page.waitForSelector('[data-card="title"]')
}

export const focusedRun = (page: Page): Promise<string | null | undefined> =>
  page.evaluate(() => document.activeElement?.getAttribute('data-run'))

export const blurFocus = (page: Page): Promise<void> =>
  page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })

/** Each dot's transform and opacity as painted now. */
export const dotsOf = (page: Page): Promise<readonly (readonly [string, string])[]> =>
  page.$$eval('.dot', (all) =>
    all.map(
      (dot) => [(dot as SVGGElement).style.transform, (dot as SVGGElement).style.opacity] as const,
    ),
  )

export interface Seen {
  readonly room: { readonly width: number; readonly height: number }
  readonly frame: readonly number[]
}

/** The stage's room inside its padding and the camera's translate and scale. */
export const cameraOf = async (page: Page): Promise<Seen> => {
  const room = await page.$eval('.stage', (stage) => {
    const style = getComputedStyle(stage)
    const [left, right, top, bottom] = ['left', 'right', 'top', 'bottom'].map((side) =>
      Number.parseFloat(style.getPropertyValue(`padding-${side}`)),
    )
    return {
      width: stage.clientWidth - (left ?? 0) - (right ?? 0),
      height: stage.clientHeight - (top ?? 0) - (bottom ?? 0),
    }
  })
  const transform = (await page.getAttribute('.camera', 'style')) ?? ''
  const found = /translate\(([-\d.]+)px, ([-\d.]+)px\) scale\(([-\d.]+)\)/.exec(transform)
  return { room, frame: (found?.slice(1) ?? []).map(Number) }
}

/** The camera on the fitted whole drawing of a story, with no story HUD over it. */
export const assertWide = async (page: Page, plan: Plan): Promise<void> => {
  const drawing = journeyGraph(planGraph(plan, new Set(agentPaths(plan.steps))))
  const { room, frame } = await cameraOf(page)
  const { x, y, scale } = fittedFrame(drawing, room)
  assert.deepEqual(
    frame.map((value) => value.toFixed(2)),
    [x, y, scale].map((value) => value.toFixed(2)),
  )
  assert.equal(await page.locator('[data-speed]').count(), 0)
  assert.equal(await page.locator('.story-ticket-name').count(), 0)
}
