import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkPlan, explain, walkPlan, type Plan, type Step } from '@baori/contract'
import { approvers } from '../../config/approvers.js'
import { compileShop, lineDiff } from './fixtures/project.js'

const target = fileURLToPath(
  new URL('../../../../packages/contract/examples/refund/plan.json', import.meta.url),
)
const source = readFileSync(
  new URL('../../app/support/agents/refund/Refund.ts', import.meta.url),
  'utf8',
)
const verdictSource = readFileSync(
  new URL('../../app/support/schemas/Verdict.ts', import.meta.url),
  'utf8',
)
const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps.find((step) => step.id === id)

// plan.json is laid out by Prettier, which format:check holds it to, so the two are compared as JSON: the same keys in
// the same order with the same values, written again by the same JSON.stringify.
void test('AC-5: the refund agent compiles to the example plan, key for key and in order', async () => {
  const plan = await compileShop('refund')
  const want = JSON.stringify(JSON.parse(readFileSync(target, 'utf8')), null, 2)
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
  const { namespace, module, budget, onFailed, manifest, parkThreshold, modelCallback, ...rest } =
    alone
  assert.deepEqual([namespace, budget, onFailed], ['com.acme', undefined, undefined])
  assert.deepEqual([parkThreshold, modelCallback], [30, '30m'])
  assert.equal(module, 'support')
  assert.deepEqual(manifest, {
    job: "Score how likely a refund is to be fraud, from the customer's recent refunds.",
    owner: { team: 'support' },
  })
  assert.equal(inline.plan.module, undefined)
  assert.ok(!('module' in inline.plan))
  assert.ok(!('manifest' in inline.plan))
  // The park threshold and the model callback deadline belong to the top plan only.
  assert.ok(!('parkThreshold' in inline.plan))
  assert.ok(!('modelCallback' in inline.plan))
  assert.equal(JSON.stringify(inline.plan), JSON.stringify(rest))
})

void test('AC-4: the refund agent writes no .title, Begin, .as, override, or label', () => {
  for (const banned of ['.title(', 'Begin', '.as(', 'override', ".when('", ".stopUnless('"]) {
    assert.ok(!source.includes(banned), `Refund.ts still has ${banned}`)
  }
})

void test('AC-2: the refund agent writes at most two .with lines for its steps', () => {
  const remembers = source.split('.remember(').length - 1
  assert.equal(source.split('.with(').length - 1 - remembers, 2)
})

const paragraph = [
  'Recall customer notes',
  'Search policies',
  'Classify the ticket',
  'Stop unless type is refund, otherwise hand it to support',
  'Look up the order and customer, if you can',
  'Check for fraud',
  'Stop unless it looks clean, otherwise hand it to fraud team',
  'When order total is over 100, support lead approves within 2 days',
  'When order total is over 1000, support lead and finance approve within 2 days',
  'Wait 10 minutes',
  'Issue the refund, 2 tries, or queue a manual refund',
  'Draft the reply, or use the template reply',
  'Remember customer notes',
  'Put a returning customer first',
  'Tell the team',
]

void test('AC-1: the refund titles read top to bottom as the agreed paragraph', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(
    plan.steps.map((step) => step.title),
    paragraph,
  )
})

const fieldsNamed = (plan: Plan, field: string): string[] =>
  [...JSON.stringify(plan).matchAll(new RegExp(`"${field}":"([^"]*)"`, 'g'))].map(
    ([, value = '']) => value,
  )

void test('AC-1: the nested titles stay as they were', async () => {
  const titles = fieldsNamed(await compileShop('refund'), 'title')
  for (const nested of [
    'Look up the order',
    'Look up the customer, if you can',
    'Fraud check',
    'Count recent refunds',
    'Score the risk',
    'Queue a manual refund',
    'Use the template reply',
  ]) {
    assert.ok(titles.includes(nested), nested)
  }
})

void test('AC-2: no refund title holds code', async () => {
  for (const title of fieldsNamed(await compileShop('refund'), 'title')) {
    assert.doesNotMatch(title, /&&|\|\||!|\?\.|\bc\.|\binput\.|[<>=]|[a-z][A-Z]/, title)
  }
})

void test('AC-3: no refund title or label names a currency', async () => {
  const plan = await compileShop('refund')
  for (const words of [...fieldsNamed(plan, 'title'), ...fieldsNamed(plan, 'label')]) {
    assert.doesNotMatch(words, /\b(EUR|USD|GBP|euro|dollar|pound)s?\b|[€$£]/i, words)
  }
})

void test('AC-13: the example plan carries the description of the fraud result', () => {
  const plan = readFileSync(target, 'utf8')
  assert.match(plan, /"type": "boolean",\s+"description": "it looks clean"/)
})

void test('AC-18: the fraud result supplies its words through meta, not describe', () => {
  assert.ok(verdictSource.includes(".meta({ description: 'it looks clean' })"))
  assert.equal(verdictSource.includes('.describe('), false)
})

void test('AC-19: the fraud gate label is the only refund label with new words', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual(fieldsNamed(plan, 'label'), [
    'unless type is refund',
    'unless it looks clean',
    'when order total is over 100',
    'when order total is over 1000',
    'when customer notes contacts is over 0',
  ])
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
      'customerNotes',
      'policies',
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
      'rememberCustomerNotes',
      'secondContact',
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

void test('AC-36: only the two approvals carry a check, as data the guard can read', async () => {
  const plan = await compileShop('refund')
  const checked: [string, unknown][] = []
  walkPlan(plan, (step) => {
    const check = 'condition' in step ? step.condition.check : undefined
    if (check !== undefined) checked.push([step.id, check])
  })
  assert.deepEqual(checked, [
    ['largeRefund', { read: 'order.total', op: '>', value: 100 }],
    ['fourEyes', { read: 'order.total', op: '>', value: 1000 }],
  ])
})

void test('AC-43: the large refund asks through the slack connection beside the console', async () => {
  const plan = await compileShop('refund')
  assert.deepEqual((stepOf(plan, 'largeRefund') as { via?: unknown } | undefined)?.via, {
    email: true,
    slack: '#refund-approvals',
  })
  assert.deepEqual(approvers.sara, { roles: ['support-lead'], slack: 'U01SUPPORT1' })
})
