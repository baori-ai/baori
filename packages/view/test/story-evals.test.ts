import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { evalWords } from '../src/state/story/receipt/receipt-rows.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { refundEvents, refundPlan } from './events-support.js'

const scored = (value: Readonly<Record<string, unknown>>): Event => ({
  type: 'CUSTOM',
  timestamp: 1,
  runId: 'run_1',
  name: 'eval.scored',
  value,
})

const rowsOf = (events: readonly Event[]): Readonly<Record<string, string>> =>
  Object.fromEntries(
    buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false }).receipt.rows.map(
      ({ label, text }) => [label, text],
    ),
  )

void test('AC-34: a run with eval.scored events lists each eval, and a run without shows no eval line', () => {
  const events = refundEvents()
  const [last] = events.slice(-1)
  assert.ok(last !== undefined)
  const withEvals = [
    ...events.slice(0, -1),
    scored({ name: 'reply-tone', score: 0.92, threshold: 0.8 }),
    scored({ name: 'grounded', score: 0.5, threshold: 0.7 }),
    last,
  ]
  assert.equal(
    rowsOf(withEvals).Evals,
    'reply-tone 0.92, passes its threshold of 0.8; grounded 0.5, below its threshold of 0.7',
  )
  assert.equal(rowsOf(events).Evals, undefined)
  assert.deepEqual(evalWords([scored({ name: 'x', score: 'high', threshold: 1 })]), [])
})
