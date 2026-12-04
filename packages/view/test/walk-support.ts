import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'

import { chromium, firefox, type Browser, type LaunchOptions, type Page } from 'playwright'

const resolver = createRequire(import.meta.url)

export type BrowserName = 'chromium' | 'firefox'

const LABEL = { chromium: 'Chromium', firefox: 'Firefox' }

/** Opens one browser by name (Chromium by default); launch options may stand in for the name. */
export const openBrowser = (which: BrowserName | LaunchOptions = 'chromium'): Promise<Browser> => {
  const [name, options] = typeof which === 'string' ? [which, {}] : (['chromium', which] as const)
  return { chromium, firefox }[name].launch(options).catch(() => {
    throw Error(`${LABEL[name]} is not installed for the walk: run npx playwright install ${name}`)
  })
}

const axeSource = readFileSync(resolver.resolve('axe-core/axe.min.js'), 'utf8')

export type Violation = Readonly<Record<'id' | 'help', string>>

export const AXE_TAGS = [
  'wcag2a',
  'wcag2aa',
  'wcag21a',
  'wcag21aa',
  'wcag22aa',
  'best-practice',
] as const

const UNJUDGED_BY_AXE = 'svg.diagram'

type Kind = 'violations' | 'incomplete'
type Run = (on: Document, options: object) => Promise<Record<Kind, Violation[]>>
type Found = Promise<readonly Violation[]>

export const axeViolations = async (page: Page, kind: Kind = 'violations'): Found => {
  await page.evaluate(axeSource)
  return page.evaluate(
    async ({ runOnly, unjudged, wanted }) => {
      const { axe } = globalThis as unknown as { axe: { run: Run } }
      const moving = document.getAnimations().filter((one) => one instanceof CSSTransition)
      await Promise.allSettled(moving.map(({ finished }) => finished))
      const veil = document.createElement('style')
      veil.textContent = `${unjudged} { display: none !important; }`
      if (wanted === 'incomplete') document.head.append(veil)
      const found = await axe.run(document, { runOnly })
      veil.remove()
      return found[wanted].map(({ id, help }) => ({ id, help }))
    },
    { runOnly: { type: 'tag', values: [...AXE_TAGS] }, unjudged: UNJUDGED_BY_AXE, wanted: kind },
  )
}

export const liveWord = (page: Page, word: string): Promise<unknown> =>
  page.waitForFunction((text) => document.querySelector('[data-live]')?.textContent === text, word)

export interface Measured {
  readonly scale: number
  readonly stageMiddleX: number
  readonly stageHeight: number
  readonly aimMiddleX: number
  readonly aimInside: boolean
  readonly drawingInside: boolean
  readonly pageScrolls: boolean
}

/** What the stage really shows, read from the page. */
export const measured = (page: Page, path: string): Promise<Measured> =>
  page.evaluate(async (step) => {
    for (let frame = 0; frame < 4; frame += 1) {
      await new Promise((done) => requestAnimationFrame(done))
    }
    const [stage, aim, drawn] = ['.stage', `[data-step="${step}"]`, '.diagram'].map(
      (selector) => document.querySelector(selector)?.getBoundingClientRect() ?? new DOMRect(),
    ) as [DOMRect, DOMRect, DOMRect]
    const camera = document.querySelector('.camera')?.getAttribute('data-scale') ?? '0'
    const root = document.documentElement
    return {
      scale: Number(camera),
      stageMiddleX: stage.x + stage.width / 2,
      stageHeight: stage.height,
      aimMiddleX: aim.x + aim.width / 2,
      aimInside: aim.x >= stage.x && aim.right <= stage.right,
      drawingInside: drawn.x >= stage.x && drawn.right <= stage.right,
      pageScrolls: root.scrollWidth > root.clientWidth,
    }
  }, path)

export const outlineOfFocused = (page: Page): Promise<string | undefined> =>
  page.evaluate(() => {
    const active = document.activeElement
    return active === null ? undefined : getComputedStyle(active).outlineStyle
  })

/** A plain drag across the stage, starting off any node. */
export const pressAtStage = async (page: Page, by: number): Promise<void> => {
  const box = await page.getByRole('region', { name: 'Diagram', exact: true }).boundingBox()
  if (box === null) throw new Error('There is no stage to drag.')
  const y = box.y + box.height - 10
  const x = box.x + box.width / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x + by, y, { steps: 4 })
  await page.mouse.up()
}

/** Lets the page paint a number of frames, so a moving part is read again only after it could have moved. */
const framesPass = (page: Page, count: number): Promise<void> =>
  page.evaluate(async (frames) => {
    for (let frame = 0; frame < frames; frame += 1) {
      await new Promise((done) => requestAnimationFrame(done))
    }
  }, count)

const middleOnceStill = async (page: Page, path: string): Promise<{ x: number; y: number }> => {
  const read = async (): Promise<{ x: number; y: number }> => {
    const box = await page.locator(`[data-step="${path}"]`).boundingBox()
    if (box === null) throw new Error(`There is no step ${path} to click.`)
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 }
  }
  let seen = await read()
  for (;;) {
    await framesPass(page, 6)
    const next = await read()
    if (next.x === seen.x && next.y === seen.y) return next
    seen = next
  }
}

/** A person's click: press at the middle of the step once it stands still, a moment, release there. */
export const personClick = async (page: Page, path: string): Promise<void> => {
  const { x, y } = await middleOnceStill(page, path)
  await page.mouse.click(x, y, { delay: 90 })
}

const THEMES = ['dark', 'light'] as const
const WIDTHS = [1920, 1280] as const

/** Shoots a frame in both themes, at both widths, panel open and closed. */
export const shootFrames = async (page: Page, shots: string, name: string): Promise<void> => {
  const path = 'largeRefund'
  await page.emulateMedia({ reducedMotion: 'reduce' })
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: 1080 })
    for (const panel of ['open', 'closed'] as const) {
      if (panel === 'closed') await page.keyboard.press('Escape')
      await measured(page, path)
      for (const colorScheme of THEMES) {
        await page.emulateMedia({ colorScheme })
        const file = `${colorScheme}-${name}-${String(width)}-${panel}.png`
        await page.screenshot({ path: join(shots, file) })
      }
    }
    await page.locator(`[data-step="${path}"]`).click({ force: true })
    await page.getByRole('complementary', { name: 'Step detail' }).waitFor()
  }
  await page.setViewportSize({ width: 1920, height: 1080 })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'no-preference' })
}

export const focusedText = (target: Page): Promise<string | null | undefined> =>
  target.evaluate(() => document.activeElement?.textContent)

export const tabTo = async (target: Page, id: string): Promise<void> => {
  for (let at = 0; at < 80; at += 1) {
    await target.keyboard.press('Tab')
    if ((await target.evaluate(() => document.activeElement?.id)) === id) return
  }
  throw new Error(`Tab never reached ${id}`)
}

export const play = (target: Page): Promise<void> =>
  target.getByRole('button', { name: 'Play', exact: true }).click()

/** Baori's technical view, remembered before the page loads: the main walk reads that view. */
export const technicalView = (): void => {
  localStorage.setItem('baori.view.technical', 'on')
}
