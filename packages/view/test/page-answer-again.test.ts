import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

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

const amount = '#change-amount'
const refused = (sentence: string) => ({ status: 400, body: { error: sentence } })

const approveAndWait = async (page: Page): Promise<void> => {
  await page.click('.approve')
  await page.waitForSelector('.approve:not([disabled])')
}

const said = (page: Page): Promise<string | null> => page.textContent('[data-refused]')

void test('AC-24: after Read the values again the same values can be answered again', async () => {
  const { page, guard, done } = await holdOpen(browser, {
    onAnswer: () => refused('not 99999'),
  })
  try {
    await page.fill(amount, '99999')
    await approveAndWait(page)
    await page.waitForSelector('[data-refused]')
    assert.equal(answerPosts(guard), 1)
    await page.click('.fresh')
    await page.waitForFunction(() => document.querySelector('[data-refused]') === null)
    assert.equal(await page.inputValue(amount), '99999')
    await approveAndWait(page)
    await page.waitForSelector('[data-refused]')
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
    await page.fill(amount, '99999')
    await approveAndWait(page)
    await page.waitForFunction(
      () => document.querySelector('[data-refused]')?.textContent === 'not 99999',
    )
    await page.fill(amount, 'abc')
    await approveAndWait(page)
    await page.waitForFunction(
      () => document.querySelector('[data-refused]')?.textContent === 'not abc',
    )
    await page.fill(amount, '99999')
    await page.click('.approve')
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
      await page.waitForSelector('[data-refused]')
      if (fresh) await page.click('.fresh')
      const landed = page.waitForResponse(
        (response) => response.url().endsWith('/apr_1') && response.ok(),
      )
      await page.click('.approve')
      await landed
      assert.equal(answerPosts(guard), 2)
    } finally {
      await done()
    }
  })
}
