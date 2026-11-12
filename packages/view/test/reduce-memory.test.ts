import assert from 'node:assert/strict'
import { test } from 'node:test'

import { reduceAll } from '../src/state/reduce-run.js'
import { custom, refundEvents, stepRef } from './events-support.js'

const digest = 'hmac-sha256:3f2a'
const customerId = 'c-42'

const recalled = custom(1, 'memory.recalled', {
  step: stepRef('recall-notes', 'memory'),
  memory: 'customer-notes',
  verb: 'recall',
  subjectKind: 'customer',
  subjectDigest: digest,
  fields: ['contacts', 'lastTopic'],
  dataClasses: { lastTopic: 'personal', contacts: 7 },
  defaults: true,
  store: 'fakes',
  keepDays: 365,
})

const remembered = (seq: number, extra: object) =>
  custom(seq, 'memory.remembered', {
    step: stepRef('remember-notes', 'memory'),
    memory: 'customer-notes',
    verb: 'remember',
    subjectKind: 'customer',
    subjectDigest: digest,
    fields: ['contacts', 'lastTopic', 3],
    untrusted: ['lastTopic'],
    ...extra,
  })

const searched = (seq: number, passages: unknown) =>
  custom(seq, 'knowledge.searched', {
    step: stepRef('policies', 'knowledge'),
    set: 'policies',
    passages,
    search: 'words',
    budgetKb: 2,
    store: 'fakes',
  })

void test('AC-53: the notebook holds what was recalled and remembered, by subject kind and never the id', () => {
  const run = reduceAll([recalled, remembered(2, { wouldRemember: true, store: 'fakes' })])
  assert.deepEqual(run.notebook, [
    {
      path: 'recall-notes',
      memory: 'customer-notes',
      verb: 'recall',
      subjectKind: 'customer',
      fields: ['contacts', 'lastTopic'],
      dataClasses: { lastTopic: 'personal' },
      untrusted: [],
      defaults: true,
      wouldRemember: false,
      marker: false,
      store: 'fakes',
      keepDays: 365,
    },
    {
      path: 'remember-notes',
      memory: 'customer-notes',
      verb: 'remember',
      subjectKind: 'customer',
      fields: ['contacts', 'lastTopic'],
      dataClasses: {},
      untrusted: ['lastTopic'],
      defaults: false,
      wouldRemember: true,
      marker: false,
      store: 'fakes',
    },
  ])
  assert.ok(!JSON.stringify(run).includes(customerId))
  assert.ok(!JSON.stringify(run.notebook).includes(digest))
})

void test('AC-76: a live remember keeps when the record was last written, and a forget is a line', () => {
  const run = reduceAll([
    remembered(1, { lastWritten: '2026-11-01T10:00:00Z', marker: true }),
    remembered(2, { lastWritten: 'not a date' }),
    custom(3, 'memory.forgotten', { step: stepRef('forget', 'memory'), verb: 'forget' }),
  ])
  const [first, second, third] = run.notebook ?? []
  assert.equal(first?.lastWritten, Date.parse('2026-11-01T10:00:00Z'))
  assert.equal(first.marker, true)
  assert.equal(second?.lastWritten, undefined)
  assert.deepEqual(third, {
    path: 'forget',
    memory: 'memory',
    verb: 'forget',
    fields: [],
    dataClasses: {},
    untrusted: [],
    defaults: false,
    wouldRemember: false,
    marker: false,
  })
})

void test('AC-59: the bookshelf holds the search and each passage with its source', () => {
  const run = reduceAll([
    searched(1, [
      {
        id: 'refunds.md#refund-policy',
        version: 'sha256:1',
        source: 'knowledge/policies',
        dataClass: 'internal',
      },
      { id: 'returns.md', source: 'drive/Policies' },
      { version: 'no id' },
      'not a passage',
    ]),
  ])
  assert.deepEqual(run.bookshelf, [
    {
      path: 'policies',
      set: 'policies',
      search: 'words',
      store: 'fakes',
      passages: [
        {
          id: 'refunds.md#refund-policy',
          version: 'sha256:1',
          source: 'knowledge/policies',
          dataClass: 'internal',
        },
        { id: 'returns.md', version: '', source: 'drive/Policies' },
      ],
    },
  ])
})

void test('AC-56: a search that found nothing is kept with no passage, and a sync keeps its counts', () => {
  const run = reduceAll([
    custom(1, 'knowledge.synced', { set: 'policies', documents: 5, passages: 12 }),
    searched(2, []),
    custom(3, 'knowledge.searched', { step: stepRef('faq', 'knowledge'), subjectKind: 'customer' }),
  ])
  assert.deepEqual(run.shelfSynced, [{ set: 'policies', documents: 5, passages: 12, removed: 0 }])
  const [nothing, filtered] = run.bookshelf ?? []
  assert.deepEqual(nothing?.passages, [])
  assert.deepEqual(filtered, {
    path: 'faq',
    set: 'knowledge',
    subjectKind: 'customer',
    passages: [],
  })
  assert.deepEqual(reduceAll([custom(1, 'knowledge.synced', {})]).shelfSynced, [
    { set: 'knowledge', documents: 0, passages: 0, removed: 0 },
  ])
})

void test('AC-77: an older stream without the five new events reduces with no notebook or bookshelf', () => {
  const run = reduceAll(refundEvents())
  assert.equal(run.notebook, undefined)
  assert.equal(run.bookshelf, undefined)
  assert.equal(run.shelfSynced, undefined)
  assert.deepEqual(run.unknown, [])
})
