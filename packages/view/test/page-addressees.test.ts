import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom, stepRef } from './events-support.js'
import { holdOpen, started } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const askedToSend = custom(2, 'approval.requested', {
  approvalId: 'apr_1',
  step: { ...stepRef('largeRefund', 'approval'), title: 'x' },
  approvers: ['lead'],
  count: 1,
  shows: {
    amount: 140,
    'baori.addressees': [
      { label: 'From', names: ['sales@example.com'], text: 'sales@example.com' },
      { label: 'To', names: ['robin@example.com'], text: 'robin@example.com' },
      { label: 'Cc', names: [], text: 'nobody named' },
    ],
  },
  proposed: { amount: 140 },
  canChange: ['amount'],
  expiresAt: Date.now() + 3_600_000,
})

void test('AC-1: approval-card-console-shows-addressees-when-shows-omits', async () => {
  const { page, done } = await holdOpen(browser, { events: [started(), askedToSend] })
  try {
    const rows = page.getByRole('definition').filter({ hasText: /@example\.com|nobody named/ })
    assert.deepEqual(await rows.allTextContents(), [
      'sales@example.com',
      'robin@example.com',
      'nobody named',
    ])
    const labels = await page.locator('[data-addressees] dt').allTextContents()
    assert.deepEqual(labels, ['From', 'To', 'Cc'])
    const card = await page.locator('[data-card="approval"]').innerHTML()
    assert.ok(card.indexOf('data-addressees') < card.indexOf('>amount<'), card)
  } finally {
    await done()
  }
})
