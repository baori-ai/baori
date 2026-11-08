import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { refundPlan, stepRef } from './events-support.js'
import { again, begin, custom, end, finished, started, unframed } from './story-support.js'

const said = (events: readonly Event[]): readonly (readonly [string, string])[] =>
  unframed(buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false }).beats)
    .slice(1)
    .map(({ kind, caption }) => [kind, caption] as const)

const order = [
  begin(2, 'lookups', 'parallel'),
  begin(3, 'lookups.order'),
  end(4, 'lookups.order', {
    output: { id: '1042', total: 1250, currency: 'EUR', status: 'placed' },
  }),
]

const asked = (seq: number, path: string, approvers: string[]): Event =>
  custom(seq, 'approval.requested', {
    approvalId: `apr_${path}`,
    step: stepRef(path, 'approval'),
    approvers,
    count: approvers.length,
    proposed: { amount: 1250 },
  })

const answered = (seq: number, path: string, fields: object): Event =>
  custom(seq, 'approval.answered', {
    approvalId: `apr_${path}`,
    by: 'sara@acme.example',
    ...fields,
  })

void test('AC-5: a retried step stays one beat and says its answer once', () => {
  const events = [
    started(),
    begin(2, 'type', 'ai'),
    end(3, 'type', { status: 'failed', error: 'x' }),
    again(4, 'type', 'ai'),
    end(5, 'type', { output: 'refund' }),
  ]
  assert.deepEqual(said(events), [
    ['step', 'Classify the ticket: AI reads it and answers “refund”.'],
  ])
})

void test('AC-5: a parallel group sums each branch, and an untrusted AI answer says so', () => {
  const events = [
    started(),
    begin(2, 'type', 'ai'),
    end(3, 'type', { output: 'refund', untrusted: true }),
    ...order.map((event) => ({ ...event, seq: (event.seq ?? 0) + 2 })),
  ]
  assert.deepEqual(said(events), [
    [
      'step',
      'Classify the ticket: AI reads it and answers “refund”. The ticket’s own words are marked untrusted from here on.',
    ],
    [
      'parallel',
      'Look up the order and customer, at the same time: order 1042, 1,250 EUR, placed.',
    ],
  ])
})

void test('AC-5: a fallback after a failed write, and a failed write on its own', () => {
  const failed = [
    started(),
    ...order,
    begin(5, 'refund'),
    end(6, 'refund', { status: 'failed', error: 'payments service unavailable' }),
  ]
  const rescued = [
    ...failed,
    custom(7, 'fallback.used', {
      step: stepRef('refund'),
      fallback: stepRef('refund.manualRefund'),
      error: 'payments service unavailable',
    }),
    begin(8, 'refund.manualRefund'),
    end(9, 'refund.manualRefund', { output: { amount: 120, reference: 'mq_41' } }),
  ]
  const guard = 'A guarded change: it can only send what was approved, at most 2 tries.'
  assert.deepEqual(said(failed).at(-1), [
    'write',
    `Issue the refund: it failed, payments service unavailable. ${guard}`,
  ])
  assert.deepEqual(said(rescued).at(-1), [
    'fallback',
    'It did not work (payments service unavailable), so the fallback takes over: queue a manual refund. 120 EUR, reference mq_41.',
  ])
})

void test('AC-5: a stopped gate says where the run goes', () => {
  const events = [
    started(),
    begin(2, 'unlessFraudOk', 'gate'),
    end(3, 'unlessFraudOk', { status: 'stopped' }),
  ]
  assert.deepEqual(said(events), [
    ['gate', 'Check that it looks clean: no. The run stops here and hands it to the fraud team.'],
  ])
})

