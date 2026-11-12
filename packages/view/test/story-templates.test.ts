import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event, Plan, Step } from '@baori/contract'

import { reduceAll } from '../src/state/reduce-run.js'
import { buildBeats } from '../src/state/story/beats.js'
import { captionOf } from '../src/state/story/captions.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { made, stepRef } from './events-support.js'
import { begin, custom, end, finished, planOf, started, unframed } from './story-support.js'

const sub: Plan = {
  plan: 1,
  agent: 'sub',
  version: '1',
  steps: [{ id: 'one', kind: 'code', title: 'One' }],
}

const plan = planOf(
  { id: 'g', kind: 'gate', title: 'Go on' },
  { id: 'p', kind: 'parallel', title: 'Both', steps: [{ id: 'a', kind: 'code', title: 'A' }] },
  { id: 'sub', kind: 'agent', agent: 'sub', title: 'Sub', plan: sub },
  { id: 'w', kind: 'wait', title: 'Wait', for: '1h' },
  {
    id: 'out',
    kind: 'tool',
    tool: 't',
    access: 'write',
    title: 'Send',
    orUse: { id: 'b', kind: 'code', title: 'Backup' },
  },
  { id: 'tell', kind: 'notify', title: 'Tell', via: {} },
  { id: 'ask', kind: 'approval', title: 'Ask', approvers: ['ops'], via: {} },
  {
    id: 'big',
    kind: 'approval',
    title: 'Big',
    approvers: ['ops'],
    via: {},
    within: '1d',
    condition: { reads: [], check: { read: 'input.amount', op: '===', value: 'x' } },
  },
  { id: 'calc', kind: 'code', title: 'Calc' },
  {
    id: 'gone',
    kind: 'approval',
    title: 'Gone',
    approvers: ['ops'],
    via: {},
    condition: { reads: [], check: { read: 'nowhere.total', op: '>', value: 1 } },
  },
  ...([] as Step[]),
)

const captions = (events: readonly Event[]): readonly string[] =>
  unframed(buildStory(plan, events, { pace: PACES.fast, reduced: true }).beats).map(
    ({ caption }) => caption,
  )

const one = (events: readonly Event[]): string => captions([started(1, {}), ...events]).at(-1) ?? ''

void test('AC-5: sparse events still give each flow template its plain words', () => {
  assert.equal(captions([started(1, {})])[0], 'A ticket arrives: a ticket.')
  assert.equal(
    one([begin(2, 'g', 'gate'), end(3, 'g')]),
    'Check that Go on: yes, so it carries on.',
  )
  assert.equal(
    one([begin(2, 'g', 'gate'), end(3, 'g', { output: { passed: false } })]),
    'Check that Go on: no. The run stops here.',
  )
  assert.equal(one([begin(2, 'p', 'parallel')]), 'Both, at the same time: .')
  assert.equal(
    one([begin(2, 'sub', 'agent')]),
    'Sub: a small agent of its own, “sub”, with 1 step. Let us look inside.',
  )
  assert.equal(one([begin(2, 'w', 'wait')]), 'Waits 1 hour. Sped up here.')
  assert.equal(
    one([begin(2, 'calc', 'code'), end(3, 'calc', { status: 'failed' })]),
    'Calc failed: no reason given.',
  )
  assert.equal(one([begin(2, 'calc', 'code'), end(3, 'calc')]), 'Calc: done.')
})

void test('AC-5: a write, a fallback and a notify with little to say still say it plainly', () => {
  const guard = 'A guarded change: checked before it leaves.'
  assert.equal(one([begin(2, 'out')]), `Send: sent. ${guard}`)
  assert.equal(
    one([begin(2, 'out'), end(3, 'out', { status: 'failed' })]),
    `Send: it failed, the service said no. ${guard}`,
  )
  assert.equal(
    one([begin(2, 'out'), custom(3, 'fallback.used', { step: stepRef('out') })]),
    'It did not work, so the fallback takes over: backup.',
  )
  assert.equal(
    one([custom(2, 'fallback.used', {})]),
    'It did not work, so the fallback takes over: the backup.',
  )
  assert.equal(one([begin(2, 'tell', 'notify')]), 'Tell.')
  assert.equal(
    one([
      begin(2, 'tell', 'notify'),
      custom(3, 'notify.sent', { step: stepRef('tell'), channel: 'email' }),
    ]),
    'Tell in email: “”.',
  )
})

const surfaced = (output: object): string =>
  one([
    begin(2, 'sub', 'agent'),
    custom(3, 'agent.finished', { step: stepRef('sub') }),
    end(4, 'sub', { output }),
  ])

