import { test } from 'node:test'
import type { Page } from 'playwright'

test('reads the bar width', async () => {
  const page = await open() as Page
  const width = await page.$eval('.bar', (bar) => bar.clientWidth)
})
