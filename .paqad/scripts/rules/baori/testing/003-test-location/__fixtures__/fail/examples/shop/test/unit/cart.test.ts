import assert from 'node:assert/strict'
import { test } from 'node:test'

import { total } from '../../src/cart.js'

void test('total adds the line prices', () => {
  assert.equal(total([2, 3]), 5)
})
