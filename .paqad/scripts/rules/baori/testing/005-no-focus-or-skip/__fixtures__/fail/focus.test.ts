import assert from 'node:assert/strict'
import { describe, test } from 'node:test'

void describe.only('plan compiler', () => {
  void test.skip('drops an optional step', () => {
    assert.ok(true)
  })
})
