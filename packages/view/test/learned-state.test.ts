import assert from 'node:assert/strict'
import { test } from 'node:test'

import { guardLearning } from '../src/data/learning/learning-api.js'
import {
  initialLearned,
  reduceLearned,
  stateText,
  type LearnedEvent,
  type LearnedRow,
  type LearnedState,
} from '../src/state/learning/learned.js'

const id = 'entry-faq'
const row: LearnedRow = {
  id,
  family: 'knowledge',
  set: 'faq',
  entry: 'refunds',
  version: 2,
  origin: 'learned',
  state: 'approved',
  evidence: ['run-1'],
  at: '2026-11-22T09:00:00Z',
}

const fold = (events: readonly LearnedEvent[], from: LearnedState = initialLearned): LearnedState =>
  events.reduce(reduceLearned, from)

// @obligation AC-47
void test('AC-47: the learned list keeps an open versions list on a refusal and says unknown states as given', () => {
  assert.equal(fold([{ type: 'more' }]).status, 'loading')
  const opened = fold([
    { type: 'loaded', rows: [row], cursor: '' },
    { type: 'versions', id },
    { type: 'versionsLoaded', id, rows: [row] },
  ])
  const refused = fold([{ type: 'refused', id, action: 'undo', sentence: 'No.' }], opened)
  assert.equal(refused.versions, opened.versions)
  assert.equal(stateText('other'), 'other')
})

// @obligation AC-47
void test('AC-47: the guard learning API reads the learned list through fetch', async () => {
  const real = globalThis.fetch
  const seen: string[] = []
  globalThis.fetch = ((url: string) => {
    seen.push(url)
    return Promise.resolve(Response.json({ entries: [row], cursor: '' }))
  }) as typeof fetch
  try {
    assert.equal((await guardLearning().learned('')).entries.length, 1)
    assert.deepEqual(seen, ['/api/learning/learned?cursor='])
  } finally {
    globalThis.fetch = real
  }
})
