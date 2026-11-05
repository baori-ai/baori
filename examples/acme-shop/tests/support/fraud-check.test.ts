import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ScoreRisk } from '../../app/support/steps/ScoreRisk.js'
import { RecentRefunds } from '../../app/support/tools/RecentRefunds.js'

void test('AC-10: an id with no refund history counts zero and an order of 140 scores ok', () => {
  const { count, total } = new RecentRefunds().run({ customerId: 'C-unknown' })
  assert.deepEqual([count, total], [0, 0])
  assert.equal(new ScoreRisk().run({ count, total, amount: 140 }).ok, true)
})
