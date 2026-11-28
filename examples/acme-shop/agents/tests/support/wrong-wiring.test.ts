import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileShop, refusal } from './fixtures/project.js'

const unwired = (exportName: string) =>
  compileShop('refund', { module: 'tests/support/fixtures/unwired-refund.ts', exportName })

void test('AC-8: the reply line without .with names the step, field and holders', async () => {
  const error = await refusal(unwired('UnwiredReply'))
  assert.equal(error.code, 'ambiguous-input')
  assert.equal(
    error.message,
    'DraftRefundReply needs amount on line 10 of the Refund flow ("Draft the reply, or use the ' +
      'template", key reply), but refund and largeRefund both hold amount there. Pick one with ' +
      '.with((c) => ({ amount: c.refund.amount })).',
  )
})

void test('AC-8: a fraud check with no order gives no plan and one sentence on total', async () => {
  const error = await refusal(unwired('UnwiredFraud'))
  assert.equal(error.code, 'missing-input')
  assert.match(error.message, /^FraudCheck needs total on line 3 of the Refund flow/)
  assert.doesNotMatch(error.message, /\n|\/Users\/|at /)
})
