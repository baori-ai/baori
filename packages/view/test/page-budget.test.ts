import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom, made, stepRef } from './events-support.js'
import { heldRow, opened, started } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const step = stepRef('type', 'ai')
const euros = (amount: number) => ({ money: { amount, currency: 'EUR' } })
const parkedEvents = [
  started(),
  made(2, { type: 'STEP_STARTED', step }),
  custom(3, 'run.parked', {
    step,
    reason: 'budget',
    sentence: 'the run has spent 2 EUR of its 2 EUR budget, so step type was not sent to a model',
    envelope: 'run',
    field: 'money',
    runTotal: euros(2),
    budget: euros(2),
    most: euros(10),
  }),
]

const focusedBudget = (page: Page): Promise<string | null> =>
  page.evaluate(() => {
    const held = document.activeElement
    return held?.getAttribute('data-budget') ?? (held?.id === 'budget-raise' ? 'field' : null)
  })

void test('AC-24: on the parked card a person reaches the field and every action by keyboard, and a bad limit says why', async () => {
  const { page, guard, done } = await opened(browser, {
    runs: [{ ...heldRow, pendingApprovals: 0 }],
    events: parkedEvents,
  })
  try {
    await page.locator('[data-card="budget"] [data-budget="raise"]').waitFor()
    await page.getByLabel(/^New .+ limit$/u).focus()
    await page.keyboard.press('Tab')
    assert.equal(await focusedBudget(page), 'raise')
    const outline = await page.evaluate(
      () => getComputedStyle(document.activeElement ?? document.body).outlineStyle,
    )
    assert.equal(outline, 'solid')
    await page.keyboard.press('Enter')
    assert.equal(await page.locator('[data-problem]').textContent(), 'Enter the new limit.')
    await page.keyboard.press('Tab')
    assert.equal(await focusedBudget(page), 'finish')
    await page.keyboard.press('Tab')
    assert.equal(await focusedBudget(page), 'stop')
    await page.getByLabel(/^New .+ limit$/u).fill('2')
    await page.locator('[data-budget="raise"]').click()
    assert.match(
      (await page.locator('[data-problem]').textContent()) ?? '',
      /above the 2 EUR spent/,
    )
    assert.equal(guard.posts.filter(({ url }) => url.endsWith('/budget')).length, 0)
    await page.getByLabel(/^New .+ limit$/u).fill('5')
    await page.locator('[data-budget="raise"]').click()
    await page.waitForFunction(() => document.querySelector('[data-problem]') === null)
    assert.deepEqual(
      guard.posts.filter(({ url }) => url.endsWith('/budget')).map(({ body }) => body),
      [{ raise: 5, by: 'local developer' }],
    )
  } finally {
    await done()
  }
})
