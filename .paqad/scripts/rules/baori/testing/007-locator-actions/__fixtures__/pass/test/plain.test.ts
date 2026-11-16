import { test } from 'node:test'

test('clicks a fake button', () => {
  const page = { click: () => true }
  page.click()
})
