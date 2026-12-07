import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { rowsLayout } from '../src/diagram/journey/rows.js'
import { planParts } from '../src/state/parts/plan-parts.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { refundEvents } from './events-support.js'
import {
  asked,
  clocked,
  heldRow,
  pendingRow,
  plan,
  started,
  pickRun,
  runOption,
} from './page-support.js'
import { captionIs, playStory } from './story-page-support.js'
import { emulateMotion } from './console-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: true })
const graph = rowsLayout(journeyGraph(planGraph(plan, new Set(['fraud']))), planParts(plan))
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }
const TYPE = 2
const LOOKUPS = 4

const openReplay = async (): ReturnType<typeof clocked> => {
  const opened = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  await opened.page.setViewportSize({ width: 1280, height: 720 })
  await emulateMotion(opened.page, 'reduce')
  return opened
}

const replayTo = async (page: Page, index: number): Promise<void> => {
  await pickRun(page, 'run_done')
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  const beat = story.beats[index]
  await page.clock.runFor((beat?.start ?? 0) + 100)
  await captionIs(page, beat?.caption ?? '')
}

interface Seen {
  readonly x: number
  readonly y: number
  readonly opacity: string
}

const dotsOf = (page: Page): Promise<readonly Seen[]> =>
  page.locator('[data-dot]').evaluateAll((dots) =>
    dots.map((dot) => {
      const style = (dot as SVGGElement).style
      const [x = 'NaN', y = 'NaN'] =
        /translate\(([-\d.]+)px, ([-\d.]+)px\)/.exec(style.transform)?.slice(1) ?? []
      return { x: Number(x), y: Number(y), opacity: style.opacity }
    }),
  )

const nodeOf = (id: string) => {
  const found = graph.nodes.find((node) => node.id === id)
  assert.ok(found !== undefined, id)
  return found
}

void test('AC-8: once a step has been reached, Bao (once the dot) rests on the line just before it', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, TYPE)
    assert.equal(await page.locator('[data-dots]').getAttribute('aria-hidden'), 'true')
    const [dot, twin] = await dotsOf(page)
    const type = nodeOf('type')
    assert.ok(dot !== undefined)
    assert.ok(Math.abs(dot.x - (type.x - 21)) < 0.5, `x ${String(dot.x)}`)
    assert.ok(Math.abs(dot.y - (type.y + type.height / 2)) < 0.5, `y ${String(dot.y)}`)
    assert.equal(dot.opacity, '1')
    assert.ok(twin === undefined || twin.opacity === '0')
  } finally {
    await done()
  }
})

void test('AC-9: AC-64: Bao never splits: at both at once one Bao stands between the branches and watches both', async () => {
  const { page, done } = await openReplay()
  try {
    await replayTo(page, LOOKUPS)
    const dots = await dotsOf(page)
    assert.equal(dots.length, 1)
    const [bao] = dots
    assert.ok(bao !== undefined)
    assert.equal(bao.opacity, '1')
    const order = nodeOf('lookups.order')
    const customer = nodeOf('lookups.customer')
    assert.ok(bao.y > order.y + order.height / 2, `y ${String(bao.y)}`)
    assert.ok(bao.y < customer.y + customer.height / 2, `y ${String(bao.y)}`)
  } finally {
    await done()
  }
})

void test('AC-9: leaving the story removes the dot', async () => {
  const { page, guard, done } = await openReplay()
  try {
    await replayTo(page, TYPE)
    guard.script([started(), asked(2)], { runs: [finishedRow, heldRow], approvals: [pendingRow] })
    await page.clock.runFor(2000)
    await runOption(page, 'run_fake').waitFor({ state: 'attached' })
    await pickRun(page, 'run_fake')
    await page.locator('[data-card="approval"]').waitFor()
    assert.equal(await page.locator('[data-dot]').count(), 0)
  } finally {
    await done()
  }
})
