import assert from 'node:assert/strict'
import { test } from 'node:test'

import { defineConfig } from '../src/index.js'
import { kindOf } from './__fixtures__/compile.js'
import { allGrants, compileMemoryDesk, refusal } from './cases/memory-support.js'

const recall = '.recall(CustomerNotes).about((c) => c.input.customerId)'

const withConfig = (memory: string): Record<string, string> => ({
  'baori.config.ts': `export const config = { memory: ${memory} }\n`,
})

void test('AC-63: baori.config.ts overrides the keepDays of a memory by its grant name for the environment it builds', async () => {
  const files = withConfig(`{ 'customer-notes': { keepDays: 30 } }`)
  const { plan } = await compileMemoryDesk({ flow: recall, ...allGrants, files })
  assert.equal(kindOf(plan, 'notes', 'memory').keepDays, 30)
})

void test('AC-63: a memory baori.config.ts does not name keeps the keepDays of its class', async () => {
  const files = withConfig(`{ 'other-notes': { keepDays: 30 } }`)
  const { plan } = await compileMemoryDesk({ flow: recall, ...allGrants, files })
  assert.equal(kindOf(plan, 'notes', 'memory').keepDays, undefined)
})

void test('AC-63: a keepDays in baori.config.ts that is not a whole number above 0 fails the build', async () => {
  const files = withConfig(`{ 'customer-notes': { keepDays: 0 } }`)
  const message = await refusal(
    compileMemoryDesk({ flow: recall, ...allGrants, files }),
    'config-bad-keep-days',
  )
  assert.match(message, /memory\['customer-notes'\]\.keepDays = 0, but keepDays is a whole number/)
})

void test('AC-63: defineConfig types the memory retention of each environment', () => {
  const config = defineConfig({ memory: { 'customer-notes': { keepDays: 7 } } })
  assert.equal(config.memory?.['customer-notes']?.keepDays, 7)
})
