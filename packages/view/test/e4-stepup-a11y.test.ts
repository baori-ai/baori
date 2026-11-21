import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { STEP_UP_WORDS, warnAt } from '../src/state/stepup/stepup.js'
import { openGuarded } from './e4/e4-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const focused = (page: Page): Promise<string> =>
  page.evaluate(() => document.activeElement?.textContent ?? '')

// @obligation AC-39
void test('AC-39: focus moves into the prompt, stays there by keyboard, and goes back to the opener', async () => {
  const context = await browser.newContext()
  try {
    const { page } = await openGuarded(context)
    await page.getByRole('button', { name: 'Save STRIPE_KEY' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('dialog', { name: STEP_UP_WORDS.title }).waitFor()
    assert.equal(await focused(page), STEP_UP_WORDS.passkey)
    await page.keyboard.press('Tab')
    assert.equal(await focused(page), STEP_UP_WORDS.fallback)
    await page.keyboard.press('Tab')
    assert.equal(await focused(page), STEP_UP_WORDS.cancel)
    await page.keyboard.press('Tab')
    assert.equal(await focused(page), STEP_UP_WORDS.passkey, 'Tab left the prompt')
    await page.keyboard.press('Shift+Tab')
    assert.equal(await focused(page), STEP_UP_WORDS.cancel, 'Shift+Tab left the prompt')
    assert.deepEqual(await axeViolations(page), [])
    await page.keyboard.press('Enter')
    assert.equal(await focused(page), 'Save STRIPE_KEY')
  } finally {
    await context.close()
  }
})

// @obligation AC-39
void test('AC-39: a stay-signed-in warning appears before the 60 minute idle sign-out', async () => {
  const context = await browser.newContext()
  try {
    const { page } = await openGuarded(context)
    await page.clock.install()
    const idleAt = 60 * 60 * 1000
    const warnInMs = warnAt(idleAt, 0)
    assert.ok(warnInMs < idleAt)
    await page.getByRole('button', { name: 'Save STRIPE_KEY' }).focus()
    await page.evaluate(
      `window.stayed = 0; window.e4.watchIdle({ doc: document, warnInMs: ${String(warnInMs)}, ` +
        `onStay: function () { window.stayed += 1 } })`,
    )
    await page.clock.runFor(warnInMs - 1000)
    assert.equal(await page.locator('[data-idle-warning]').count(), 0, 'the warning came too early')
    await page.clock.runFor(1000)
    const warning = page.getByRole('alertdialog')
    await warning.waitFor()
    assert.equal(await focused(page), STEP_UP_WORDS.stay)
    assert.deepEqual(await axeViolations(page), [])
    await page.keyboard.press('Enter')
    assert.equal(await page.evaluate(() => (window as unknown as { stayed: number }).stayed), 1)
    assert.equal(await focused(page), 'Save STRIPE_KEY')
  } finally {
    await context.close()
  }
})
