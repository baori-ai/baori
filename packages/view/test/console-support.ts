import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { Browser, Locator, Page } from 'playwright'

import { packageRoot } from './bundle-support.js'
import { startFakeGuard, type FakeOptions } from './fake-guard.js'
import { plan, type Opened } from './page-support.js'

export interface ShellOptions {
  readonly hash?: string
  readonly path?: string
  /** What localStorage holds before the page loads. */
  readonly stored?: Readonly<Record<string, string>>
  /** localStorage that throws on every read and write, as a blocked browser's does. */
  readonly blocked?: boolean
  readonly colorScheme?: 'light' | 'dark'
  readonly reducedMotion?: 'reduce' | 'no-preference'
  readonly width?: number
  /** The browser's own time zone; the computer's when none is given. */
  readonly zone?: string
  /** The one moment the page's clock reads, while its timers still run. */
  readonly now?: string
  readonly guard?: Partial<FakeOptions>
  /** Playwright's clock, installed before the page loads, so a story runs only on runFor. */
  readonly clock?: boolean
  /** Runs on the new page before it loads, so a request watcher sees the first reads too. */
  readonly beforeLoad?: (page: Page) => void
}

/** The guard's own page policy, read from the Go source so the test runs under exactly what the guard sends. */
export const viewPolicy = (): string => {
  const go = readFileSync(join(packageRoot, '../../runtime/internal/server/view.go'), 'utf8')
  const found = /viewPolicy\s+=\s+"([^"]+)"/.exec(go)?.[1]
  if (found === undefined) throw new Error('view.go holds no viewPolicy')
  return found
}

/** What the root held when the page finished parsing, before any module script ran. */
export const firstPaint = (
  page: Page,
): Promise<{ theme: string | null; motion: string | null; mounted: boolean }> =>
  page.evaluate(
    () =>
      (
        globalThis as unknown as {
          baoriFirst: { theme: string | null; motion: string | null; mounted: boolean }
        }
      ).baoriFirst,
  )

const watchFirstPaint = (): void => {
  document.addEventListener('readystatechange', () => {
    if (document.readyState !== 'interactive') return
    const root = document.documentElement
    ;(globalThis as unknown as { baoriFirst: object }).baoriFirst = {
      theme: root.getAttribute('data-theme'),
      motion: root.getAttribute('data-motion'),
      mounted: (document.getElementById('root')?.childElementCount ?? 0) > 0,
    }
  })
}

const blockStorage = (): void => {
  const local = globalThis.localStorage
  const kept = Object.getOwnPropertyDescriptors(Storage.prototype)
  const read = kept.getItem.value ?? (() => null)
  const write = kept.setItem.value ?? (() => undefined)
  Storage.prototype.getItem = function (this: Storage, key: string): string | null {
    if (this === local) throw new DOMException('The storage is blocked.', 'SecurityError')
    const found: string | null = Reflect.apply(read, this, [key])
    return found
  }
  Storage.prototype.setItem = function (this: Storage, key: string, value: string): void {
    if (this === local) throw new DOMException('The storage is blocked.', 'SecurityError')
    Reflect.apply(write, this, [key, value])
  }
}

/** A new page with the computer's settings, storage and clock a test asks for, not yet loaded. */
const preparePage = async (browser: Browser, options: ShellOptions): Promise<Page> => {
  const page = await browser.newPage({
    viewport: { width: options.width ?? 1440, height: 900 },
    ...(options.zone === undefined ? {} : { timezoneId: options.zone }),
  })
  page.setDefaultTimeout(10_000)
  await page.emulateMedia({
    colorScheme: options.colorScheme ?? 'light',
    reducedMotion: options.reducedMotion ?? 'no-preference',
  })
  await page.addInitScript(watchFirstPaint)
  await page.addInitScript((stored) => {
    if (sessionStorage.getItem('baori.test.seeded') !== null) return
    sessionStorage.setItem('baori.test.seeded', 'yes')
    sessionStorage.setItem('baori.answerer', 'sara')
    for (const [key, value] of Object.entries(stored)) localStorage.setItem(key, value)
  }, options.stored ?? {})
  if (options.blocked === true) await page.addInitScript(blockStorage)
  if (options.clock === true) await page.clock.install()
  if (options.now !== undefined) await page.clock.setFixedTime(options.now)
  return page
}

/** The standalone console on a fake guard, with the storage, the computer's settings and the address a test asks for. */
export const openShell = async (browser: Browser, options: ShellOptions = {}): Promise<Opened> => {
  const guard = await startFakeGuard({ plan, mode: 'fakes', ...options.guard })
  const page = await preparePage(browser, options)
  options.beforeLoad?.(page)
  await page.goto(`${guard.url.replace(/\/$/, '')}${options.path ?? '/'}${options.hash ?? ''}`)
  return {
    page,
    guard,
    done: async () => {
      await page.close()
      await guard.close()
    },
  }
}

export const sidebarOf = (page: Page): Locator => page.locator('[data-sidebar="yes"]')

export const titleFocused = (page: Page): Promise<string | null | undefined> =>
  page.evaluate(() => document.activeElement?.getAttribute('data-page-title'))

/** A Settings choice group by its visible label. */
export const group = (page: Page, name: string): Locator =>
  page.getByRole('radiogroup', { name, exact: true })

/** The value of the chosen option of a Settings choice group. */
export const checked = (page: Page, name: string): Promise<string | null> =>
  group(page, name).locator('[aria-checked="true"]').getAttribute('data-value')

/** Whether a mark's text color is the attention (warning) color or the danger color, read in the page's own theme. */
export const markColors = (
  mark: Locator,
): Promise<{ readonly attention: boolean; readonly danger: boolean }> =>
  mark.evaluate((node) => {
    const own = getComputedStyle(node).color
    const [attention, danger] = ['--color-attention', '--color-danger'].map((name) => {
      const span = document.createElement('span')
      span.style.color = `var(${name})`
      node.append(span)
      const color = getComputedStyle(span).color
      span.remove()
      return color === own
    })
    return { attention: attention === true, danger: danger === true }
  })

/**
 * Emulates the computer's reduced-motion setting and waits until the page's one motion attribute follows it, so a
 * test never reads a style before the pre-paint script's listener has run.
 */
export const emulateMotion = async (
  page: Page,
  reducedMotion: 'reduce' | 'no-preference',
): Promise<void> => {
  await page.emulateMedia({ reducedMotion })
  await page.waitForFunction(
    (reduced) => (document.documentElement.getAttribute('data-motion') === 'reduced') === reduced,
    reducedMotion === 'reduce',
  )
}

export const focusedText = (target: Page): Promise<string | null | undefined> =>
  target.evaluate(() => document.activeElement?.textContent)
