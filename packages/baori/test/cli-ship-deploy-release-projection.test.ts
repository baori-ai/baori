import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { projectionOf } from '../src/release/projection.js'
import { kitCases } from './release/release-support.js'

// @obligation AC-20
void test('AC-20: the projection of every kit case equals the projection the kit writes', () => {
  const cases = kitCases()
  assert.ok(cases.length >= 2)
  for (const one of cases) assert.deepEqual(projectionOf(one.plans), one.projection, one.name)
})

// @obligation AC-20
void test('AC-20: an agent with no money budget per run is refused with the fix', () => {
  const plan = { plan: 1, agent: 'loose', version: '1.0.0', steps: [] } as unknown as Plan
  assert.throws(
    () => projectionOf([plan]),
    (error: Error & { code?: string }) =>
      error.code === 'release-no-budget' && error.message.includes('Add budget: run: money'),
  )
})
