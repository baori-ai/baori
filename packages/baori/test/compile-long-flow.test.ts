// @obligation AC-901
import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { longFlowWarnings } from '../src/compile/shape/long-flow.js'

const code = (id: string): Step => ({ id, kind: 'code' })
const many = (count: number, prefix = 's'): Step[] =>
  Array.from({ length: count }, (_, i) => code(`${prefix}${String(i)}`))
const planOf = (steps: Step[]): Plan => ({ plan: 1, agent: 'a', version: '1', steps }) as Plan
const group = (count: number): Step =>
  ({ id: 'group', kind: 'parallel', steps: many(count, 'c') }) as Step

void test('AC-901: 15 top-level entries give no warning, 16 warn, naming the file and a sub-agent', () => {
  assert.deepEqual(longFlowWarnings(planOf(many(15)), 'agents/a/A.ts'), [])
  const warned = longFlowWarnings(planOf(many(16)), 'agents/a/A.ts')
  assert.equal(warned.length, 1)
  assert.equal(warned[0]?.file, 'agents/a/A.ts')
  assert.match(warned.map((one) => one.message).join(' '), /sub-agent/)
})

void test('AC-901: a parallel group of 5 gives no warning, 6 warn', () => {
  assert.deepEqual(longFlowWarnings(planOf([group(5)]), 'agents/a/A.ts'), [])
  const warned = longFlowWarnings(planOf([group(6)]), 'agents/a/A.ts')
  assert.equal(warned.length, 1)
  assert.match(warned.map((one) => one.message).join(' '), /parallel group has 6/)
  assert.match(warned.map((one) => one.message).join(' '), /sub-agent/)
})
