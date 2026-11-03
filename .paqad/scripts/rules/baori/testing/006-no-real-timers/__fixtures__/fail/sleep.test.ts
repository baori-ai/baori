import assert from 'node:assert/strict'
import { test } from 'node:test'

void test('finishes the run', async () => {
  let done = false
  void Promise.resolve().then(() => { done = true })
  await new Promise((resolve) => setTimeout(resolve, 100))
  assert.ok(done)
})
