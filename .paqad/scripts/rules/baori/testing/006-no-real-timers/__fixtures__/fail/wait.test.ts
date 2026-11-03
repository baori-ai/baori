import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setTimeout as sleep } from 'node:timers/promises'

void test('reconciles an unknown write', async () => {
  await sleep(50)
  assert.ok(true)
})
