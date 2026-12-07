import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { planParts } from '../src/state/parts/plan-parts.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { made, refundEvents, stepRef } from './events-support.js'
import { clocked, heldRow, plan, started, pickRun } from './page-support.js'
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
const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }
const TYPE = 2
const GATE = 3

const openReplay = async (size: { width: number; height: number }): ReturnType<typeof clocked> => {
  const opened = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  await opened.page.setViewportSize(size)
  await emulateMotion(opened.page, 'reduce')
  return opened
}

const replayTo = async (page: Page, index: number): Promise<void> => {
  await pickRun(page, 'run_done')
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  await page.evaluate(() => {
    ;(document.activeElement as HTMLElement | null)?.blur()
  })
  const beat = story.beats[index]
  await page.clock.runFor((beat?.start ?? 0) + (beat?.travel ?? 0))
  await captionIs(page, beat?.caption ?? '')
}

const offCentre = (page: Page, path: string): Promise<readonly number[]> =>
  page.evaluate((at) => {
    const stage = document.querySelector('.stage')?.getBoundingClientRect()
    const node = document.querySelector(`[data-step="${at}"]`)?.getBoundingClientRect()
    if (stage === undefined || node === undefined) return [Infinity, Infinity]
    return [
      node.x + node.width / 2 - (stage.x + stage.width / 2),
      node.y + node.height / 2 - (stage.y + stage.height / 2),
    ]
  }, path)

const scaleOf = async (page: Page): Promise<number> =>
  Number(await page.locator('[data-scale]').getAttribute('data-scale'))

const textOf = async (page: Page, path: string): Promise<string> =>
  (await page.locator(`[data-step="${path}"]`).textContent()) ?? ''

void test('AC-6: the story frames the current step in the middle and dims the rest', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, TYPE)
    assert.match(
      (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ??
        '',
      /is-journey/,
    )
    assert.match((await page.locator('[data-node="type"]').getAttribute('class')) ?? '', /is-spot/)
    const [x = Infinity, y = Infinity] = await offCentre(page, 'type')
    assert.ok(Math.abs(x) < 24 && Math.abs(y) < 24, `off by ${String(x)}, ${String(y)}`)
    const others = await page
      .locator('[data-node]:not([data-node="type"])')
      .evaluateAll((nodes) =>
        nodes.map((node) => [node.getAttribute('class'), getComputedStyle(node).opacity]),
      )
    for (const [name, opacity] of others) {
      assert.match(name ?? '', /is-dim/)
      assert.equal(opacity, '0.6', 'dimmed, yet still readable')
    }
    assert.equal(await page.locator('[data-end="tool"], [data-end="channel"]').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-7: a larger stage frames the step larger, up to 2.25 at 1920 wide', async () => {
  const small = await openReplay({ width: 1280, height: 720 })
  const large = await openReplay({ width: 1920, height: 1080 })
  try {
    await replayTo(small.page, TYPE)
    await replayTo(large.page, TYPE)
    const [from, to] = [await scaleOf(small.page), await scaleOf(large.page)]
    assert.ok(to > from, `${String(to)} is not over ${String(from)}`)
    assert.ok(to <= 2.25)
  } finally {
    await small.done()
    await large.done()
  }
})

void test('AC-8: AC-52: the story speaks plain words, with a yes chip and the No exit on the gate, Next after it', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, GATE)
    const gate = await textOf(page, 'unlessType')
    for (const word of ['Check', 'type is refund', 'yes', 'No: to support']) {
      assert.ok(gate.includes(word), `${word} in ${gate}`)
    }
    const step = await textOf(page, 'type')
    for (const word of ['AI · quick model', 'Classify the ticket', 'Done']) {
      assert.ok(step.includes(word), `${word} in ${step}`)
    }
    assert.match(await textOf(page, 'lookups'), /Next/)
    assert.equal(await page.locator('[data-chip="next"]').count(), 1)
  } finally {
    await done()
  }
})

const transitionOf = (page: Page, selector: string): Promise<readonly string[]> =>
  page.locator(selector).evaluate((element) => {
    const style = getComputedStyle(element)
    return [style.transitionProperty, style.transitionDuration, style.transitionTimingFunction]
  })

void test('AC-9: the camera glides on the camera tokens, and cuts under reduced motion', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, TYPE)
    assert.deepEqual((await transitionOf(page, '[data-scale]'))[1], '0s')
    assert.deepEqual((await transitionOf(page, '[data-node="type"]'))[1], '0s')
    assert.deepEqual((await transitionOf(page, '[data-step="type"]'))[1], '0s')
    await emulateMotion(page, 'no-preference')
    assert.deepEqual(await transitionOf(page, '[data-scale]'), [
      'transform',
      '0.9s',
      'cubic-bezier(0.45, 0, 0.2, 1)',
    ])
  } finally {
    await done()
  }
})

