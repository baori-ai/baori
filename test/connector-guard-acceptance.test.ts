import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorProofs } from './connectors/guard-proofs.js'
import { goProofs } from './go-proofs/runner.js'

goProofs(connectorProofs)

void test('AC-16, AC-20, AC-29, AC-30, AC-31, AC-32, AC-33, AC-34, AC-41, AC-58: each criterion the guard proves in Go is in the proof table', () => {
  const proven = [
    'AC-16',
    'AC-20',
    'AC-29',
    'AC-30',
    'AC-31',
    'AC-32',
    'AC-33',
    'AC-34',
    'AC-41',
    'AC-58',
  ]
  assert.deepEqual(Object.keys(connectorProofs).sort(), proven)
  for (const tests of Object.values(connectorProofs)) assert.ok(tests.length > 0)
})
