import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { focusStaysInPrompt, idleWarning, restatesAction } from './e4/e4-browser.js'
import { openBrowser } from './walk-support.js'

let browser: Browser | undefined

before(async () => {
  browser = await openBrowser('firefox')
})

/** The Firefox opened before the cases; a launch failure already failed the run with its sentence. */
const firefox = (): Browser => {
  assert.ok(browser !== undefined)
  return browser
}

after(async () => {
  await browser?.close()
})

// @obligation AC-1503
void test('AC-1503: AC-39: on Firefox focus moves into the prompt, stays there, and goes back', async () => {
  await focusStaysInPrompt(firefox())
})

// @obligation AC-1503
void test('AC-1503: AC-39: on Firefox the stay-signed-in warning comes before the idle sign-out', async () => {
  await idleWarning(firefox())
})

// @obligation AC-1503
void test('AC-1503: AC-36: on Firefox the high-risk prompt restates the exact bound action', async () => {
  await restatesAction(firefox(), 'stepup-firefox')
})
