import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { focusStaysInPrompt, idleWarning } from './e4/e4-browser.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

// @obligation AC-39
void test('AC-39: focus moves into the prompt, stays there by keyboard, and goes back to the opener', async () => {
  await focusStaysInPrompt(browser)
})

// @obligation AC-39
void test('AC-39: a stay-signed-in warning appears before the 60 minute idle sign-out', async () => {
  await idleWarning(browser)
})
