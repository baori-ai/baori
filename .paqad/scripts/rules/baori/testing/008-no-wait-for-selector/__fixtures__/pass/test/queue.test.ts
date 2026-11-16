import { test } from 'node:test'

test('waits on a fake page', async () => {
  const page = { waitForSelector: async () => true }
  await page.waitForSelector()
})