void test('AC-5: a declined answer, and two answers of two needed', () => {
  const declined = [
    started(),
    ...order,
    begin(5, 'largeRefund', 'approval'),
    asked(6, 'largeRefund', ['support-lead']),
    answered(7, 'largeRefund', { decision: 'declined', comment: 'No.' }),
  ]
  assert.deepEqual(said(declined).slice(1), [
    [
      'decision',
      'The order total is 1,250, over 100, so the support lead must say yes, within 2 days.',
    ],
    ['answer', 'Sara declined. “No.” The refund stops here.'],
  ])
  const two = [
    started(),
    ...order,
    begin(5, 'fourEyes', 'approval'),
    asked(6, 'fourEyes', ['support-lead', 'finance']),
    answered(7, 'fourEyes', { decision: 'approved', received: 1, needed: 2 }),
    answered(8, 'fourEyes', {
      decision: 'approved',
      by: 'tom@acme.example',
      received: 2,
      needed: 2,
    }),
  ]
  assert.deepEqual(said(two).slice(1), [
    [
      'decision',
      'The order total is 1,250, over 1,000, so the support lead and finance must say yes, both of them, within 2 days.',
    ],
    ['answer', 'Sara approved. That is 1 of 2.'],
    ['answer', 'Tom approved.'],
  ])
})

void test('AC-5: an approval skipped and an approval with no request are skipped beats', () => {
  const skipped = [
    started(),
    begin(2, 'fourEyes', 'approval'),
    custom(3, 'approval.skipped', {
      step: stepRef('fourEyes'),
      reason: 'order total is not over 1000',
    }),
  ]
  assert.deepEqual(said(skipped), [
    [
      'skipped',
      'Not needed: order total is not over 1000, so the support lead and finance are not asked.',
    ],
  ])
  const unasked = [started(), begin(2, 'largeRefund', 'approval'), end(3, 'largeRefund')]
  assert.deepEqual(said(unasked), [
    ['skipped', 'Not needed: the condition did not hold, so the support lead is not asked.'],
  ])
})

void test('AC-5: a long AI text is cut near 90, and a step of an unknown kind says done', () => {
  const long = 'word '.repeat(40).trim()
  const events = [
    started(),
    begin(2, 'reply', 'ai'),
    end(3, 'reply', { output: long }),
    begin(4, 'mystery', 'teleport'),
  ]
  const [reply = ['', ''], mystery] = said(events)
  assert.equal(reply[0], 'step')
  assert.match(reply[1], /^Draft the reply: AI writes “(word ){17}word…”$/)
  assert.deepEqual(mystery, ['step', 'mystery: done.'])
})

void test('AC-5: a stopped run finishes without saying it refunded, with its cost and real time', () => {
  const events = [
    started(),
    begin(2, 'largeRefund', 'approval'),
    end(3, 'largeRefund', { status: 'stopped', error: 'declined by the support lead' }),
    finished(4, {
      outcome: 'stopped',
      stoppedBy: stepRef('largeRefund', 'approval'),
      cost: { money: { amount: 0.0004, currency: 'EUR' } },
      durationMs: 9400,
    }),
  ]
  assert.deepEqual(said(events).at(-1), [
    'finish',
    'Stopped at the approval: declined by the support lead. Nothing was changed. Cost 0.0004 EUR, and the real run took 9.4 seconds.',
  ])
  const bare = [started(), finished(2, { outcome: 'completed' })]
  assert.deepEqual(said(bare), [
    [
      'finish',
      'Done. No person was needed. No cost recorded, and the real run took an unknown time.',
    ],
  ])
})

void test('AC-5: a sub-agent that finds fraud says the plan verdict the other way round', () => {
  const events = [
    started(),
    begin(2, 'fraud', 'agent'),
    custom(3, 'agent.finished', { step: stepRef('fraud') }),
    end(4, 'fraud', { output: { ok: false, score: 0.9 } }),
  ]
  assert.deepEqual(said(events).at(-1), [
    'surface',
    'Back out of the fraud check: it does not look clean (risk score 0.9).',
  ])
})

void test('a risk score is said to two decimals, never with the float noise of a sum', () => {
  const events = [
    started(),
    begin(2, 'fraud', 'agent'),
    custom(3, 'agent.finished', { step: stepRef('fraud') }),
    end(4, 'fraud', { output: { ok: true, score: 0.28250000000000003 } }),
  ]
  assert.match(said(events).at(-1)?.[1] ?? '', /\(risk score 0\.28\)\.$/)
})
