import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { chromium, type Browser, type Page } from 'playwright'

import type { Event, Plan } from '@baori/contract'

import { fillStory } from '../src/data/story-file.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'

/**
 * Writes the refund story file from the contract's example, then records from it, with Playwright,
 * the posters in both themes, the whole story in presenter mode and a trailer of its highlights.
 * Everything lands in packages/view/share, which git ignores. Needs npm run build and Chromium.
 *
 * Recorded exception (owner ruling D-01M7H6Q4J0YFSE7D31WKN4PT9H): this script alone keeps fixed
 * waitForTimeout pauses, because they set the pace a viewer watches the recording at. No test or
 * test support may copy them; test/playwright-calls.test.ts allows them here and nowhere else.
 */

const root = fileURLToPath(new URL('..', import.meta.url))
const share = join(root, 'share')
const example = (name: string): string =>
  readFileSync(
    createRequire(import.meta.url).resolve(`@baori/contract/examples/refund/${name}`),
    'utf8',
  )

const plan = JSON.parse(example('plan.json')) as Plan
const events = example('events.jsonl')
  .trim()
  .split('\n')
  .map((line) => JSON.parse(line) as Event)
const story = buildStory(plan, events, { pace: PACES.normal, reduced: false })
const FRAME = { width: 1920, height: 1080 }

const storyFile = (): string => {
  const finished = events.find(({ type }) => type === 'RUN_FINISHED') as { durationMs?: number }
  const first = events[0] as { runId?: string; timestamp?: number }
  const run = {
    id: first.runId ?? 'run_refund',
    agent: 'refund',
    state: 'completed',
    created: new Date(first.timestamp ?? 0).toISOString(),
    durationMs: finished.durationMs ?? 0,
    spend: null,
    pendingApprovals: 0,
  }
  const template = readFileSync(join(root, 'static', 'assets', 'story.html'), 'utf8')
  const file = join(share, 'refund-story.html')
  writeFileSync(file, fillStory(template, { version: 1, agent: 'refund', run, plan, events }))
  return pathToFileURL(file).href
}

const opened = async (page: Page, url: string): Promise<void> => {
  await page.goto(url)
  await page.locator('[data-card="title"]').waitFor()
  await page.evaluate(() => document.fonts.ready)
}

const poster = async (browser: Browser, url: string, theme: 'light' | 'dark'): Promise<void> => {
  const page = await browser.newPage({ viewport: FRAME, colorScheme: theme })
  await opened(page, url)
  await page.keyboard.press('d')
  await page.waitForTimeout(2500)
  await page.mouse.move(FRAME.width - 1, FRAME.height - 1)
  await page.keyboard.press('f')
  await page.waitForTimeout(2600)
  await page.screenshot({ path: join(share, `refund-poster-${theme}.png`) })
  await page.close()
}

const recorded = async (
  browser: Browser,
  url: string,
  scene: { readonly name: string; readonly play: (page: Page) => Promise<void> },
): Promise<string> => {
  const context = await browser.newContext({
    viewport: FRAME,
    colorScheme: 'light',
    recordVideo: { dir: join(share, 'raw'), size: FRAME },
  })
  const page = await context.newPage()
  await opened(page, url)
  await page.keyboard.press('f')
  await page.mouse.move(FRAME.width - 1, FRAME.height - 1)
  await scene.play(page)
  await context.close()
  const out = join(share, `${scene.name}-light.webm`)
  await page.video()?.saveAs(out)
  return out
}

const startAt = (index: number): number => {
  const beat = story.beats[index]
  return beat === undefined ? 0 : beat.start + beat.travel
}

const trailer = async (page: Page): Promise<void> => {
  await page.keyboard.press('Space')
  await page.waitForTimeout(5000)
  await page.keyboard.press('d')
  await page.waitForTimeout(7000)
  const finish = story.beats.findIndex(({ kind }) => kind === 'finish')
  await page.locator('.scrub').fill(String(Math.round(startAt(finish))))
  await page.waitForTimeout(7000)
}

const mp4 = (webm: string): void => {
  try {
    const out = webm.replace(/\.webm$/, '.mp4')
    const args = ['-y', '-loglevel', 'error', '-i', webm, '-c:v', 'libx264', '-pix_fmt', 'yuv420p']
    execFileSync('ffmpeg', [...args, '-crf', '20', '-movflags', '+faststart', out])
    console.log(out)
  } catch {
    console.log(`No working ffmpeg on this machine, so ${webm} stays WebM only.`)
  }
}

mkdirSync(share, { recursive: true })
const url = storyFile()
console.log(fileURLToPath(url))
const browser = await chromium.launch()
for (const theme of ['light', 'dark'] as const) await poster(browser, url, theme)
const whole = async (page: Page): Promise<void> => {
  await page.keyboard.press('Space')
  await page.waitForTimeout(totalOf(story.beats) + 1000)
}
for (const scene of [
  { name: 'refund-story', play: whole },
  { name: 'refund-trailer', play: trailer },
]) {
  const webm = await recorded(browser, url, scene)
  console.log(webm)
  mp4(webm)
}
await browser.close()
rmSync(join(share, 'raw'), { recursive: true, force: true })
