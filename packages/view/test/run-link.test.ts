import assert from 'node:assert/strict'
import { test } from 'node:test'

import { runAsked, runToOpen } from '../src/state/replay.js'

void test('AC-38: the run page link of a card names its run with ?run=, and that run opens before a live one', () => {
  const live = { id: 'run_live', state: 'waiting', pendingApprovals: 1 }
  const done = { id: 'run_done', state: 'completed', pendingApprovals: 0 }
  assert.equal(runAsked('?run=run_done'), 'run_done')
  assert.equal(runAsked('?run='), undefined)
  assert.equal(runAsked(''), undefined)
  assert.equal(runToOpen([live, done], 'fakes', 'run_done'), done)
  assert.equal(runToOpen([live, done], 'fakes', 'run_gone'), live)
  assert.equal(runToOpen([done], 'fakes', undefined), undefined)
  assert.equal(runToOpen([done], 'story', undefined), done)
})
