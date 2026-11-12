import { test } from 'node:test'
import assert from 'node:assert/strict'

import { axeFindings, openPage } from './walk-support.js'

void test('the page passes axe', async () => {
  const page = await openPage()
  assert.deepEqual(await axeFindings(page), [])
})
