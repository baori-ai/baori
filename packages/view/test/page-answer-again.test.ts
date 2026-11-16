import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { answerPosts, holdOpen } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const amount = (page: Page): Locator => page.getByLabel('Change amount')
const refused = (sentence: string) => ({ status: 400, body: { error: sentence } })

const approveAndWait = async (page: Page): Promise<void> => {
  await page.getByRole('button', { name: 'Approve', exact: true }).click()
  await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
}

const said = (page: Page): Promise<string | null> => page.locator('[data-refused]').textContent()

void test('AC-24: after Read the values again the same values can be answered again', async () => {
  const { page, guard, done } = await holdOpen(browser, {
    onAnswer: () => refused('not 99999'),
  })
  try {
    await amount(page).fill('99999')
    await approveAndWait(page)
    await page.locator('[data-refused]').waitFor()
    assert.equal(answerPosts(guard), 1)
    await page.getByRole('button', { name: 'Read the values again' }).click()
    await page.waitForFunction(() => document.querySelector('[data-refused]') === null)
    assert.equal(await amount(page).inputValue(), '99999')
    await approveAndWait(page)
    await page.locator('[data-refused]').waitFor()
    assert.equal(answerPosts(guard), 2)
    assert.equal(await said(page), 'not 99999')
  } finally {
    await done()
  }
})

void test('AC-24: going back to a refused value shows that value own sentence, sending nothing', async () => {
  const { page, guard, done } = await holdOpen(browser, {
    onAnswer: () => refused(answerPosts(guard) === 1 ? 'not 99999' : 'not abc'),
  })
  try {
    await amount(page).fill('99999')
    await approveAndWait(page)
    await page.waitForFunction(
      () => document.querySelector('[data-refused]')?.textContent === 'not 99999',
    )
    await amount(page).fill('abc')
    await approveAndWait(page)
    await page.waitForFunction(
      () => document.querySelector('[data-refused]')?.textContent === 'not abc',
    )
    await amount(page).fill('99999')
    await page.getByRole('button', { name: 'Approve', exact: true }).click()
    await page.waitForFunction(
      () => document.querySelector('[data-refused]')?.textContent === 'not 99999',
    )
    assert.equal(answerPosts(guard), 2)
  } finally {
    await done()
  }
})

for (const fresh of [false, true]) {
  void test(`AC-24: after the guard answered 500 the same answer goes again, ${fresh ? 'after' : 'before'} a fresh read`, async () => {
    const { page, guard, done } = await holdOpen(browser, {
      onAnswer: () =>
        answerPosts(guard) === 1
          ? { status: 500, body: { error: 'the store fell over' } }
          : { status: 200, body: {} },
    })
    try {
      await approveAndWait(page)
      await page.locator('[data-refused]').waitFor()
      if (fresh) await page.getByRole('button', { name: 'Read the values again' }).click()
      const landed = page.waitForResponse(
        (response) => response.url().endsWith('/apr_1') && response.ok(),
      )
      await page.getByRole('button', { name: 'Approve', exact: true }).click()
      await landed
      assert.equal(answerPosts(guard), 2)
    } finally {
      await done()
    }
  })
}
