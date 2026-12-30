import assert from 'node:assert/strict'
import { test } from 'node:test'

import { reduceAll, reduceRun } from '../src/state/reduce-run.js'
import { actorWords } from '../src/state/actor.js'
import { emptyRun, isLive } from '../src/state/run-state.js'
import { stepOf, custom, made, refundEvents, stepRef } from './events-support.js'

const started = (seq: number, path: string, fields: object = {}) =>
  made(seq, {
    type: 'STEP_STARTED',
    stepName: path,
    step: { ...stepRef(path), attempt: 1 },
    ...fields,
  })

void test('AC-3: largeRefund starting at seq 32 and again at 37 is one step that holds waiting between', () => {
  const events = refundEvents()
  const upTo = (seq: number) => reduceAll(events.filter((event) => (event.seq ?? 0) <= seq))
  assert.equal(stepOf(upTo(32), 'largeRefund')?.status, 'running')
  assert.equal(stepOf(upTo(35), 'largeRefund')?.status, 'waiting')
  assert.equal(stepOf(upTo(36), 'largeRefund')?.status, 'waiting')
  assert.equal(upTo(36).order.filter((path) => path === 'largeRefund').length, 1)
  const after = upTo(37)
  assert.equal(stepOf(after, 'largeRefund')?.starts, 2)
  assert.equal(after.order.filter((path) => path === 'largeRefund').length, 1)
  assert.equal(stepOf(after, 'largeRefund')?.status, 'running')
})

void test('AC-5: an event resent with a seq already seen leaves the state unchanged', () => {
  const events = refundEvents()
  const held = reduceAll(events.slice(0, 20))
  assert.equal(reduceRun(held, events[5] as never), held)
  assert.equal(reduceRun(held, events[19] as never), held)
})

void test('AC-5: an event with no seq takes the next one', () => {
  const event = { ...started(0, 'a'), seq: undefined }
  assert.equal(reduceRun(emptyRun, event as never).lastSeq, 1)
})

void test('FR-27: a step records its input and reads when the stream carries them', () => {
  const run = reduceAll([
    started(1, 'a', { input: { orderId: '1' }, reads: ['x'], readsPartial: true }),
  ])
  const step = stepOf(run, 'a')
  assert.deepEqual(step?.input, { orderId: '1' })
  assert.equal(step.hasInput, true)
  assert.deepEqual(step.reads, ['x'])
  assert.equal(step.readsPartial, true)
})

void test('FR-32: a step with no input on the wire says it has none', () => {
  const run = reduceAll([started(1, 'a')])
  assert.equal(stepOf(run, 'a')?.hasInput, false)
  assert.deepEqual(stepOf(run, 'a')?.reads, [])
})

void test('FR-27: a step finishing records output, error, tries, cost and untrusted', () => {
  const run = reduceAll([
    started(1, 'a'),
    made(2, {
      type: 'STEP_FINISHED',
      stepName: 'a',
      step: { ...stepRef('a'), attempt: 3 },
      status: 'failed',
      output: { x: 1 },
      error: 'it broke\n  at stack line',
      durationMs: 5,
      cost: { tokensIn: 1 },
      untrusted: true,
    }),
  ])
  const step = stepOf(run, 'a')
  assert.equal(step?.status, 'failed')
  assert.equal(step.error, 'it broke')
  assert.equal(step.tries, 3)
  assert.equal(step.durationMs, 5)
  assert.deepEqual(step.cost, { tokensIn: 1 })
  assert.equal(step.untrusted, true)
})

void test('FR-27: a finish with no attempt and no extras keeps what the step had', () => {
  const run = reduceAll([
    started(1, 'a'),
    made(2, { type: 'STEP_FINISHED', stepName: 'a', step: stepRef('a'), status: 'done' }),
  ])
  assert.equal(stepOf(run, 'a')?.tries, 1)
  assert.equal(stepOf(run, 'a')?.hasOutput, false)
})

void test('FR-29: tool call events move the data flag on and off', () => {
  const start = made(2, {
    type: 'TOOL_CALL_START',
    toolCallId: 'a#1',
    toolCallName: 'x',
    step: stepRef('a'),
  })
  const during = reduceAll([started(1, 'a'), start])
  assert.equal(stepOf(during, 'a')?.moving, true)
  const args = made(3, { type: 'TOOL_CALL_ARGS', toolCallId: 'a#1', delta: '{}' })
  const end = made(4, { type: 'TOOL_CALL_END', toolCallId: 'a#1' })
  const result = made(5, {
    type: 'TOOL_CALL_RESULT',
    toolCallId: 'a#1',
    messageId: 'm',
    content: '{}',
  })
  const done = reduceAll([args, end, result], during)
  assert.equal(stepOf(done, 'a')?.moving, false)
})

