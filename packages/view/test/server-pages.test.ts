import assert from 'node:assert/strict'
import { after, afterEach, before, beforeEach, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'

import {
  buildPageServer,
  EGRET,
  tokenColour,
  withAuthenticator,
  type PageServer,
  type Served,
  type Theme,
} from './support/server-pages-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

const REFUSED_CODE =
  'Ask for a new enrol code on the server; this one is used or older than 10 minutes.'
const THEMES: readonly Theme[] = ['light', 'dark']

let browser: Browser
let server: PageServer
let served: Served

before(async () => {
  server = buildPageServer()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
  server.remove()
})

beforeEach(async () => {
  served = await server.start()
})

afterEach(async () => {
  await Promise.all(browser.contexts().map((context) => context.close()))
  await served.stop()
})

const ENROL = '/_baori/v1/passkeys/new'
const goLive = (): string => `/_baori/v1/go-live/${served.release}`
const widening = (): string => `/_baori/v1/widening/${served.widening}`

const openPage = async (path: string, theme: Theme = 'light', width = 1280): Promise<Page> => {
  const context = await browser.newContext({ colorScheme: theme, viewport: { width, height: 800 } })
  const page = await context.newPage()
  await page.goto(`${served.origin}${path}`)
  return page
}

const codeField = (page: Page): Locator => page.getByLabel('Enrol code from the server command')
const button = (page: Page, name: string): Locator => page.getByRole('button', { name })
const statusOf = (page: Page): Locator => page.locator('[data-passkey-status]')

const addPasskey = async (page: Page, code: string): Promise<void> => {
  await codeField(page).fill(code)
  await button(page, 'Add passkey').click()
}

void test('AC-1: an added passkey confirms a waiting release', async () => {
  const page = await openPage(ENROL)
  await withAuthenticator(page)
  await addPasskey(page, served.codes.ada)
  await page.getByRole('heading', { name: 'Passkey added' }).waitFor()

  await page.goto(`${served.origin}${goLive()}`)
  await button(page, 'Go live').click()
  const confirmed = page.getByRole('heading', { name: 'Release confirmed' })
  const told = statusOf(page).filter({ hasText: /^(?!Waiting for your passkey\.$)./u })
  await confirmed.or(told).waitFor()
  assert.equal(await confirmed.or(told).textContent(), 'Release confirmed')
})

void test('AC-2: a refused code leaves no passkey behind and the right code then works', async () => {
  const first = await openPage(ENROL)
  await withAuthenticator(first)
  await addPasskey(first, served.codes.ada)
  await first.getByRole('heading', { name: 'Passkey added' }).waitFor()

  const page = await openPage(ENROL)
  const authenticator = await withAuthenticator(page)
  const refused = { wrong: 'NOT-A-CODE', used: served.codes.ada, expired: served.codes.expired }
  for (const [name, code] of Object.entries(refused)) {
    await addPasskey(page, code)
    await page.getByText(REFUSED_CODE, { exact: true }).waitFor()
    assert.equal(await authenticator.held(), 0, `passkeys held after the ${name} code`)
  }
  await addPasskey(page, served.codes.grace)
  await page.getByRole('heading', { name: 'Passkey added' }).waitFor()
  assert.equal(await authenticator.held(), 1)
})

void test('AC-8: a refused code marks the field', async () => {
  const page = await openPage(ENROL)
  await withAuthenticator(page)
  await addPasskey(page, 'NOT-A-CODE')
  await statusOf(page).filter({ hasText: REFUSED_CODE }).waitFor()
  const field = page.getByRole('textbox', { name: /Enrol code/u, description: REFUSED_CODE })
  const marked = await field.evaluate((input) => ({
    invalid: input.getAttribute('aria-invalid'),
    focused: document.activeElement === input,
    border: getComputedStyle(input).borderTopColor,
  }))
  assert.deepEqual(marked, {
    invalid: 'true',
    focused: true,
    border: tokenColour('danger', 'light'),
  })
  assert.equal(await button(page, 'Add passkey').isEnabled(), true)
})

type Look = Readonly<Record<string, string>>

const lookOf = (part: Locator, names: readonly string[]): Promise<Look> =>
  part.evaluate((element, wanted) => {
    const style = getComputedStyle(element)
    return Object.fromEntries(wanted.map((name) => [name, style.getPropertyValue(name)]))
  }, names)

/** Asserts that each named computed colour of a part is the value its token has in the theme. */
const wears = async (part: Locator, theme: Theme, roles: Look): Promise<void> => {
  assert.deepEqual(
    await lookOf(part, Object.keys(roles)),
    Object.fromEntries(
      Object.entries(roles).map(([name, token]) => [name, tokenColour(token, theme)]),
    ),
  )
}

const FILLED = { 'background-color': 'accent', color: 'on-accent', 'border-top-color': 'accent' }
const OUTLINED = { 'background-color': 'surface', color: 'text', 'border-top-color': 'accent' }

const wearsTheShell = async (page: Page, theme: Theme): Promise<void> => {
  await wears(page.locator('body'), theme, { 'background-color': 'background', color: 'text' })
  await wears(page.getByRole('main'), theme, {
    'background-color': 'surface',
    'border-top-color': 'line',
  })
  await wears(page.locator('[data-lockup-mark]'), theme, { color: 'logo' })
  const heading = await lookOf(page.getByRole('heading', { level: 1 }), [
    'font-family',
    'font-weight',
    'outline-style',
  ])
  assert.match(heading['font-family'] ?? '', /^"Plus Jakarta Sans"/u)
  assert.deepEqual([heading['font-weight'], heading['outline-style']], ['600', 'none'])
  const faces = await page.locator('html').evaluate(async () => {
    const loaded = [...(await document.fonts.ready)].filter(({ status }) => status === 'loaded')
    return loaded.map(({ family, weight }) => `${family.replaceAll('"', '')} ${weight}`).sort()
  })
  assert.deepEqual(faces, ['Plus Jakarta Sans 400', 'Plus Jakarta Sans 600'])
}

const wearsTheForm = async (page: Page, theme: Theme): Promise<void> => {
  const add = button(page, 'Add passkey')
  await wears(add, theme, FILLED)
  await wears(codeField(page), theme, {
    'background-color': 'surface',
    'border-top-color': 'control',
  })
  await codeField(page).focus()
  await wears(codeField(page), theme, { 'outline-color': 'focus' })
  const sizes = await lookOf(codeField(page), ['outline-width', 'min-height'])
  assert.deepEqual(sizes, { 'outline-width': '3px', 'min-height': '44px' })
  assert.deepEqual(await lookOf(add, ['min-height']), { 'min-height': '44px' })
}

void test('AC-10: the server pages wear the brand in light and dark', async () => {
  for (const theme of THEMES) {
    const enrol = await openPage(ENROL, theme)
    await wearsTheShell(enrol, theme)
    await wearsTheForm(enrol, theme)
    await addPasskey(enrol, 'NOT-A-CODE')
    await statusOf(enrol).filter({ hasText: REFUSED_CODE }).waitFor()
    await wears(statusOf(enrol), theme, { color: 'danger', 'background-color': 'danger-tint' })

    const live = await openPage(goLive(), theme)
    await wearsTheShell(live, theme)
    await wears(button(live, 'Go live'), theme, FILLED)

    const wider = await openPage(widening(), theme)
    await wears(button(wider, 'See the change'), theme, OUTLINED)
    await wears(button(wider, 'Confirm the change'), theme, FILLED)
  }
})

void test('FR-15: a button that waits for the server is off and looks it', async () => {
  const page = await openPage(ENROL)
  let letGo = (): void => undefined
  const held = new Promise<void>((resolve) => {
    letGo = resolve
  })
  await page.route('**/passkeys/challenge', async (route) => {
    await held
    await route.abort()
  })
  const asked = page.waitForRequest('**/passkeys/challenge')
  await addPasskey(page, served.codes.ada)
  await asked
  const waiting = button(page, 'Confirming')
  assert.equal(await waiting.isDisabled(), true)
  await wears(waiting, 'light', { 'background-color': 'surface-2', color: 'muted' })
  letGo()
  await statusOf(page).filter({ hasText: 'The server did not answer.' }).waitFor()
  await page.mouse.move(0, 0)
  await wears(button(page, 'Add passkey'), 'light', FILLED)
})

void test('AC-11: the server pages pass axe and fit 320 px', async () => {
  for (const theme of THEMES) {
    for (const path of [ENROL, goLive(), widening(), '/_baori/v1/view']) {
      const page = await openPage(path, theme, 320)
      assert.deepEqual(await axeViolations(page), [], `${path} in ${theme}`)
      const wide = await page.locator('html').evaluate((html) => html.scrollWidth)
      assert.ok(wide <= 320, `${path} scrolls sideways at ${String(wide)} px`)
      assert.equal(await page.locator('[data-lockup-mark]').isVisible(), true)
    }
  }
})

void test('AC-12: Show waits for the link', async () => {
  const context = await browser.newContext()
  await context.route(`${EGRET}/**`, (route) =>
    route.fulfill({ contentType: 'text/html', body: '<title>Egret</title>' }),
  )
  const egret = await context.newPage()
  await egret.goto(EGRET)
  const opening = egret.waitForEvent('popup')
  const view = await egret.evaluateHandle(
    (url) => window.open(url),
    `${served.origin}/_baori/v1/view`,
  )
  const page = await opening
  await page.getByText('Waiting for the link from Egret.').waitFor()
  await page.waitForLoadState()
  assert.equal(await button(page, 'Show').isVisible(), false)
  await view.evaluate((opened, origin) => {
    opened?.postMessage({ type: 'baori-view-link', link: 'a-made-up-link' }, origin)
  }, served.origin)
  await button(page, 'Show').waitFor()
})
