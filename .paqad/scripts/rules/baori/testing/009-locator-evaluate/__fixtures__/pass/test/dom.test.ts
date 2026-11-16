import { test } from 'node:test'

test('reads a fake page', async () => {
  const page = { $eval: async () => 1 }
  await page.$eval()
})
