import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkPlan, type Plan, type Step } from '@baori/contract'

import { compileAgent } from '../src/index.js'
import { compile, rootOf } from './__fixtures__/compile.js'

const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps.find((step) => step.id === id)
const text = (plan: Plan): string => JSON.stringify(plan, null, 2)

void test('the full fixture flow compiles to a plan checkPlan accepts', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.ok(checkPlan(plan).ok)
  assert.deepEqual(
    plan.steps.map((step) => step.id),
    [
      'kind',
      'unlessKind',
      'lookups',
      'helped',
      'shown',
      'lead',
      'wait',
      'payment',
      'tally',
      'text',
      'paid',
    ],
  )
})

void test('compiling twice or with the classes reordered gives the same bytes (AC-3)', async () => {
  const first = text(await compile('flows/order-a.ts', 'Pair'))
  const second = text(await compile('flows/order-a.ts', 'Pair'))
  const reordered = text(await compile('flows/order-b.ts', 'Pair'))
  assert.equal(second, first)
  assert.equal(reordered, first)
})

void test('a label given first is the gate label and its title', async () => {
  const gate = stepOf(await compile('flows/happy.ts', 'Happy'), 'unlessKind')
  assert.deepEqual(gate, {
    id: 'unlessKind',
    kind: 'gate',
    title: 'Stop unless it is a refund',
    condition: { reads: ['kind'], label: 'it is a refund' },
    otherwise: { action: 'stop' },
  })
})

void test('gate ids and labels are derived from what the condition reads', async () => {
  const plan = await compile('flows/happy.ts', 'Stops')
  assert.deepEqual(stepOf(plan, 'unlessOrderTotal')?.condition, {
    reads: ['order.total'],
    label: 'unless order total',
  })
  assert.equal(stepOf(plan, 'unlessOrderId')?.condition?.label, 'unless order id is not x')
  assert.deepEqual(stepOf(plan, 'unlessOrderTotal')?.otherwise, {
    action: 'stop',
    reason: 'nothing to pay',
  })
  assert.deepEqual(plan.onFailed, { action: 'stop', reason: 'broken' })
})

void test('each approval binds the next write after it', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.equal(
    stepOf(plan, 'shown')?.kind === 'approval' && stepOf(plan, 'shown')?.binds,
    'payment',
  )
  assert.equal(stepOf(plan, 'lead')?.kind === 'approval' && stepOf(plan, 'lead')?.binds, 'payment')
})

void test('an approval shows what show(c) reads and holds those fields', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  const shown = stepOf(plan, 'shown')
  assert.ok(shown?.kind === 'approval')
  assert.deepEqual(shown.shows, ['order.id', 'order.total'])
  assert.deepEqual(stepOf(plan, 'payment')?.reads, ['order.id', 'shown.amount'])
})

void test('a fallback sits inline and inherits the reads and unique paths', async () => {
  const payment = stepOf(await compile('flows/happy.ts', 'Happy'), 'payment')
  assert.ok(payment?.kind === 'tool')
  const fallback = payment.orUse
  assert.ok(fallback?.kind === 'tool')
  assert.equal(fallback.id, 'payLater')
  assert.deepEqual(fallback.reads, payment.reads)
  assert.deepEqual(fallback.unique, ['order.id'])
  assert.equal(fallback.retry, undefined)
  assert.deepEqual(payment.unique, ['order.id'])
  assert.equal(payment.reconcile, true)
  assert.equal(payment.approval, 'shown')
})

void test('a sub-agent compiles inline without namespace, budget and onFailed', async () => {
  const helped = stepOf(await compile('flows/happy.ts', 'Happy'), 'helped')
  assert.ok(helped?.kind === 'agent')
  assert.equal(helped.title, 'Help out')
  assert.equal(helped.plan.title, 'Assist')
  assert.deepEqual(Object.keys(helped.plan), [
    ...['plan', 'agent', 'version', 'title', 'risk', 'input', 'output', 'outputReads', 'steps'],
  ])
  assert.deepEqual(helped.reads, ['input.orderId'])
})

void test('a one-field AI or code output is unwrapped and a several-field one is not', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.equal(stepOf(plan, 'kind')?.kind === 'ai' && stepOf(plan, 'kind')?.unwrap, 'kind')
  assert.equal(stepOf(plan, 'tally')?.kind === 'code' && stepOf(plan, 'tally')?.unwrap, 'sum')
  assert.equal(stepOf(plan, 'text')?.kind === 'ai' && stepOf(plan, 'text')?.unwrap, undefined)
})

void test('an alert target with an @ goes to email', async () => {
  const plan = await compile('flows/happy.ts', 'Alerts')
  assert.deepEqual(plan.onFailed, { action: 'alert', via: { email: 'ops@example.com' } })
  assert.equal(stepOf(plan, 'both')?.title, 'Both')
})

void test('a project without baori.config.ts compiles with no namespace and no hosts', async () => {
  const plan = await compileAgent({
    root: rootOf('bare'),
    agent: 'bare',
    module: 'flow.ts',
    exportName: 'Bare',
  })
  assert.equal(plan.namespace, undefined)
  const order = stepOf(plan, 'order')
  assert.ok(order?.kind === 'tool')
  assert.equal(order.hosts, undefined)
  assert.equal(order.service, undefined)
})

void test('a notify line takes its channel from agent.yaml, reads from its message', async () => {
  const paid = stepOf(await compile('flows/happy.ts', 'Happy'), 'paid')
  assert.deepEqual(paid, {
    id: 'paid',
    kind: 'notify',
    title: 'Paid',
    notification: 'paid',
    condition: { reads: ['payment.ok'], label: 'when payment ok' },
    via: { slack: '#team' },
    dataClasses: ['internal'],
    reads: ['payment.amount'],
  })
})
