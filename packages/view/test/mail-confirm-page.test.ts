import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { devices, webkit, type Browser, type BrowserContextOptions, type Page } from 'playwright'

const root = join(import.meta.dirname, '..', '..', '..')
const pages = join(root, 'runtime', 'internal', 'mailconfirm', 'testdata', 'pages')
const pageCSS = join(root, 'runtime', 'internal', 'mailconfirm', 'page.css')
const shots = process.env.BAORI_MAIL_SHOTS ?? join(tmpdir(), 'baori-mail-confirm-shots')
const ORIGIN = 'https://runtime.test'
const WIDTH = 320

/** The stylesheet of @baori/tokens; packages/view/src/tokens.css until workstream C moves it into packages/tokens. */
const TOKEN_FILES = [
  join(root, 'packages', 'tokens', 'src', 'tokens.css'),
  join(root, 'packages', 'view', 'src', 'tokens.css'),
]

const COPY: Readonly<Record<string, string>> = {
  confirm: 'Approve or reject: Refund order 1042',
  answered: 'Already answered by ann on 21 November 2026 at 09:30 UTC. Answer: Approved.',
  expired: 'This approval has expired. Nothing was approved.',
  used: 'This link has already been used. Open the approval in the console to see its answer.',
  wrong: 'This link was sent to someone else. Sign in as the person it was sent to.',
  passkey:
    'This approval needs a fresh confirmation. Open this page in Safari or your browser to confirm with your passkey.',
  success: 'Done. You approved Refund order 1042 for run run-7.',
}

const iPhone = devices['iPhone 13']
const PROFILES: Readonly<Record<string, BrowserContextOptions>> = {
  'iphone-safari': { ...iPhone },
  'mail-in-app': {
    ...iPhone,
    userAgent:
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) ' +
      'Mobile/15E148 GSA/340.0.0',
  },
}

const tokensCSS = (): string => {
  const found = TOKEN_FILES.find((file) => existsSync(file))
  assert.ok(found !== undefined, 'no @baori/tokens stylesheet was found')
  return readFileSync(found, 'utf8')
}

let browser: Browser
const posted: string[] = []

/** A page with JavaScript off, no cookies and no session, served the rendered states of the Go handler. */
const openPage = async (profile: BrowserContextOptions, state: string): Promise<Page> => {
  const context = await browser.newContext({
    ...profile,
    viewport: { width: WIDTH, height: 640 },
    javaScriptEnabled: false,
  })
  await context.route(`${ORIGIN}/**`, async (route) => {
    const { pathname } = new URL(route.request().url())
    const css = { 'content-type': 'text/css' }
    if (pathname === '/approve/style/tokens.css')
      return route.fulfill({ headers: css, body: tokensCSS() })
    if (pathname === '/approve/style/page.css')
      return route.fulfill({ headers: css, body: readFileSync(pageCSS, 'utf8') })
    const answered = route.request().method() === 'POST'
    if (answered) posted.push(route.request().postData() ?? '')
    const body = readFileSync(join(pages, `${answered ? 'success' : state}.golden`), 'utf8')
    return route.fulfill({ headers: { 'content-type': 'text/html; charset=utf-8' }, body })
  })
  const page = await context.newPage()
  await page.goto(`${ORIGIN}/approve/TOKEN`)
  return page
}

const assertFits = async (page: Page, name: string): Promise<void> => {
  const wide = await page.locator('html').evaluate((html) => html.scrollWidth)
  assert.ok(wide <= WIDTH, `${name} scrolls sideways: ${String(wide)} px`)
  const color = await page
    .locator('body')
    .evaluate((body) => getComputedStyle(body).getPropertyValue('--color-text').trim())
  assert.notEqual(color, '', `${name} has no @baori/tokens styles`)
  const path = join(shots, `${name}.png`)
  await page.screenshot({ path, fullPage: true })
  assert.ok(statSync(path).size > 0, `${name} took no screenshot`)
}

before(async () => {
  mkdirSync(shots, { recursive: true })
  browser = await webkit.launch()
})

after(async () => {
  await browser.close()
})

// @obligation AC-88
// @obligation AC-89
void test('AC-88 AC-89: every confirm state reads its exact copy at 320 px in WebKit with no script', async () => {
  for (const [profile, options] of Object.entries(PROFILES)) {
    for (const [state, copy] of Object.entries(COPY)) {
      const page = await openPage(options, state)
      assert.equal((await page.locator('h1').textContent())?.trim(), copy, `${profile} ${state}`)
      await assertFits(page, `${profile}-${state}`)
      await page.context().close()
    }
  }
})

// @obligation AC-89
void test('AC-89: the confirm form submits with no script and shows the answer', async () => {
  for (const options of Object.values(PROFILES)) {
    const page = await openPage(options, 'confirm')
    const buttons = page.getByRole('button')
    assert.deepEqual(await buttons.allTextContents(), ['Approve', 'Reject'])
    posted.length = 0
    await page.getByRole('button', { name: 'Approve' }).click()
    await page
      .locator('h1')
      .filter({ hasText: COPY.success ?? '' })
      .waitFor()
    assert.deepEqual(posted, ['decision=approve'])
    await page.context().close()
  }
})
