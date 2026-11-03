import assert from 'node:assert/strict'
import { test } from 'node:test'

import { step } from 'baori'

import Refund from '../agents/refund/agent.js'
import { LargeRefund } from '../approvals/LargeRefund.js'
import { LookupCustomer } from '../tools/LookupCustomer.js'
import { LookupOrder } from '../tools/LookupOrder.js'

const lookups = () =>
  new Refund().parallel('lookups', [
    step(LookupOrder).with((c) => ({ id: c.input.orderId })),
    step(LookupCustomer)
      .optional()
      .with((c) => ({ id: c.input.customerId })),
  ])

void test('the refund context types the order total and the approved amount as numbers', () => {
  const flow = lookups()
    .approval(LargeRefund)
    .output((c) => {
      const read: readonly [number, number] = [c.order.total, c.largeRefund.amount]
      return { read }
    })
  assert.equal(flow.record().nodes.length, 2)
})

void test('the optional customer lookup may be undefined in the context', () => {
  const flow = lookups().output((c) => {
    // @ts-expect-error the customer lookup is optional, so c.customer may be undefined
    const unsafe: string = c.customer.name
    const safe: string | undefined = c.customer?.name
    return { unsafe, safe }
  })
  assert.equal(flow.record().nodes.length, 1)
})

void test('a key no earlier line gives is not in the context', () => {
  const flow = lookups().output((c) => {
    // @ts-expect-error no line before has the key refund
    const missing: unknown = c.refund
    return { missing }
  })
  assert.equal(flow.record().nodes.length, 1)
})
