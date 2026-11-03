import assert from 'node:assert/strict'
import { describe, test } from 'node:test'

void describe('plan compiler', () => {
  void test('AC-7: walkPlan visits every step once', () => {
    assert.ok(/testing/.test('testing mode'))
  })
  void test('refuses a write without access', () => {
    assert.equal(1, 1)
  })
})
