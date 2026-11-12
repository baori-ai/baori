import assert from 'node:assert/strict'
import { test } from 'node:test'

void test('adds two numbers', () => {
  const total = 2 + 3
  assert.equal(total, 5)
})
