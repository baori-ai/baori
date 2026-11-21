import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, BrowserContext, Route } from 'playwright'

import { STEP_UP_WORDS } from '../src/state/stepup/stepup.js'
import { bundle, CHALLENGE, RUNTIME } from './e4/e4-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const html = { 'content-type': 'text/html; charset=utf-8' }

const page = (script: string): string =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Secrets</title></head><body><main>
<label>Secret value <input data-secret value="sk_live_typed"></label><button type="button" data-save>Save STRIPE_KEY</button>
<p data-page-status role="status"></p></main><script>${script}</script><script>window.e4.wiredPage()</script></body></html>`

/** playConsole plays the runtime for the wired console: the guarded route, the challenge's action, the sign-in bound
 * to the challenge that ends as told, and the page a step-up returns to. */
const playConsole = async (
  context: BrowserContext,
  signIn: 'done' | 'failed',
): Promise<string[]> => {
  const script = await bundle()
  const calls: string[] = []
  await context.route(`${RUNTIME}/**`, async (route: Route) => {
    const { pathname, searchParams } = new URL(route.request().url())
    if (pathname === '/api/secrets/STRIPE_KEY') {
      const header = route.request().headers()['baori-step-up'] ?? ''
      calls.push(header === '' ? 'asked' : `retried ${route.request().postData() ?? ''}`)
      if (header === CHALLENGE) return route.fulfill({ status: 204 })
      return route.fulfill({
        status: 401,
        contentType: 'application/json',
        body: JSON.stringify({
          code: 'step_up_required',
          challenge: { id: CHALLENGE, url: '/console/step-up', expiresAt: '2026-11-21T12:05:00Z' },
        }),
      })
    }
    if (pathname === `/console/step-up/challenge/${CHALLENGE}`)
      return route.fulfill({
        contentType: 'application/json',
        body: '{"kind":"secret","target":"STRIPE_KEY"}',
      })
    if (pathname === '/console/sign-in/start') {
      const back = `${searchParams.get('return') ?? '/'}?reconfirm=${signIn}&challenge=${CHALLENGE}`
      return route.fulfill({
        headers: html,
        body: `<meta http-equiv="refresh" content="0;url=${back}">`,
      })
    }
    return route.fulfill({ headers: html, body: page(script) })
  })
  return calls
}

// @obligation AC-34
void test('AC-34: the wired console opens the prompt on 401 step_up_required and resumes the action after redeem', async () => {
  const context = await browser.newContext()
  try {
    const calls = await playConsole(context, 'done')
    const tab = await context.newPage()
    await tab.goto(`${RUNTIME}/console/secrets`)
    await tab.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
    const dialog = tab.getByRole('dialog', { name: STEP_UP_WORDS.title })
    await dialog.waitFor()
    assert.equal(
      await dialog.locator('[data-step-up-action]').textContent(),
      'Change the secret STRIPE_KEY',
    )
    await tab.getByRole('button', { name: STEP_UP_WORDS.passkey }).click()
    await tab.locator('[data-page-status]').filter({ hasText: 'Saved STRIPE_KEY.' }).waitFor()
    assert.deepEqual(calls, ['asked', 'retried {"value":"sk_live_typed"}'])
  } finally {
    await context.close()
  }
})

// @obligation AC-34
void test('AC-34: a step-up sign-in that fails leaves the action undone and says so', async () => {
  const context = await browser.newContext()
  try {
    const calls = await playConsole(context, 'failed')
    const tab = await context.newPage()
    await tab.goto(`${RUNTIME}/console/secrets`)
    await tab.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
    await tab.getByRole('button', { name: STEP_UP_WORDS.passkey }).click()
    await tab.getByRole('alert').filter({ hasText: STEP_UP_WORDS.passkeyFailed }).waitFor()
    await tab.getByRole('button', { name: STEP_UP_WORDS.cancel }).click()
    await tab.locator('[data-page-status]').filter({ hasText: STEP_UP_WORDS.cancelled }).waitFor()
    assert.deepEqual(calls, ['asked'])
  } finally {
    await context.close()
  }
})
