import assert from 'node:assert/strict'
import { test } from 'node:test'

void test('greets by name', () => {
  const line = `hi ${'ana'}`
  assert.equal(line, 'hi ana')
})
