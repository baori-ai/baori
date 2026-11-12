import { test } from 'node:test'
import assert from 'node:assert/strict'

// useReducer<number> in a comment is fine
void test('adds', () => {
  assert.equal(1 + 1, 2)
})
