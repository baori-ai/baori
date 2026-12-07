import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { RailRow } from '../src/state/run-rows.js'
import { runChoiceWords, shortRunId } from '../src/state/shell/run-choice.js'

const row = (more: Partial<RailRow> = {}): RailRow => ({
  id: 'run_01JX8Z4K2M7QABCDEF',
  agent: 'refund',
  state: 'completed',
  created: '2026-11-06T09:30:12Z',
  durationMs: 10,
  spend: null,
  pendingApprovals: 0,
  actor: { kind: 'dev' },
  rank: 'rest',
  ...more,
})

void test('AC-23 AC-25: a run choice reads in plain words, with no guard status key, key kind or full run id', () => {
  const words = runChoiceWords(row())
  assert.equal(words, 'Refund agent · Finished · 2026-11-06 09:30 · #ABCDEF')
  assert.doesNotMatch(words, /completed|dev key|run_/)
})

void test('AC-23: a run that waits or is parked says so, and a run listed before its row arrives names only its id', () => {
  assert.match(runChoiceWords(row({ rank: 'pending', state: 'running' })), /· Needs you ·/)
  assert.match(runChoiceWords(row({ rank: 'parked', state: 'waiting' })), /· Parked ·/)
  assert.equal(runChoiceWords(row({ agent: '', created: '', rank: 'rest' })), 'Finished · #ABCDEF')
  assert.equal(shortRunId('run_fake'), '#fake')
})
