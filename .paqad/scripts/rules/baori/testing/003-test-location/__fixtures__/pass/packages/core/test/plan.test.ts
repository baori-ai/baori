import assert from 'node:assert/strict'
import { test } from 'node:test'

import { titleOf } from '../src/plan.js'

void test('titleOf returns the step title', () => {
  assert.equal(titleOf({ id: 'a', title: 'Refund' }), 'Refund')
})
