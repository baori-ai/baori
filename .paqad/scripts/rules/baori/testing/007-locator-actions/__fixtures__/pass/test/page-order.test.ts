import { test } from 'node:test'
import type { Page } from 'playwright'

test('approves the order', async () => {
  const page = await open() as Page
  await page.locator('.approve').click()
  await page.locator('#amount').fill('12')
  await page.keyboard.type('done')
})
