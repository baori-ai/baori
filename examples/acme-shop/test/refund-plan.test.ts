import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkPlan, explain, type Plan, type Step } from '@baori/contract'
import { compileShop, lineDiff } from './fixtures/project.js'

const target = fileURLToPath(
  new URL('../../../packages/contract/examples/refund/plan.json', import.meta.url),
)
const source = readFileSync(new URL('../agents/refund/agent.ts', import.meta.url), 'utf8')
const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps.find((step) => step.id === id)

void test('AC-3: the refund agent compiles to the bytes of the example plan', async () => {
  const plan = await compileShop('refund')
  const want = readFileSync(target, 'utf8')
  const got = JSON.stringify(plan, null, 2)
  assert.ok(got === want, `the compiled plan differs from plan.json:\n${lineDiff(want, got)}`)
})

void test('the compiled refund plan passes checkPlan', async () => {
  const checked = checkPlan(await compileShop('refund'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
})

void test('the inlined fraud check equals the one compiled alone', async () => {
  const refund = await compileShop('refund')
  const alone = await compileShop('fraud-check')
  const inline = refund.steps.find((step) => step.kind === 'agent')
  assert.ok(inline?.kind === 'agent')
  const { namespace, budget, onFailed, ...rest } = alone
  assert.deepEqual([namespace, budget, onFailed], ['com.acme', undefined, undefined])
  assert.equal(JSON.stringify(inline.plan), JSON.stringify(rest))
})

void test('AC-2: the refund agent writes no .title, Begin, .as, or override', () => {
  for (const banned of ['.title(', 'Begin', '.as(', 'override']) {
    assert.ok(!source.includes(banned), `agent.ts still has ${banned}`)
  }
})

void test('AC-2: the refund agent writes at most two .with lines', () => {
  assert.equal(source.split('.with(').length - 1, 2)
})

void test('AC-4: the approval and lookups titles are the ones the compiler derives', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(
    ['largeRefund', 'fourEyes', 'lookups'].map((id) => stepOf(plan, id)?.title),
    [
      'When order total is over 100, support lead approves within 2 days',
      'When order total is over 1000, support lead and finance approve within 2 days',
      'Look up the order and customer, if you can',
    ],
  )
})

void test('the gates read as sentences', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(
    ['unlessType', 'unlessFraudOk'].map((id) => stepOf(plan, id)?.title),
    [
      'Stop unless type is refund, otherwise hand it to support',
      'Stop unless it looks clean, otherwise hand it to fraud team',
    ],
  )
})

void test('AC-17: the refund plan takes the default ids for its wait and notification', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(
    ['wait', 'refundIssued'].map((id) => stepOf(plan, id)?.kind),
    ['wait', 'notify'],
  )
})

void test('AC-9: the fraud step reads the ticket customer id and the order total', async () => {
  const fraud = stepOf(await compileShop('refund'), 'fraud')
  assert.deepEqual(fraud?.kind === 'agent' && fraud.reads, ['input.customerId', 'order.total'])
})

void test('the refund flow keeps its steps in order', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(
    plan.steps.map((step) => step.id),
    [
      'type',
      'unlessType',
      'lookups',
      'fraud',
      'unlessFraudOk',
      'largeRefund',
      'fourEyes',
      'wait',
      'refund',
      'reply',
      'refundIssued',
    ],
  )
})

const fieldOf = (plan: Plan, id: string, field: string): unknown =>
  Reflect.get(stepOf(plan, id) ?? {}, field)

void test('the refund flow keeps its two hand-overs', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(fieldOf(plan, 'unlessType', 'otherwise'), { action: 'handover', to: 'support' })
  assert.deepEqual(fieldOf(plan, 'unlessFraudOk', 'otherwise'), {
    action: 'handover',
    to: 'fraud-team',
  })
})

void test('the refund write keeps two tries, then a manual refund', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(fieldOf(plan, 'refund', 'retry'), { tries: 2 })
  assert.equal(Reflect.get(Object(fieldOf(plan, 'refund', 'orUse')), 'id'), 'manualRefund')
})

void test('the reply keeps its template fallback', async () => {
  const plan = await compileShop('refund')
  assert.equal(Reflect.get(Object(fieldOf(plan, 'reply', 'orUse')), 'id'), 'templateReply')
})

void test('the approvals keep their two days and the wait its ten minutes', async () => {
  const plan = await compileShop('refund')
  assert.equal(fieldOf(plan, 'largeRefund', 'within'), '2d')
  assert.equal(fieldOf(plan, 'fourEyes', 'within'), '2d')
  assert.equal(fieldOf(plan, 'wait', 'for'), '10m')
})

void test('a failure still alerts the support channel', async () => {
  const { onFailed } = await compileShop('refund')
  assert.deepEqual(onFailed, { action: 'alert', via: { slack: '#support-ai' } })
})
