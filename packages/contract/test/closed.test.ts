import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkEvent, checkManifest, checkPlan, explain } from '../src/index.js'

const common = { timestamp: 1, runId: 'r' }
const step = { id: 'a', path: 'a', kind: 'tool' }
const free = { any: { deep: ['thing', 1] } }

const custom = (name: string, value: object): object => ({ ...common, type: 'CUSTOM', name, value })
const requested = (extra: object): object =>
  custom('approval.requested', {
    approvalId: 'p',
    step,
    approvers: ['a'],
    count: 1,
    ...extra,
  })

const events: readonly [string, object][] = [
  [
    'RUN_STARTED',
    { agent: 'a', version: '1.0.0', mode: 'fakes', actor: { kind: 'dev' }, threadId: 't' },
  ],
  ['RUN_FINISHED', { outcome: 'completed' }],
  ['RUN_ERROR', { message: 'm' }],
  ['STEP_STARTED', { stepName: 'a', step }],
  ['STEP_FINISHED', { stepName: 'a', step, status: 'done' }],
  ['TOOL_CALL_START', { toolCallId: 'i', toolCallName: 'n' }],
  ['TOOL_CALL_ARGS', { toolCallId: 'i', delta: '{}' }],
  ['TOOL_CALL_END', { toolCallId: 'i' }],
  ['TOOL_CALL_RESULT', { toolCallId: 'i', messageId: 'm', content: '{}' }],
  ['TEXT_MESSAGE_CONTENT', { messageId: 'm' }],
  ['STATE_SNAPSHOT', { snapshot: {} }],
  ['CUSTOM', { name: 'approval.skipped', value: {} }],
]

for (const [type, fields] of events) {
  void test(`a ${type} event is valid as it stands, and refused with an unknown field`, () => {
    const event = { ...common, type, ...fields }
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : explain(result.problems))
    assert.equal(checkEvent({ ...event, unknown: 1 }).ok, false)
  })
}

void test('a field of another event type is refused', () => {
  const event = { ...common, type: 'RUN_ERROR', message: 'm', outcome: 'failed' }
  assert.equal(checkEvent(event).ok, false)
})

const maps: readonly [string, object][] = [
  ['STATE_SNAPSHOT snapshot', { ...common, type: 'STATE_SNAPSHOT', snapshot: free }],
  ['CUSTOM value of a name with no shape', custom('approval.skipped', free)],
  ['approval.requested shows', requested({ shows: free })],
  ['approval.requested proposed', requested({ proposed: free })],
  [
    'approval.answered change',
    custom('approval.answered', { approvalId: 'p', decision: 'approved', by: 'a', change: free }),
  ],
]

for (const [name, event] of maps) {
  void test(`the map ${name} takes free-form content`, () => {
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  })
}

const emitted: readonly [string, object][] = [
  [
    'readsPartial on STEP_STARTED',
    { ...common, type: 'STEP_STARTED', stepName: 'a', step, readsPartial: true },
  ],
  [
    'by on write.reconciled',
    { ...custom('write.reconciled', { step, operationId: 'op' }), by: 'a person' },
  ],
]

for (const [name, event] of emitted) {
  void test(`what the guard emits stays valid: ${name}`, () => {
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  })
}

void test('a mistyped readsPartial is refused', () => {
  const event = { ...common, type: 'STEP_STARTED', stepName: 'a', step, readsPartial: 'yes' }
  assert.equal(checkEvent(event).ok, false)
})

const plan = (extra: object, stepExtra: object = {}): unknown => ({
  plan: 1,
  agent: 'demo',
  version: '1.0.0',
  steps: [{ id: 'one', kind: 'code', ...stepExtra }],
  ...extra,
})

void test('metadata on a plan takes free-form content', () => {
  const result = checkPlan(plan({ metadata: free }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('metadata on a step takes free-form content', () => {
  const result = checkPlan(plan({}, { metadata: free }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

const manifest = (extra: object): object => ({
  name: 'refund',
  version: '1.0.0',
  job: 'Refund an order',
  risk: 'low',
  ...extra,
})

void test('AC-19: a knowledge item refuses an unknown field', () => {
  assert.equal(checkManifest(manifest({ knowledge: [{ any: 1 }] })).ok, false)
})

void test('AC-19: memory refuses an unknown field', () => {
  assert.equal(checkManifest(manifest({ memory: { any: 1 } })).ok, false)
})

void test('AC-19: knowledge and memory are lists of grants, so the old placeholders are refused', () => {
  const result = checkManifest(manifest({ knowledge: ['policies:read'], memory: [] }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(checkManifest(manifest({ knowledge: [{}], memory: {} })).ok, false)
})

void test('AC-19: manifest metadata accepts any extra field', () => {
  const result = checkManifest(manifest({ metadata: free }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})