void test('FR-29: a tool call naming no known step changes no step', () => {
  const run = reduceAll([
    made(1, { type: 'TOOL_CALL_START', toolCallId: 'a#1', toolCallName: 'x' }),
    made(2, { type: 'TOOL_CALL_RESULT', toolCallId: 'nope', messageId: 'm', content: '{}' }),
  ])
  assert.deepEqual(run.steps, {})
})

void test('FR-27: text messages count and a snapshot is kept', () => {
  const run = reduceAll([
    made(1, { type: 'TEXT_MESSAGE_START', messageId: 'm' }),
    made(2, { type: 'TEXT_MESSAGE_CONTENT', messageId: 'm', delta: 'x' }),
    made(3, { type: 'TEXT_MESSAGE_END', messageId: 'm' }),
    made(4, { type: 'STATE_SNAPSHOT', snapshot: { a: 1 } }),
  ])
  assert.equal(run.messages, 1)
  assert.deepEqual(run.snapshot, { a: 1 })
})

void test('FR-27: a run start reads its mode and input, and a start with no input has none', () => {
  const run = reduceAll([
    made(1, {
      type: 'RUN_STARTED',
      agent: 'a',
      version: '1',
      mode: 'fakes',
      threadId: 't',
      input: { a: 1 },
    }),
  ])
  assert.equal(run.status, 'running')
  assert.equal(run.mode, 'fakes')
  assert.deepEqual(run.input, { a: 1 })
  assert.equal(isLive(run.status), true)
  const bare = reduceAll([
    made(1, { type: 'RUN_STARTED', agent: 'a', version: '1', mode: 'live', threadId: 't' }),
  ])
  assert.equal(bare.input, undefined)
})

void test('FR-27: a run finish reads its result, cost, duration and what stopped it', () => {
  const run = reduceAll([
    made(1, {
      type: 'RUN_FINISHED',
      outcome: 'stopped',
      result: 'x',
      cost: { tokensIn: 2 },
      durationMs: 9,
      stoppedBy: stepRef('gate', 'gate'),
    }),
  ])
  assert.equal(run.status, 'stopped')
  assert.equal(run.output, 'x')
  assert.equal(run.durationMs, 9)
  assert.equal(run.stoppedBy, 'gate')
  assert.equal(isLive(run.status), false)
  const bare = reduceAll([made(1, { type: 'RUN_FINISHED', outcome: 'completed' })])
  assert.equal(bare.hasOutput, false)
  assert.equal(bare.cost, undefined)
})

void test('FR-27: a step starting beside a pending approval leaves the run waiting', () => {
  const asked = custom(2, 'approval.requested', {
    approvalId: 'a1',
    step: stepRef('ask', 'approval'),
  })
  const run = reduceAll([started(1, 'x'), asked, started(3, 'y')])
  assert.equal(run.status, 'waiting')
})

void test('AC-29: a RUN_STARTED with no actor reads as not recorded, and one with an actor keeps it', () => {
  const old = { type: 'RUN_STARTED', agent: 'a', version: '1', mode: 'fakes', threadId: 't' }
  const before = reduceRun(emptyRun, made(1, old))
  assert.equal(before.status, 'running')
  assert.equal(actorWords(before.actor), 'not recorded')
  const now = reduceRun(emptyRun, made(1, { ...old, actor: { kind: 'dev' } }))
  assert.equal(actorWords(now.actor), 'dev key')
})

void test('AC-7: each actor kind has its words', () => {
  assert.equal(actorWords({ kind: 'api-key', name: 'desk' }), 'key desk')
  assert.equal(actorWords({ kind: 'api-key' }), 'key unnamed')
  assert.equal(
    actorWords({ kind: 'system', name: 'schedule:nightly-report' }),
    'schedule:nightly-report',
  )
  assert.equal(actorWords({ kind: 'system' }), 'schedule')
  assert.equal(actorWords({ kind: 'user', name: 'google#ann' }), 'google#ann')
  assert.equal(actorWords({ kind: 'user' }), 'a signed-in person')
  assert.equal(actorWords({ kind: 'client', client: 'desk-app' }), 'desk-app')
  assert.equal(actorWords({ kind: 'client', name: 'google#app' }), 'google#app')
  assert.equal(actorWords({ kind: 'client' }), 'an app')
  assert.equal(actorWords({ kind: 'none' }), 'no key')
  assert.equal(actorWords({ kind: 'other' }), 'not recorded')
})
