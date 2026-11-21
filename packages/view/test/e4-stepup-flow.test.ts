import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { STEP_UP_WORDS } from '../src/state/stepup/stepup.js'
import { CHALLENGE, openGuarded } from './e4/e4-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const prompt = (page: Page) => page.getByRole('dialog', { name: STEP_UP_WORDS.title })
const status = (page: Page) => page.locator('[data-page-status]')

// @obligation AC-34
void test('AC-34: a confirmed step-up returns to that exact action bound to its challenge', async () => {
  const context = await browser.newContext()
  try {
    const { page, calls } = await openGuarded(context)
    await page.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
    await prompt(page).waitFor()
    await page.getByRole('button', { name: STEP_UP_WORDS.passkey }).click()
    await status(page).filter({ hasText: 'Saved STRIPE_KEY.' }).waitFor()
    const retried = await page.evaluate('window.retried')
    assert.deepEqual(retried, [{ 'Baori-Step-Up': CHALLENGE, body: '{"value":"sk_live_typed"}' }])
    assert.deepEqual(calls, ['asked', 'retried'])
    assert.equal(JSON.stringify(retried).includes('Baori-Confirmation'), false)
  } finally {
    await context.close()
  }
})

// @obligation AC-34
void test('AC-34: a cancelled or closed step-up does not do the action and the page says so', async () => {
  for (const close of ['cancel', 'escape'] as const) {
    const context = await browser.newContext()
    try {
      const { page, calls } = await openGuarded(context)
      await page.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
      await prompt(page).waitFor()
      if (close === 'cancel') await page.getByRole('button', { name: STEP_UP_WORDS.cancel }).click()
      else await page.keyboard.press('Escape')
      await status(page).filter({ hasText: STEP_UP_WORDS.cancelled }).waitFor()
      assert.deepEqual(calls, ['asked'], `${close} sent the action`)
      assert.equal(await prompt(page).count(), 0)
    } finally {
      await context.close()
    }
  }
})

// @obligation AC-37
void test('AC-37: the passkey is offered first, and a cancelled or missing passkey keeps the action and input', async () => {
  for (const result of ['cancelled', 'unavailable'] as const) {
    const context = await browser.newContext()
    try {
      const { page, calls } = await openGuarded(context)
      await page.locator('[data-secret]').fill('sk_live_kept')
      await page.evaluate(`window.passkeyResult = '${result}'`)
      await page.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
      const passkey = prompt(page).getByRole('button', { name: STEP_UP_WORDS.passkey })
      await passkey.waitFor()
      const offered = await prompt(page).getByRole('button').allTextContents()
      assert.equal(offered[0], STEP_UP_WORDS.passkey, 'the passkey is not offered first')
      await passkey.click()
      const words =
        result === 'cancelled' ? STEP_UP_WORDS.passkeyFailed : STEP_UP_WORDS.passkeyMissing
      await prompt(page).getByRole('alert').filter({ hasText: words }).waitFor()
      assert.equal(await prompt(page).count(), 1, 'the pending action was dropped')
      assert.equal(await page.locator('[data-secret]').inputValue(), 'sk_live_kept')
      const fallback = page.getByRole('button', { name: STEP_UP_WORDS.fallback })
      assert.equal(await fallback.evaluate((el) => el === document.activeElement), true)
      await fallback.click()
      const left = await page.evaluate('window.left')
      assert.deepEqual(left, [
        `/console/sign-in/start?challenge=${CHALLENGE}&return=%2Fconsole%2Fsecrets`,
      ])
      assert.deepEqual(calls, ['asked'])
    } finally {
      await context.close()
    }
  }
})
