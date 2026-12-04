import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { nextPath } from '../src/diagram/journey/next-step.js'
import {
  agentName,
  gateElse,
  gateQuestion,
  plainKind,
  plainStatus,
} from '../src/diagram/journey/plain-words.js'
import { UNKNOWN_KIND } from '../src/diagram/words.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun, type RunState } from '../src/state/run-state.js'
import { refundEvents, refundPlan } from './events-support.js'

const plan = refundPlan()
const stepNamed = (id: string): Step => {
  const found = plan.steps.find((known) => known.id === id)
  assert.ok(found !== undefined, id)
  return found
}

const step = (fields: object): Step => ({ id: 's', title: 'A step', ...fields }) as Step

void test('AC-4: AI steps say their model in plain words', () => {
  assert.equal(plainKind(step({ kind: 'ai', model: 'cheap' })), 'AI · quick model')
  assert.equal(plainKind(step({ kind: 'ai', model: 'strong' })), 'AI · strong model')
  assert.equal(plainKind(step({ kind: 'ai' })), 'AI')
})

void test('AC-4: tools say whether they look up or change data', () => {
  assert.equal(plainKind(step({ kind: 'tool', access: 'read' })), 'Looks up')
  assert.equal(plainKind(step({ kind: 'tool', access: 'write' })), 'Changes data')
})

void test('AC-4: every other kind has its plain word, and an unknown kind keeps the marker', () => {
  const words = {
    code: 'Rule',
    gate: 'Check',
    approval: 'A person decides',
    wait: 'Waits',
    waitFor: 'Waits',
    notify: 'Tells',
    agent: 'Small agent',
    parallel: 'Both at once',
  }
  for (const [kind, word] of Object.entries(words)) assert.equal(plainKind(step({ kind })), word)
  assert.equal(plainKind(step({ kind: 'teleport' })), UNKNOWN_KIND)
  assert.equal(plainKind(step({ kind: 'knowledge' })), 'Reads')
  assert.equal(plainKind(step({ kind: 'memory', verb: 'recall' })), 'Recalls')
  assert.equal(plainKind(step({ kind: 'memory', verb: 'remember' })), 'Notes down')
})

// @obligation AC-1305
void test('AC-1305: every plan step kind has a plain word, none reads UNKNOWN_KIND', () => {
  const kinds = [
    'tool',
    'ai',
    'code',
    'gate',
    'approval',
    'notify',
    'wait',
    'waitFor',
    'agent',
    'memory',
    'knowledge',
    'parallel',
    'sequence',
    'each',
    'reduce',
    'research',
  ]
  for (const kind of kinds) assert.notEqual(plainKind(step({ kind })), UNKNOWN_KIND, kind)
  assert.equal(plainKind(step({ kind: 'memory' })), 'Remembers')
  assert.equal(plainKind(step({ kind: 'knowledge' })), 'Looks it up')
  assert.equal(plainKind(step({ kind: 'reduce' })), 'Combines')
  assert.equal(plainKind(step({ kind: 'research' })), 'Researches')
})

void test('AC-4: each status has its plain word, the next step says Next, and idle says nothing', () => {
  assert.deepEqual(
    (
      ['running', 'waiting', 'done', 'failed', 'skipped', 'stopped', 'parked', 'unknown'] as const
    ).map(plainStatus),
    ['Working', 'Waiting', 'Done', 'Failed', 'Not needed', 'Stopped', 'Parked', 'Outcome unknown'],
  )
  assert.equal(plainStatus('next'), 'Next')
  assert.equal(plainStatus('idle'), '')
})

void test('a gate says what it checks without unless, and where it would hand the ticket', () => {
  const gate = stepNamed('unlessFraudOk')
  assert.equal(gateQuestion(gate), 'it looks clean')
  assert.equal(gateElse(gate), 'No: to fraud team')
  assert.equal(gateQuestion(step({ kind: 'gate' })), 'A step')
  assert.equal(gateQuestion({ id: 'bare', kind: 'gate' } as unknown as Step), 'bare')
  assert.equal(gateElse(step({ kind: 'gate' })), undefined)
})

void test('a sub-agent is named by its own plan, else by its step', () => {
  const fraud = stepNamed('fraud')
  assert.equal(agentName(fraud), 'Fraud check')
  assert.equal(agentName(step({ kind: 'agent' })), 'A step')
  assert.equal(agentName({ id: 'bare', kind: 'agent' } as Step), 'bare')
})

const events = refundEvents()
const upTo = (count: number): RunState => reduceAll(events.slice(0, count))

void test('AC-5: no step is next before the run starts or after it finishes', () => {
  assert.equal(nextPath(plan, emptyRun), undefined)
  assert.equal(nextPath(plan, reduceAll(events)), undefined)
})

void test('AC-5: once the run starts the first step is next', () => {
  assert.equal(nextPath(plan, upTo(1)), 'customerNotes')
})

void test('AC-5: the step after a finished one is next, and none while a step is working', () => {
  const working = events.findIndex(({ type }) => type === 'STEP_STARTED') + 1
  assert.equal(nextPath(plan, upTo(working)), undefined)
  const finished = events.findIndex(({ type }) => type === 'STEP_FINISHED') + 1
  assert.equal(nextPath(plan, upTo(finished)), 'unlessType')
})
