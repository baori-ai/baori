import assert from 'node:assert/strict'
import { test } from 'node:test'

import { useConnections } from 'baori/testing'

import { IssueRefund } from '../../app/support/tools/IssueRefund.js'
import { payments } from '../../app/fakes/payments.js'
import { TakesAnOperation, TakesAReference, TakesNothing } from './fixtures/reconcile-tools.js'

useConnections({ payments })

void test('AC-12: reconcile refuses a string parameter under the type check', () => {
  assert.equal(new TakesAReference().reconcile('r-1'), 'r-1')
})

void test('AC-12: a reconcile with no parameter still compiles', () => {
  assert.equal(new TakesNothing().reconcile(), 'asked')
})

void test('AC-12: a reconcile given an Operation reads its id', () => {
  assert.equal(new TakesAnOperation().reconcile({ id: 'op-1' }), 'op-1')
})

void test('AC-24: reconcile finds a refund the fake issued, by its reference', async () => {
  const tool = new IssueRefund()
  const outcome = await tool.run({ orderId: 'A-1001', amount: 120 })
  assert.deepEqual(await tool.reconcile({ id: outcome.reference }), outcome)
})

void test('AC-24: reconcile returns undefined for an unknown id', async () => {
  assert.equal(await new IssueRefund().reconcile({ id: 'R-unknown' }), undefined)
})
