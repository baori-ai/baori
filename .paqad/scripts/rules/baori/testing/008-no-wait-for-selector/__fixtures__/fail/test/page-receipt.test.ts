import { test } from 'node:test'
import type { Page } from 'playwright'

test('shows the receipt', async () => {
  const page = await open() as Page
  await page.waitForSelector('.receipt')
})
