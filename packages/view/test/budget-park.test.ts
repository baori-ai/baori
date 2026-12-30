import { test } from 'node:test'
import assert from 'node:assert/strict'

import { custom } from './events-support.js'
import { reduceAll } from '../src/state/reduce-run.js'

const step = { id: 'again', path: 'again', kind: 'ai' }

void test('AC-25: a run parked at its budget waits with the stated sentence, apart from a failed run', () => {
  const run = reduceAll([
    custom(1, 'run.parked', {
      step,
      reason: 'budget',
      sentence:
        'the run has spent 2 EUR of its 2 EUR budget, so step again was not sent to a model',
      envelope: 'run',
      field: 'money',
    }),
  ])
  assert.equal(run.status, 'waiting')
  assert.match(run.sentence ?? '', /spent 2 EUR of its 2 EUR budget/)
})

void test('AC-25: a raise confirms who raised which limit and the run goes on', () => {
  const run = reduceAll([
    custom(1, 'run.parked', { step, reason: 'budget', sentence: 'parked' }),
    custom(2, 'budget.raised', {
      step,
      by: 'sara',
      envelope: 'run',
      field: 'money',
      old: 2,
      new: 5,
    }),
  ])
  assert.equal(run.status, 'running')
  assert.equal(run.sentence, 'sara raised the run money limit from 2 to 5')
})

void test('AC-25: an unknown write still parks the run as before', () => {
  const run = reduceAll([
    custom(1, 'run.parked', { step, reason: 'unknown-write', sentence: 'no answer' }),
  ])
  assert.equal(run.status, 'parked')
})

void test('AC-25: a raise that names nobody still reads as a sentence about the run money limit', () => {
  const run = reduceAll([custom(1, 'budget.raised', { step, old: 1, new: 2 })])
  assert.equal(run.sentence, 'someone raised the run money limit from 1 to 2')
})
