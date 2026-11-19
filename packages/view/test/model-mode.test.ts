import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event, Step } from '@baori/contract'

import { StepFace } from '../src/components/diagram/node/StepFace.js'
import { modeWords } from '../src/state/stream/model-mode.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { render } from './draw-support.js'
import { custom, made, stepRef } from './events-support.js'

const step = stepRef('classify', 'ai')
const planStep = { id: 'classify', kind: 'ai', title: 'Classify the ticket' } as unknown as Step
const started = made(1, { type: 'RUN_STARTED', agent: 'triage', version: '1', mode: 'live' })
const stepStarted = made(2, { type: 'STEP_STARTED', step })
const waiting = made(4, { type: 'STEP_FINISHED', step, status: 'waiting' })
const modeOf = (value: object): Event => custom(3, 'model.mode', { step, ...value })

void test("AC-51 (RL-6887): the living view shows a waiting AI step's mode in plain words on the step", () => {
  const parked = reduceAll([started, stepStarted, modeOf({ mode: 'callback' }), waiting]).steps
    .classify
  assert.deepEqual(parked?.modelMode, { mode: 'callback' })
  assert.equal(modeWords(parked), "Waiting for the model's background answer")
  const markup = render(StepFace, { step: planStep, status: 'waiting', state: parked })
  assert.match(
    markup,
    /<span class="node-mode">Waiting for the model&#x27;s background answer<\/span>/,
  )
})

void test('AC-51 (RL-6887): a live AI step keeps why it runs live and shows no waiting words', () => {
  const reason = 'a caller waits for the run\nsecond line'
  const live = reduceAll([started, stepStarted, modeOf({ mode: 'live', reason })]).steps.classify
  assert.deepEqual(live?.modelMode, { mode: 'live', reason: 'a caller waits for the run' })
  assert.equal(modeWords(live), undefined)
  assert.equal(modeWords(undefined), undefined)
  const markup = render(StepFace, { step: planStep, status: 'running', state: live })
  assert.ok(!markup.includes('node-mode'))
  const blank = reduceAll([started, stepStarted, modeOf({})]).steps.classify
  assert.equal(blank?.modelMode, undefined)
})