void test('AC-10: the plan before any run keeps the technical drawing and its tool column', async () => {
  const { page, done } = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  try {
    assert.doesNotMatch(
      (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ??
        '',
      /is-journey/,
    )
    assert.ok((await page.locator('[data-end="tool"]').count()) > 0)
    assert.match(await textOf(page, 'type'), /not run/)
    assert.equal(await page.locator('[data-node]').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-10: a live run keeps the technical drawing with no spotlight', async () => {
  const { page, guard, done } = await clocked(browser, { events: [started()] })
  try {
    await page.getByRole('button', { name: 'Play', exact: true }).click()
    guard.push(made(2, { type: 'STEP_STARTED', stepName: 'type', step: stepRef('type', 'ai') }))
    await page.locator('[data-step="type"][data-status="running"]').waitFor()
    assert.doesNotMatch(
      (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ??
        '',
      /is-journey/,
    )
    assert.match(await textOf(page, 'type'), /running/)
    assert.equal(await page.locator('[data-node]').count(), 0)
  } finally {
    await done()
  }
})

const diagramClass = async (page: Page): Promise<string> =>
  (await page.getByRole('region', { name: 'Diagram', exact: true }).getAttribute('class')) ?? ''

const parts = planParts(plan)
const CREDITS = story.beats.length - 1

const opensWhole = async (page: Page): Promise<void> => {
  await pickRun(page, 'run_done')
  await captionIs(page, story.beats[0]?.caption ?? '')
  assert.match(await diagramClass(page), /is-whole/)
  assert.deepEqual(
    await page.locator('[data-part]').allTextContents(),
    parts.map(({ number, name }) => `Part ${String(number)} · ${name}`),
  )
  const total = parts.reduce((sum, part) => sum + part.steps.length, 0)
  assert.equal(await page.locator('[data-step-number]').count(), total)
}

const endsTicked = async (page: Page): Promise<void> => {
  assert.match(await diagramClass(page), /is-whole/)
  const statuses = await page
    .locator('[data-step][data-status]:not([data-status="idle"])')
    .evaluateAll((steps) => steps.map((step) => step.getAttribute('data-status') ?? ''))
  assert.ok(statuses.length > 10)
  assert.ok(
    statuses.every((status) => status === 'done' || status === 'skipped'),
    statuses.join(),
  )
}

void test('AC-51: the story opens on the whole plan in rows, moves in to step 1, and ends on the plan ticked', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await opensWhole(page)
    await playStory(page)
    const enter = story.beats[1]
    await page.clock.runFor((enter?.start ?? 0) + (enter?.travel ?? 0))
    await captionIs(page, enter?.caption ?? '')
    assert.doesNotMatch(await diagramClass(page), /is-whole/)
    assert.match(
      (await page.locator('[data-node="customerNotes"]').getAttribute('class')) ?? '',
      /is-spot/,
    )
    await page.clock.runFor(totalOf(story.beats))
    await captionIs(page, story.beats[CREDITS]?.caption ?? '')
    await endsTicked(page)
  } finally {
    await done()
  }
})

void test('AC-52: AC-58: AC-59: under reduced motion every step keeps its words, not needed stays, rows are still', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, CREDITS - 1)
    const skipped = page.locator('[data-step="fourEyes"]')
    assert.equal(await skipped.getAttribute('data-status'), 'skipped')
    assert.match((await skipped.textContent()) ?? '', /not needed/i)
    assert.equal(await skipped.isVisible(), true)
    assert.equal(await page.locator('[data-rule-word="10 min"]').count(), 1)
    assert.equal(await page.locator('[data-rule-word="2 days"]').count(), 2)
    assert.equal(await page.locator('[data-rule-word="guarded"]').count(), 1)
    assert.equal(await page.locator('[data-rule-word="optional"]').count(), 2)
    const gate = await textOf(page, 'unlessType')
    assert.ok(gate.includes('yes') && gate.includes('No: to support'), gate)
    const animations = await page
      .locator('[data-part]')
      .evaluateAll((rows) => rows.map((row) => getComputedStyle(row).animationName))
    assert.ok(animations.every((name) => name === 'none'))
  } finally {
    await done()
  }
})

void test('AC-72: the Technical switch keeps the technical drawing with no rows, rule words or step rail', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, TYPE)
    assert.ok((await page.locator('[data-part]').count()) > 0)
    assert.equal(await page.getByRole('complementary', { name: 'This step' }).count(), 1)
    await page.getByRole('button', { name: 'Technical', exact: true }).click()
    assert.doesNotMatch(await diagramClass(page), /is-journey/)
    assert.ok((await page.locator('[data-end="tool"]').count()) > 0)
    assert.equal(await page.locator('[data-part], [data-rule-word], [data-step-number]').count(), 0)
    assert.equal(await page.getByRole('complementary', { name: 'This step' }).count(), 0)
  } finally {
    await done()
  }
})

void test('AC-71: the step icon reacts once when Bao reaches it, and stays still with its word under reduced motion', async () => {
  const { page, done } = await openReplay({ width: 1280, height: 720 })
  try {
    await replayTo(page, TYPE)
    const icon = page.locator('[data-step="type"] [data-react]')
    assert.equal(await icon.getAttribute('data-react'), 'pulse')
    assert.equal(await icon.getAttribute('data-icon'), 'spark')
    const motion = (): Promise<string> =>
      icon.locator('svg').evaluate((svg) => getComputedStyle(svg).animationName)
    assert.equal(await motion(), 'none')
    assert.match(await textOf(page, 'type'), /AI/)
    await emulateMotion(page, 'no-preference')
    await page.waitForFunction(
      () => document.documentElement.getAttribute('data-motion') !== 'reduced',
    )
    assert.equal(await motion(), 'react-pulse')
    const kinds = await page
      .locator('[data-react]')
      .evaluateAll((icons) => icons.map((each) => each.getAttribute('data-react')))
    for (const reaction of [
      'bounce',
      'pages',
      'scan',
      'pulse',
      'tick',
      'hop',
      'ring',
      'dial',
      'flip',
    ]) {
      assert.ok(kinds.includes(reaction), reaction)
    }
  } finally {
    await done()
  }
})
