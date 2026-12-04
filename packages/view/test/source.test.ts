import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { numberedSteps } from '../src/state/parts/plan-parts.js'
import { planFile } from '../src/state/source/plan-file.js'
import { stepCode } from '../src/state/source/step-code.js'
import { refundPlan } from './events-support.js'

const code = (step: object): string => stepCode(step as Step)

void test('AC-46: each step has one technical line in the Technical switch words', () => {
  assert.equal(
    code({ id: 'refund', kind: 'tool', tool: 'issue-refund', access: 'write' }),
    'tool · refund · issue-refund write',
  )
  assert.equal(code({ id: 'list', kind: 'each', tool: 'pages' }), 'for each · list · pages')
  assert.equal(
    code({ id: 'ok', kind: 'approval', approvers: ['lead', 'finance'], within: '2d' }),
    'approval · ok · lead, finance · within 2d',
  )
  assert.equal(code({ id: 'w', kind: 'wait', for: '10m' }), 'wait · w · for 10m')
  assert.equal(code({ id: 'u', kind: 'wait', until: 'input.at' }), 'wait · u · until input.at')
  assert.equal(code({ id: 'a', kind: 'ai', model: 'cheap' }), 'ai step · a · cheap')
  assert.equal(
    code({ id: 'm', kind: 'memory', memory: 'notes', verb: 'recall' }),
    'memory · m · notes recall',
  )
  assert.equal(code({ id: 'k', kind: 'knowledge', set: 'faq' }), 'knowledge · k · faq')
  assert.equal(code({ id: 'f', kind: 'agent', agent: 'fraud' }), 'sub-agent · f · fraud')
  assert.equal(code({ id: 'e', kind: 'waitFor', event: 'reply' }), 'wait for event · e · reply')
  assert.equal(code({ id: 'c', kind: 'code' }), 'code · c')
})

void test('AC-47: the compiled plan prints as its own JSON with each step number on its opening line', () => {
  const plan = refundPlan()
  const lines = planFile(plan)
  assert.deepEqual(JSON.parse(lines.map(({ text }) => text).join('\n')), plan)
  assert.equal(lines.map(({ text }) => text).join('\n'), JSON.stringify(plan, null, 2))
  const marked = lines.flatMap(({ step }) => (step === undefined ? [] : [step]))
  assert.deepEqual(
    marked,
    numberedSteps(plan.steps).map(({ number }) => number),
  )
})

void test('AC-47: empty lists and objects, and steps inside a sub-agent, stay unnumbered', () => {
  const plan = {
    plan: 1,
    agent: 'a',
    version: '1',
    metadata: {},
    connections: [],
    steps: [
      {
        id: 'sub',
        kind: 'agent',
        agent: 'b',
        plan: { plan: 1, agent: 'b', version: '1', steps: [{ id: 'in', kind: 'code' }] },
      },
      { id: 'g', kind: 'parallel', steps: [{ id: 'x', kind: 'code' }, { kind: 'code' }] },
    ],
  } as unknown as Plan
  const lines = planFile(plan)
  assert.equal(lines.map(({ text }) => text).join('\n'), JSON.stringify(plan, null, 2))
  assert.deepEqual(
    lines.flatMap(({ step }) => (step === undefined ? [] : [step])),
    [1, 2],
  )
})
