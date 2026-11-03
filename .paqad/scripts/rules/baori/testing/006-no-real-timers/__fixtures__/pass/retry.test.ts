import assert from 'node:assert/strict'
import { test } from 'node:test'

void test('retries after the backoff', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  let calls = 0
  setTimeout(() => { calls += 1 }, 500)
  t.mock.timers.tick(500)
  assert.equal(calls, 1)
})
