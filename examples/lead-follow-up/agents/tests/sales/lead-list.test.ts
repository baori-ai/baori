import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import { compileAgent } from 'baori'

import { SortLead } from '../../app/sales/steps/SortLead.js'

const root = fileURLToPath(new URL('../..', import.meta.url))

void test('AC-156: the lead list compiles to a tidy step and one loop over the leads, each kept under its own id', async () => {
  const { steps } = await compileAgent({ root, agent: 'lead-list' })
  assert.deepEqual(
    steps.map((step) => `${step.kind}:${step.id}`),
    ['code:list', 'each:sorted'],
  )
  const loop = steps[1]
  assert.ok(loop?.kind === 'each')
  assert.deepEqual(loop.reads, ['list'])
  assert.equal(loop.itemKey, 'id')
})

void test('AC-156: a lead that asks for a price is answered first', () => {
  const sort = new SortLead()
  assert.deepEqual(sort.run({ id: 'a', message: 'Could you send a price list?' }).first, true)
  assert.deepEqual(sort.run({ id: 'b', message: 'I enjoyed your talk.' }).first, false)
})
