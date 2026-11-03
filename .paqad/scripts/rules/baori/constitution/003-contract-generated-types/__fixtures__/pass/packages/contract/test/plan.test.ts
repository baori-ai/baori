import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

test('the demo plan names its risk', () => {
  const plan = JSON.parse(readFileSync('examples/demo/plan.json', 'utf8')) as { risk: string }
  assert.equal(plan.risk, 'low')
})
