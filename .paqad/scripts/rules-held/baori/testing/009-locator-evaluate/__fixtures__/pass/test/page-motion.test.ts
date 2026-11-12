import { test } from 'node:test'
import type { Page } from 'playwright'

test('reads the bar width', async () => {
  const page = await open() as Page
  const width = await page.locator('.bar').evaluate((bar) => bar.clientWidth)
  const names = await page.locator('li').evaluateAll((items) => items.length)
})
