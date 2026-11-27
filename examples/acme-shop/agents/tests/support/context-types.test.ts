import assert from 'node:assert/strict'
import { test } from 'node:test'

import { step } from 'baori'

import Refund from '../../app/support/agents/refund/Refund.js'
import { LargeRefund } from '../../app/support/approvals/LargeRefund.js'
import { ClassifyTicket } from '../../app/support/steps/ClassifyTicket.js'
import { LookupCustomer } from '../../app/support/tools/LookupCustomer.js'
import { LookupOrder } from '../../app/support/tools/LookupOrder.js'

const lookups = () =>
  new Refund().parallel('lookups', [step(LookupOrder), step(LookupCustomer).optional()])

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

const afterGate = () => new Refund().step(ClassifyTicket).stopUnless((c) => c.type === 'refund')

void test('AC-14: an inline .with after a gate knows the input and the earlier keys', () => {
  const flow = afterGate().parallel('lookups', [
    step(LookupOrder).with((c) => ({ orderId: `${c.input.orderId}-${c.type}` })),
  ])
  assert.equal(flow.record().nodes.length, 3)
})

void test('AC-14: an inline .optional().with after a gate knows the input and the earlier keys', () => {
  const flow = afterGate().parallel('lookups', [
    step(LookupCustomer)
      .optional()
      .with((c) => ({ customerId: `${c.input.customerId}-${c.type}` })),
  ])
  assert.equal(flow.record().nodes.length, 3)
})

void test('AC-14: an inline .with is refused a key no earlier line gives', () => {
  const flow = afterGate().parallel('lookups', [
    step(LookupOrder).with((c) => {
      // @ts-expect-error no line before has the key refund
      const missing: unknown = c.refund
      return { orderId: String(missing) }
    }),
  ])
  assert.equal(flow.record().nodes.length, 3)
})

void test('AC-14: an inline .optional().with is refused a key no earlier line gives', () => {
  const flow = afterGate().parallel('lookups', [
    step(LookupCustomer)
      .optional()
      .with((c) => {
        // @ts-expect-error no line before has the key refund
        const missing: unknown = c.refund
        return { customerId: String(missing) }
      }),
  ])
  assert.equal(flow.record().nodes.length, 3)
})

void test('AC-13: an entry written .with(...).optional() cannot infer c, so .with goes last', () => {
  const flow = afterGate().parallel('lookups', [
    step(LookupCustomer)
      .with((c) => {
        // @ts-expect-error c is unknown here (TS18046): write .with last on a parallel entry
        const input: unknown = c.input
        return { customerId: String(input) }
      })
      .optional(),
  ])
  assert.equal(flow.record().nodes.length, 3)
})

void test('AC-7: every context holds the actor the guard decided, typed from the contract', () => {
  const flow = lookups().output((c) => {
    const kind: 'api-key' | 'system' | 'none' | 'dev' | 'user' | 'client' = c.actor.kind
    const name: string | undefined = c.actor.name
    return { kind, name }
  })
  assert.equal(flow.record().nodes.length, 1)
})
