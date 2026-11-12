import { test } from 'node:test'
import assert from 'node:assert/strict'

import { openPage } from './walk-support.js'

void test('the page opens', async () => {
  const page = await openPage()
  assert.ok(page)
})