void test('AC-5: a surface with no described verdict says clear or not clear', () => {
  assert.equal(surfaced({ ok: true }), 'Back out of the sub: all clear.')
  assert.equal(surfaced({ ok: false }), 'Back out of the sub: not clear.')
  assert.equal(surfaced({}), 'Back out of the sub: .')
})

const asked = (seq: number, path: string, value: object = {}): Event =>
  custom(seq, 'approval.requested', {
    approvalId: `apr_${path}`,
    step: stepRef(path, 'approval'),
    ...value,
  })

void test('AC-5: decisions read their check, their people and their count from the plan when the event is silent', () => {
  assert.equal(
    one([begin(2, 'ask', 'approval'), asked(3, 'ask', { approvers: 'ops' })]),
    'Ops must say yes.',
  )
  assert.equal(
    captions([started(1, { amount: 'y' }), begin(2, 'big', 'approval'), asked(3, 'big')]).at(-1),
    'The amount is y, === x, so ops must say yes, within 1 day.',
  )
  assert.equal(
    one([begin(2, 'gone', 'approval'), asked(3, 'gone')]),
    'The nowhere total is undefined, over 1, so ops must say yes.',
  )
})

void test('AC-5: answers, expiry and skips with little to say', () => {
  const answer = (seq: number, value: object): Event =>
    custom(seq, 'approval.answered', { approvalId: 'apr_ask', ...value })
  const asking = [begin(2, 'ask', 'approval'), asked(3, 'ask')]
  assert.equal(one([...asking, answer(4, { decision: 'approved' })]), 'Someone approved.')
  assert.equal(
    one([custom(2, 'approval.expired', { step: stepRef('calc') })]),
    'Nobody answered in time, so the run stops safely. No money moved.',
  )
  const context = { plan, events: [], run: reduceAll([]) }
  assert.equal(
    captionOf(context, { kind: 'skipped', focus: 'calc', from: 0, to: 0 }),
    'Not needed: the condition did not hold, so a person is not asked.',
  )
  const two = [
    ...asking,
    answer(4, { decision: 'approved', by: 'a@x' }),
    answer(5, { decision: 'approved', by: 'b@x' }),
    finished(6, { outcome: 'completed' }),
  ]
  assert.equal(
    one(two),
    'Done. 2 people approved. No cost recorded, and the real run took an unknown time.',
  )
})

void test('AC-5: a stopped finish names a check, a step or nothing at all', () => {
  const stopped = (fields: object, before: readonly Event[] = []): string =>
    one([...before, finished(9, { outcome: 'stopped', durationMs: 120_000, ...fields })])
  const gate = [
    begin(2, 'g', 'gate'),
    end(3, 'g', { status: 'stopped' }),
    custom(4, 'gate.stopped', { step: stepRef('g'), action: { reason: 'not this one' } }),
  ]
  assert.equal(
    stopped({ stoppedBy: stepRef('g', 'gate') }, gate),
    'Stopped at the check: not this one. Nothing was changed. No cost recorded, and the real run took 2 minutes.',
  )
  assert.equal(
    stopped({ stoppedBy: stepRef('calc', 'code') }),
    'Stopped at the step. Nothing was changed. No cost recorded, and the real run took 2 minutes.',
  )
  assert.equal(
    stopped({}),
    'Stopped. Nothing was changed. No cost recorded, and the real run took 2 minutes.',
  )
})

void test('AC-4: an answer or custom event with no step still lands in exactly one beat', () => {
  const loose = { type: 'TOOL_CALL_END', timestamp: 1, runId: 'r', toolCallId: 'x' } as Event
  const beats = buildBeats(plan, [
    loose,
    custom(2, 'approval.answered', {}),
    made(3, { type: 'STEP_STARTED', stepName: 'calc', step: stepRef('calc', 'code') }),
  ])
  assert.deepEqual(
    beats.map(({ kind, focus, from, to }) => [kind, focus, from, to]),
    [
      ['enter', 'entry', 0, 1],
      ['answer', 'entry', 1, 2],
      ['step', 'calc', 2, 3],
    ],
  )
  assert.deepEqual(buildBeats(plan, [custom(1, 'approval.answered', {})])[0]?.focus, 'all')
})

void test('AC-5: a template on a step of another kind keeps to plain words', () => {
  const context = { plan, events: [], run: reduceAll([]) }
  const at = (kind: Parameters<typeof captionOf>[1]['kind']): string =>
    captionOf(context, { kind, focus: 'calc', from: 0, to: 0 })
  assert.equal(at('parallel'), 'Calc, at the same time: .')
  assert.equal(
    at('dive'),
    'Calc: a small agent of its own, “sub-agent”, with 0 steps. Let us look inside.',
  )
  assert.equal(at('wait'), 'Waits . Sped up here.')
  assert.equal(at('decision'), 'A person must say yes.')
})
