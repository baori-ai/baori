import { test } from 'node:test'
import assert from 'node:assert/strict'

import { custom } from './events-support.js'
import { reduceAll } from '../src/state/reduce-run.js'

const at = '2026-11-18T12:00:00Z'

void test('AC-42: Emergency stop holds the run and names who held it, as plain text', () => {
  const run = reduceAll([
    custom(1, 'control.applied', {
      action: 'emergencyStop',
      who: 'ops',
      reason: '<b>leak</b>',
      at,
    }),
  ])
  assert.equal(run.status, 'held')
  assert.equal(run.sentence, 'ops applied Emergency stop: held: <b>leak</b>')
})

void test('AC-42: a release resumes a held run and a cancel or Stop is named', () => {
  const released = reduceAll([
    custom(1, 'control.applied', { action: 'emergencyStop', who: 'ops', at }),
    custom(2, 'control.applied', { action: 'release', who: 'ann', at }),
  ])
  assert.equal(released.status, 'running')
  assert.equal(released.sentence, 'ann released the run')
  const stopped = reduceAll([custom(1, 'control.applied', { action: 'stop', at })])
  assert.equal(stopped.sentence, 'the operator applied Stop')
  const other = reduceAll([custom(1, 'control.applied', { action: 'odd', who: 'x', at })])
  assert.equal(other.sentence, 'x odd')
  const cancelled = reduceAll([custom(1, 'control.applied', { action: 'cancel', who: 'x', at })])
  assert.equal(cancelled.sentence, 'x cancelled the run')
  const unnamed = reduceAll([custom(1, 'control.applied', { who: 'x', at })])
  assert.equal(unnamed.sentence, 'x')
})
