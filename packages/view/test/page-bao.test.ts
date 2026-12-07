import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { requireFreshBundle } from './bundle-support.js'
import { emulateMotion } from './console-support.js'
import { refundEvents } from './events-support.js'
import { clocked, heldRow, plan, pickRun } from './page-support.js'
import { captionIs, playStory } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const open = async (motion: 'reduce' | 'no-preference'): ReturnType<typeof clocked> => {
  const opened = await clocked(browser, { runs: [finishedRow], events: refundEvents() })
  await opened.page.setViewportSize({ width: 1280, height: 720 })
  await emulateMotion(opened.page, motion)
  return opened
}

const reducedStory = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: true })
const fullStory = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })

const playTo = async (page: Page, t: number, story = reducedStory): Promise<void> => {
  await pickRun(page, 'run_done')
  await captionIs(page, story.beats[0]?.caption ?? '')
  await playStory(page)
  await page.clock.runFor(t)
}

const beatOf = (kind: string, story = reducedStory) => {
  const beat = story.beats.find((each) => each.kind === kind)
  assert.ok(beat !== undefined, kind)
  return beat
}

const opacityOf = (page: Page, selector: string): Promise<string> =>
  page.locator(`[data-bao-layer] ${selector}`).evaluate((part) => getComputedStyle(part).opacity)

const eyesShown = async (page: Page): Promise<readonly string[]> => {
  const shown: string[] = []
  for (const eyes of ['open', 'wide', 'nap', 'happy', 'spin']) {
    if ((await opacityOf(page, `[data-bao-eyes="${eyes}"]`)) === '1') shown.push(eyes)
  }
  return shown
}

void test('AC-64: on the stage Bao naps at the wait, holds the brackets at the AI step and is glad at the end', async () => {
  const { page, done } = await open('reduce')
  try {
    assert.equal(await page.locator('[data-bao-layer]').count(), 0)
    const ai = beatOf('step')
    assert.equal(ai.focus, 'type')
    await playTo(page, ai.start + 200)
    assert.equal(await page.locator('[data-bao-layer]').getAttribute('aria-hidden'), 'true')
    assert.deepEqual(await eyesShown(page), ['open'])
    assert.equal(await opacityOf(page, '[data-bao-part="brackets"]'), '1')
    await page.clock.runFor(beatOf('wait').start - ai.start)
    await captionIs(page, beatOf('wait').caption)
    assert.deepEqual(await eyesShown(page), ['nap'])
    assert.equal(await opacityOf(page, '[data-bao-part="z"]'), '1')
    assert.equal(await opacityOf(page, '[data-bao-part="brackets"]'), '0')
    await page.clock.runFor(beatOf('finish').start - beatOf('wait').start)
    await captionIs(page, beatOf('finish').caption)
    assert.deepEqual(await eyesShown(page), ['happy'])
    assert.equal(await page.locator('[data-dot]').count(), 1)
  } finally {
    await done()
  }
})

interface Spy {
  readonly calls: number
  readonly props: readonly string[]
  readonly structure: number
  readonly attributes: readonly string[]
}

/** Counts what each frame writes on Bao: style properties by name, and any change to his markup. */
const spyOnBao = (page: Page): Promise<void> =>
  page.evaluate(() => {
    const layer = document.querySelector<SVGGElement>('[data-bao-layer]')
    if (layer === null) throw new Error('no Bao on the stage')
    const styles = new Set(
      [layer, ...layer.querySelectorAll<SVGElement>('*')].map(({ style }) => style),
    )
    const spy = { calls: 0, props: new Set<string>(), structure: 0, attributes: new Set<string>() }
    const set = Object.getOwnPropertyDescriptor(CSSStyleDeclaration.prototype, 'setProperty')
      ?.value as (
      this: CSSStyleDeclaration,
      ...args: Parameters<CSSStyleDeclaration['setProperty']>
    ) => void
    CSSStyleDeclaration.prototype.setProperty = function (this: CSSStyleDeclaration, ...args) {
      if (styles.has(this)) {
        spy.calls += 1
        spy.props.add(args[0])
      }
      set.apply(this, args)
    }
    new MutationObserver((changes) => {
      for (const change of changes) {
        if (change.type === 'childList') spy.structure += 1
        else spy.attributes.add(change.attributeName ?? '')
      }
    }).observe(layer, { subtree: true, childList: true, attributes: true })
    ;(globalThis as unknown as { baoSpy: typeof spy }).baoSpy = spy
  })

const readSpy = (page: Page): Promise<Spy> =>
  page.evaluate(() => {
    const spy = (
      globalThis as unknown as {
        baoSpy: { calls: number; props: Set<string>; structure: number; attributes: Set<string> }
      }
    ).baoSpy
    const seen = { ...spy, props: [...spy.props], attributes: [...spy.attributes] }
    spy.calls = 0
    return seen
  })

/** Hides or shows the tab, as the browser does when the person switches tabs. */
const hideTab = (page: Page, hidden: boolean): Promise<void> =>
  page.evaluate((on) => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: on })
    document.dispatchEvent(new Event('visibilitychange'))
  }, hidden)

void test('AC-74: Bao’s frame loop writes only transform and opacity, and stops when paused, hidden or left', async () => {
  const { page, done } = await open('no-preference')
  try {
    await playTo(page, beatOf('step', fullStory).start + 200, fullStory)
    await spyOnBao(page)
    await page.clock.runFor(1000)
    const playing = await readSpy(page)
    assert.ok(playing.calls > 20, `frames painted ${String(playing.calls)}`)
    assert.deepEqual([...playing.props].sort(), ['opacity', 'transform'])
    assert.equal(playing.structure, 0)
    assert.ok(
      playing.attributes.every((name) => ['style', 'data-mark', 'data-untrusted'].includes(name)),
    )
    await page.getByRole('button', { name: 'Pause story', exact: true }).click()
    await page.clock.runFor(100)
    await readSpy(page)
    await page.clock.runFor(2000)
    assert.equal((await readSpy(page)).calls, 0, 'paused: no frames')
    await page.getByRole('button', { name: 'Play story', exact: true }).click()
    await page.clock.runFor(500)
    assert.ok((await readSpy(page)).calls > 0, 'plays again')
    await hideTab(page, true)
    await page.clock.runFor(1000)
    await readSpy(page)
    await page.clock.runFor(1000)
    assert.equal((await readSpy(page)).calls, 0, 'hidden: no frames')
    await hideTab(page, false)
    await page.clock.runFor(500)
    assert.ok((await readSpy(page)).calls > 0, 'shown: frames again')
    await page
      .getByRole('navigation', { name: 'Pages' })
      .getByRole('link', { name: 'Needs you' })
      .click()
    await page.getByRole('heading', { level: 1, name: 'Needs you' }).waitFor()
    assert.equal(await page.locator('[data-page="living-view"]').isHidden(), true)
    await page.clock.runFor(1000)
    await readSpy(page)
    await page.clock.runFor(1000)
    assert.equal((await readSpy(page)).calls, 0, 'left the Living view: no frames')
  } finally {
    await done()
  }
})
