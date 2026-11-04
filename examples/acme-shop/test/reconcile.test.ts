import assert from 'node:assert/strict'
import { test } from 'node:test'

import { type Operation, Tool } from 'baori'

import { IssueRefund } from '../tools/IssueRefund.js'

class TakesAReference extends Tool {
  // @ts-expect-error reconcile is given an Operation, so a bare string parameter is refused
  override reconcile(reference: string): string {
    return reference
  }
}

class TakesNothing extends Tool {
  override reconcile(): string {
    return 'asked'
  }
}

class TakesAnOperation extends Tool {
  override reconcile(op: Operation): string {
    return op.id
  }
}

void test('AC-12: reconcile refuses a string parameter under the type check', () => {
  assert.equal(new TakesAReference().reconcile('r-1'), 'r-1')
})

void test('AC-12: a reconcile with no parameter still compiles', () => {
  assert.equal(new TakesNothing().reconcile(), 'asked')
})

void test('AC-12: a reconcile given an Operation reads its id', () => {
  assert.equal(new TakesAnOperation().reconcile({ id: 'op-1' }), 'op-1')
})

void test('AC-24: reconcile finds a refund the fake issued, by its reference', () => {
  const tool = new IssueRefund()
  const outcome = tool.run({ orderId: 'A-1001', amount: 120 })
  assert.deepEqual(tool.reconcile({ id: outcome.reference }), outcome)
})

void test('AC-24: reconcile returns undefined for an unknown id', () => {
  assert.equal(new IssueRefund().reconcile({ id: 'R-unknown' }), undefined)
})
