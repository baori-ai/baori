import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { build } from 'esbuild'
import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { controlTable, type Controls } from '@baori/contract'

import { packageRoot, requireFreshBundle } from './bundle-support.js'
import { startFakeGuard } from './fake-guard.js'
import { heldRow, plan } from './page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const PHONE = { width: 375, height: 740 }
const source = (path: string): string => readFileSync(join(packageRoot, path), 'utf8')

const sideways = (page: Page): Promise<boolean> =>
  page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)

/** The pane page the guard serves is the built index page at /console/pane, so the shipped bundle runs on it. */
const servePanePage = async (page: Page): Promise<void> => {
  await page.route('**/console/pane', (route) =>
    route.fulfill({
      contentType: 'text/html; charset=utf-8',
      body: readFileSync(join(packageRoot, 'static', 'index.html'), 'utf8'),
    }),
  )
}

// @obligation AC-1401
void test('AC-1401: the shipped /console/pane shows the console app at 375 px, passes axe and does not scroll sideways', async () => {
  const guard = await startFakeGuard({ plan, mode: 'fakes', runs: [heldRow] })
  const page = await browser.newPage({ viewport: PHONE })
  page.setDefaultTimeout(10_000)
  try {
    await servePanePage(page)
    await page.goto(`${guard.url}/console/pane`)
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    assert.equal(await page.locator('iframe').count(), 0)
    assert.equal(await sideways(page), false)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await page.close()
    await guard.close()
  }
})

// @obligation AC-1401
void test('AC-1401: the shipped Pane falls back to a main with an h1 that fits 375 px and passes axe', async () => {
  const out = await build({
    stdin: {
      contents: `import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { Pane } from './src/components/panel/Pane.js'
createRoot(document.getElementById('root')).render(
  createElement(Pane, { src: '/', fullPage: '/console/sign-in/start', origin: 'https://app.egret.test' }),
)`,
      resolveDir: packageRoot,
      loader: 'ts',
    },
    bundle: true,
    write: false,
    format: 'iife',
    target: 'es2022',
    jsx: 'automatic',
  })
  const script = out.outputFiles[0]?.text ?? ''
  const css = ['src/tokens.css', 'src/styles/base.css', 'src/styles/shell.css']
    .map((path) =>
      source(path)
        .replace(/@import[^;]*;/g, '')
        .replace(/@font-face\s*\{[^}]*\}/g, ''),
    )
    .join('\n')
  const tokens = source('../tokens/src/tokens.css')
  const page = await browser.newPage({ viewport: PHONE })
  try {
    const body = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Console sign-in</title><style>${tokens}\n${css}</style></head><body><div id="root"></div><script>${script}</script></body></html>`
    await page.route('https://runtime.test/**', (route) =>
      route.fulfill({ contentType: 'text/html; charset=utf-8', body }),
    )
    await page.goto('https://runtime.test/pane')
    await page
      .getByRole('heading', { level: 1, name: 'Console sign-in' })
      .waitFor({ timeout: 10_000 })
    assert.equal(await page.getByRole('main').count(), 1)
    await expect(page.getByRole('link', { name: 'Open the full sign-in page' })).toBeFocused()
    assert.equal(await sideways(page), false)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await page.close()
  }
})

// @obligation AC-1402
void test('AC-1402: the From and To time fields take a focus-within ring with the focus tokens', () => {
  const css = source('src/styles/shell.css')
  const rule = /\.search-filter input\[type='datetime-local'\]:focus-within\s*\{([^}]*)\}/.exec(
    css,
  )?.[1]
  assert.ok(rule !== undefined, 'no :focus-within rule for the datetime-local filter')
  assert.match(rule, /outline:\s*var\(--focus-width\)\s+solid\s+var\(--color-focus\)/)
})

const none = (): Controls => ({ state: { action: 'none', revision: 0 }, table: controlTable })

const manyRuns = Array.from({ length: 40 }, (_, at) => ({
  ...heldRow,
  id: `run_many_${String(at).padStart(3, '0')}`,
}))

/** A page with runs in the rail and the Stop confirmation open. */
const withDialog = async (page: Page, guardUrl: string): Promise<void> => {
  await page.route('**/api/controls**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(none()),
    }),
  )
  await page.goto(guardUrl)
  await page.locator('[data-control="stop"]').click()
  await page.locator('[data-control-confirm="stop"]').waitFor()
}

// @obligation AC-1404
// @obligation AC-1405
void test('AC-1404, AC-1405: with runs in the rail and a confirmation open axe passes in both themes', async () => {
  const guard = await startFakeGuard({ plan, mode: 'fakes', runs: manyRuns })
  const page = await browser.newPage({ viewport: { width: 1440, height: 500 } })
  page.setDefaultTimeout(10_000)
  try {
    await withDialog(page, guard.url)
    const title = page.locator('[data-control-confirm="stop"] .reconfirm-title')
    assert.equal(await title.evaluate((one) => one.tagName), 'H2')
    for (const colorScheme of ['dark', 'light'] as const) {
      await page.emulateMedia({ colorScheme })
      assert.deepEqual(await axeViolations(page), [], colorScheme)
    }
  } finally {
    await page.close()
    await guard.close()
  }
})

// @obligation AC-1404
void test('AC-1404: the release and reconfirm dialog titles are h2', () => {
  for (const path of [
    'src/components/controls/ControlConfirm.tsx',
    'src/components/controls/ReleaseScreen.tsx',
    'src/components/panel/ReconfirmPrompt.tsx',
  ]) {
    assert.match(source(path), /<h2 className="reconfirm-title"/, path)
    assert.doesNotMatch(source(path), /<h3 className="reconfirm-title"/, path)
  }
})

// @obligation AC-1406
void test('AC-1406: the view build leaves tokens.css, copied from @baori/tokens, in its output', () => {
  const built = join(packageRoot, 'static', 'tokens.css')
  assert.ok(existsSync(built), 'static/tokens.css is missing: run npm run build')
  assert.equal(readFileSync(built, 'utf8'), source('../tokens/src/tokens.css'))
  assert.match(
    source('package.json'),
    /copyFileSync\('\.\.\/tokens\/src\/tokens\.css', 'static\/tokens\.css'\)/,
  )
})

// @obligation AC-1405
void test('AC-1405: the scrolling rail takes the keyboard and keeps its name', () => {
  assert.match(source('src/components/Rail.tsx'), /aria-label="Agents and runs" tabIndex=\{0\}/)
})
