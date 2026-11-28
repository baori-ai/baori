import assert from 'node:assert/strict'
import { test } from 'node:test'

import { useConnections } from 'baori/testing'

import { ScoreRisk } from '../../app/support/steps/ScoreRisk.js'
import { RecentRefunds } from '../../app/support/tools/RecentRefunds.js'
import { shop } from '../../app/fakes/shop.js'

useConnections({ shop })

void test('AC-10: an id with no refund history counts zero and an order of 140 scores ok', async () => {
  const { count, total } = await new RecentRefunds().run({ customerId: 'C-unknown' })
  assert.deepEqual([count, total], [0, 0])
  assert.equal(new ScoreRisk().run({ count, total, amount: 140 }).ok, true)
})

void test('says one refund in the singular and more refunds in the plural', () => {
  const reasonOf = (count: number): string =>
    new ScoreRisk().run({ count, total: 0, amount: 140 }).reason
  assert.equal(reasonOf(1), '1 refund in the last 90 days')
  assert.equal(reasonOf(3), '3 refunds in the last 90 days')
})
