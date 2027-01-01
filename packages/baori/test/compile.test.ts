import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkPlan, type Plan, type Step } from '@baori/contract'

import { compileAgent } from '../src/index.js'
import { compile, kindOf, refuses, rootOf } from './__fixtures__/compile.js'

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
  const first = text(await compile('flows/order/order-a.ts', 'Pair'))
  const second = text(await compile('flows/order/order-a.ts', 'Pair'))
  const reordered = text(await compile('flows/order/order-b.ts', 'Pair'))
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
    label: 'unless order total is set',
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
  assert.equal(kindOf(plan, 'shown', 'approval').binds, 'payment')
  assert.equal(kindOf(plan, 'lead', 'approval').binds, 'payment')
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
    ...['plan', 'agent', 'version', 'title', 'risk', 'connections', 'input', 'output'],
    ...['outputReads', 'steps'],
  ])
  assert.deepEqual(helped.reads, ['input.orderId'])
})

void test('a one-field AI or code output is unwrapped and a several-field one is not', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.equal(kindOf(plan, 'kind', 'ai').unwrap, 'kind')
  assert.equal(kindOf(plan, 'tally', 'code').unwrap, 'sum')
  assert.equal(kindOf(plan, 'text', 'ai').unwrap, undefined)
})

void test('an alert target with an @ goes to email', async () => {
  const plan = await compile('flows/happy.ts', 'Alerts')
  assert.deepEqual(plan.onFailed, { action: 'alert', via: { email: 'ops@example.com' } })
  assert.equal(stepOf(plan, 'both')?.title, 'Find order')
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
    condition: { reads: ['payment.ok'], label: 'when payment is ok' },
    via: { slack: '#team' },
    dataClasses: ['internal'],
    reads: ['payment.amount'],
  })
})

const titles = (name: string): Promise<Plan> => compile('flows/titles.ts', name)
const leadTitle = async (name: string): Promise<string | undefined> =>
  stepOf(await titles(name), 'lead')?.title

void test('AC-8: .title on an approval wins over any composed sentence', async () => {
  assert.equal(await leadTitle('TitleGiven'), 'Ask the lead')
})

void test('AC-8: an approval with a given label uses it as the words of its sentence', async () => {
  assert.equal(await leadTitle('LabelGiven'), 'When the lead wants it, lead approves within 7 days')
})

void test('AC-8: an approval with no label takes the words of its condition', async () => {
  assert.equal(
    await leadTitle('WordsDerived'),
    'When order total is over 5, lead approves within 7 days',
  )
})

void test('AC-8: an approval with no condition still says who approves', async () => {
  assert.equal(await leadTitle('NoCondition'), 'Lead approves within 7 days')
})

void test('AC-7: a compound condition reads as words in the title and the label', async () => {
  const lead = stepOf(await titles('Compound'), 'lead')
  assert.equal(
    lead?.title,
    'When order total is over 1 and order id is set, lead approves within 7 days',
  )
  assert.equal(lead.condition?.label, 'when order total is over 1 and order id is set')
})

void test('AC-10: a refused .when keeps its sentence, naming the class title', async () => {
  const message = await refuses(titles('RefusedCondition'), 'impure-mapping')
  assert.equal(
    message,
    'Lead has a mapping on line 2 of the RefusedCondition flow ("Lead", key lead) that throws. ' +
      'Mappings must be pure: read only c and return a value.',
  )
})

void test('AC-12: an approval whose condition reads nothing is refused with no label', async () => {
  const message = await refuses(titles('NoWords'), 'unreadable-condition')
  assert.equal(
    message,
    'Lead on line 2 of the NoWords flow ("Lead", key lead) has a condition too complicated to ' +
      "say in plain words. Write the words yourself: .when('...', (c) => ...).",
  )
})

void test('AC-12: an approval whose condition reads nothing compiles with a label', async () => {
  assert.equal(await leadTitle('NoWordsLabelled'), 'When always, lead approves within 7 days')
})

void test('AC-12: an approval with an empty label reads its condition', async () => {
  assert.equal(
    await leadTitle('EmptyLabel'),
    'When order total is over 5, lead approves within 7 days',
  )
})

const promised = (agent: string): Promise<Plan> =>
  compileAgent({ root: rootOf('bare'), agent, module: 'flow.ts', exportName: 'Bare' })

const disclosure = { on: true, sentence: 'This is an AI agent, not a person.' }

void test('AC-5: the compiled plan carries the agent.yaml promise word for word, after risk', async () => {
  const plan = await promised('promised')
  assert.deepEqual(plan.manifest, {
    job: 'Keep every promise it makes.',
    owner: { team: 'support', person: 'sara@example.com' },
    success: ['An order is found.', 'The answer is kept.'],
    never: ['Find an order twice.'],
    riskDrivers: ['reads orders'],
    disclosure,
  })
  assert.deepEqual(Object.keys(plan.manifest ?? {}), [
    'job',
    'owner',
    'success',
    'never',
    'riskDrivers',
    'disclosure',
  ])
  const keys = Object.keys(plan)
  assert.equal(keys[keys.indexOf('risk') + 1], 'manifest')
  assert.ok(!text(plan).includes('#support'))
})

void test('AC-6: only the top-level plan has a manifest, never an inlined sub-agent plan', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.ok('manifest' in plan)
  const helped = stepOf(plan, 'helped')
  assert.ok(helped?.kind === 'agent')
  assert.ok(!('manifest' in helped.plan))
})

void test('AC-7: a job alone gives { job }, alerts alone give no owner, an empty never stays', async () => {
  assert.deepEqual((await compile('flows/happy.ts', 'Happy')).manifest, {
    job: 'Exercise the compiler.',
    disclosure,
  })
  assert.deepEqual((await promised('quiet')).manifest, {
    job: 'Say little.',
    never: [],
    disclosure,
  })
})

void test('AC-8: a success that is not a list stops with the invalid manifest sentence', async () => {
  const message = await refuses(promised('vague'), 'invalid-manifest')
  assert.match(message, /^app\/agents\/vague\/agent\.yaml is not/)
  assert.match(message, /\/success must be array/)
})

void test('#26: the agent budget park setting reaches the compiled plan', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.ok(checkPlan(plan).ok)
  assert.deepEqual(plan.budget?.park, {
    most: { money: { amount: 5, currency: 'EUR' } },
    wait: '1h',
  })
})
