import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

import { chromium, type Browser, type LaunchOptions, type Page } from 'playwright'

const resolver = createRequire(import.meta.url)
const INSTALL = 'Chromium is not installed for the walk: run npx playwright install chromium'

export const openBrowser = async (options: LaunchOptions = {}): Promise<Browser> => {
  try {
    return await chromium.launch(options)
  } catch {
    throw new Error(INSTALL)
  }
}

const axeSource = readFileSync(resolver.resolve('axe-core/axe.min.js'), 'utf8')

export interface Violation {
  readonly id: string
  readonly help: string
}

export const axeViolations = async (page: Page): Promise<readonly Violation[]> => {
  await page.evaluate(axeSource)
  return page.evaluate(async () => {
    const found = await (
      globalThis as unknown as {
        axe: { run: () => Promise<{ violations: { id: string; help: string }[] }> }
      }
    ).axe.run()
    return found.violations.map(({ id, help }) => ({ id, help }))
  })
}

export const liveWord = (page: Page, word: string): Promise<unknown> =>
  page.waitForFunction((text) => document.querySelector('[data-live]')?.textContent === text, word)
