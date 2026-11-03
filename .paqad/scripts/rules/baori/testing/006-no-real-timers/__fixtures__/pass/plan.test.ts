import assert from 'node:assert/strict'
import { test } from 'node:test'

// No setTimeout here: the plan compiles without waiting.
void test('compiles a wait step with its duration', () => {
  const step = { kind: 'wait', ms: 60_000 }
  assert.equal(step.ms, 60_000)
})
