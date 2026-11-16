import { test } from 'node:test'
import type { Page } from 'playwright'

test('refunds the order', async () => {
  const page = await open() as Page
  await page.click('.refund')
  await page.fill('#amount', '12')
})
