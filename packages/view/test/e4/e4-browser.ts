import assert from 'node:assert/strict'
import { mkdirSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { Browser, Page } from 'playwright'

import { restate, STEP_UP_WORDS, warnAt, type BoundAction } from '../../src/state/stepup/stepup.js'
import { openGuarded } from './e4-support.js'
import { axeViolations } from '../walk-support.js'

/**
 * The step-up proofs as one body per case, so the default suite runs them on Chromium and the Firefox script
 * (`npm run test:firefox`, test/e4-stepup-firefox.test.ts) runs the same bodies on Firefox. Nothing here skips.
 */
const shots = process.env.BAORI_STEPUP_SHOTS ?? join(tmpdir(), 'baori-stepup-shots')

const focused = (page: Page): Promise<string> =>
  page.evaluate(() => document.activeElement?.textContent ?? '')

/**
 * AC-39: focus moves into the prompt, stays there by keyboard, and goes back to the opener. The dialog is found by
 * role and its name read from its label, because a Playwright role query by name followed by axe crashes the Firefox
 * page on Linux; axe's aria-dialog-name rule still judges the name.
 */
export const focusStaysInPrompt = async (browser: Browser): Promise<void> => {
  const context = await browser.newContext()
  try {
    const { page } = await openGuarded(context)
    await page.getByRole('button', { name: 'Save STRIPE_KEY' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog')
    await dialog.waitFor()
    const label = await dialog.getAttribute('aria-labelledby')
    assert.ok(label !== null && label !== '', 'the step-up dialog has no aria-labelledby')
    assert.equal(await page.locator(`[id="${label}"]`).textContent(), STEP_UP_WORDS.title)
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
}

/** AC-39: a stay-signed-in warning appears before the 60 minute idle sign-out. */
export const idleWarning = async (browser: Browser): Promise<void> => {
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
    await page.getByRole('alertdialog').waitFor()
    assert.equal(await focused(page), STEP_UP_WORDS.stay)
    assert.deepEqual(await axeViolations(page), [])
    await page.keyboard.press('Enter')
    assert.equal(await page.evaluate(() => (window as unknown as { stayed: number }).stayed), 1)
    assert.equal(await focused(page), 'Save STRIPE_KEY')
  } finally {
    await context.close()
  }
}

const ACTIONS: readonly BoundAction[] = [
  { kind: 'secret', target: 'STRIPE_KEY' },
  { kind: 'approver-change', target: 'refund' },
  { kind: 'high-risk-approval', target: 'refund 1042', amount: 'EUR 4,800' },
]

/** AC-36: the high-risk prompt restates the exact bound action, with a screenshot per action and prefix. */
export const restatesAction = async (browser: Browser, prefix = 'stepup'): Promise<void> => {
  mkdirSync(shots, { recursive: true })
  for (const action of ACTIONS) {
    const context = await browser.newContext({ viewport: { width: 480, height: 640 } })
    try {
      const { page } = await openGuarded(context, action)
      await page.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
      const dialog = page.getByRole('dialog', { name: STEP_UP_WORDS.title })
      await dialog.waitFor()
      assert.equal(await dialog.locator('[data-step-up-action]').textContent(), restate(action))
      const path = join(shots, `${prefix}-${action.kind}.png`)
      await dialog.screenshot({ path })
      assert.ok(statSync(path).size > 0, `${action.kind} took no screenshot`)
    } finally {
      await context.close()
    }
  }
  assert.equal(
    restate(ACTIONS.at(-1) ?? { kind: 'secret', target: '' }),
    'Approve refund 1042 for EUR 4,800',
  )
}
