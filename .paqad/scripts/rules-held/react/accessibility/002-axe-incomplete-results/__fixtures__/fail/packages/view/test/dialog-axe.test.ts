import { test } from 'node:test'
import assert from 'node:assert/strict'

declare const axe: { run: () => Promise<{ violations: unknown[] }> }

void test('the dialog passes axe', async () => {
  const result = await axe.run()
  assert.deepEqual(result.violations, [], 'incomplete')
})
