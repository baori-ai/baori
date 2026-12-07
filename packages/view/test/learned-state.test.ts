import assert from 'node:assert/strict'
import { test } from 'node:test'

import { guardLearning } from '../src/data/learning/learning-api.js'
import {
  initialLearned,
  LEARNED_WORDS,
  lessonGroups,
  reduceLearned,
  stateText,
  switchOf,
  type LearnedEvent,
  type LearnedRow,
  type LearnedState,
} from '../src/state/learning/learned.js'
import { lessonText } from '../src/state/learning/learned-words.js'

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

void test('AC-35 FR-8: lessons fall under In use and Switched off; one still waiting shows in neither', () => {
  const off = { ...row, id: 'off', state: 'off' }
  const waiting = { ...row, id: 'wait', state: 'waiting' }
  const groups = lessonGroups([row, off, waiting])
  assert.deepEqual(
    groups.inUse.map(({ id: one }) => one),
    [id],
  )
  assert.deepEqual(
    groups.off.map(({ id: one }) => one),
    ['off'],
  )
})

void test('AC-36 AC-37 AC-38: a switch is on only for a lesson in use; an off one is greyed with one line why', () => {
  assert.deepEqual(switchOf(row), { on: true, can: true, goBack: true, why: undefined })
  assert.deepEqual(switchOf({ ...row, state: 'off' }), {
    on: false,
    can: false,
    goBack: true,
    why: LEARNED_WORDS.offBack,
  })
  assert.deepEqual(switchOf({ ...row, state: 'off', version: 1 }), {
    on: false,
    can: false,
    goBack: false,
    why: 'Switched off. It cannot be turned back on here.',
  })
  assert.equal(switchOf({ ...row, state: 'waiting' }).on, false)
  assert.equal(switchOf({ ...row, state: 'something new' }).on, false)
})

void test('AC-35: a lesson reads as its title, else the first line of its content, else its set and entry', () => {
  assert.equal(
    lessonText({ ...row, body: { title: 'Refunds over 100 need a lead' } }),
    'Refunds over 100 need a lead',
  )
  assert.equal(
    lessonText({
      ...row,
      body: { title: ' ', content: '\n  Repeat customers are low risk.\nMore.' },
    }),
    'Repeat customers are low risk.',
  )
  assert.equal(
    lessonText({ ...row, body: 'Offer store credit first.' }),
    'Offer store credit first.',
  )
  assert.equal(lessonText({ ...row, body: { content: 3 } }), 'faq / refunds')
  assert.equal(lessonText(row), 'faq / refunds')
})
