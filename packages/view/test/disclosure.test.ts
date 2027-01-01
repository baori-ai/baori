// @obligation AC-132
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Notices } from '../src/components/Notices.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import { emptyView } from '../src/state/view-state.js'
import { render } from './draw-support.js'
import { made } from './events-support.js'

const SENTENCE = 'This is an AI agent, not a person.'
const begins = (disclosure?: string) =>
  made(1, {
    type: 'RUN_STARTED',
    agent: 'refund',
    version: '1',
    mode: 'live',
    threadId: 'th_1',
    ...(disclosure === undefined ? {} : { disclosure }),
  })
const drawn = (disclosure?: string): string =>
  render(Notices, { state: { ...emptyView, run: reduceAll([begins(disclosure)]) } })

void test('AC-132: the view says once that this is an AI agent on the first run of a conversation, and not on the second', () => {
  assert.equal(drawn(SENTENCE).split(SENTENCE).length, 2)
  assert.ok(!drawn().includes(SENTENCE))
  assert.ok(!render(Notices, { state: { ...emptyView, run: emptyRun } }).includes(SENTENCE))
})
