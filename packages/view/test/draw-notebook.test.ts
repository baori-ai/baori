import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Bookshelf } from '../src/components/diagram/shelves/Bookshelf.js'
import { Notebook } from '../src/components/diagram/shelves/Notebook.js'
import { Shelves } from '../src/components/diagram/shelves/Shelves.js'
import {
  notebookMeta,
  searchWords,
  syncWords,
  verbWords,
} from '../src/state/notebook/notebook-words.js'
import type { NotebookLine } from '../src/state/notebook/reduce-memory.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { render } from './draw-support.js'
import { custom, made, refundEvents, stepRef } from './events-support.js'

const DAY = 24 * 60 * 60 * 1000
const now = Date.parse('2026-11-13T10:00:00Z')
const digest = 'hmac-sha256:3f2a'

const line = (extra: Partial<NotebookLine>): NotebookLine => ({
  path: 'remember-notes',
  memory: 'customer-notes',
  verb: 'remember',
  subjectKind: 'customer',
  fields: ['lastTopic', 'contacts'],
  dataClasses: { lastTopic: 'personal' },
  untrusted: ['lastTopic'],
  defaults: false,
  wouldRemember: false,
  marker: false,
  store: 'postgres',
  keepDays: 365,
  lastWritten: now - 12 * DAY,
  ...extra,
})

const demoRun = (mode: string) =>
  reduceAll([
    made(1, {
      type: 'RUN_STARTED',
      agent: 'refund',
      version: '1.0.0',
      mode,
      input: { customerId: 'c-42' },
    }),
    custom(2, 'memory.recalled', {
      step: stepRef('recall-notes', 'memory'),
      memory: 'customer-notes',
      verb: 'recall',
      subjectKind: 'customer',
      subjectDigest: digest,
      fields: ['lastTopic'],
      dataClasses: { lastTopic: 'personal' },
      store: 'fakes',
    }),
    custom(3, 'knowledge.searched', {
      step: stepRef('policies', 'knowledge'),
      set: 'policies',
      passages: [
        { id: 'refunds.md#refund-policy', version: 'sha256:1', source: 'knowledge/policies' },
      ],
    }),
    custom(4, 'memory.remembered', {
      step: stepRef('remember-notes', 'memory'),
      memory: 'customer-notes',
      verb: 'remember',
      subjectKind: 'customer',
      subjectDigest: digest,
      fields: ['lastTopic'],
      wouldRemember: true,
      store: 'fakes',
    }),
  ])

void test('AC-76: in a fakes, replay or test run a remember line says would remember and never when', () => {
  const markup = render(Notebook, { lines: [line({})], rehearsal: true, now })
  assert.ok(markup.includes('would remember'))
  assert.ok(!markup.includes('days ago'))
  const told = render(Notebook, { lines: [line({ wouldRemember: true })], rehearsal: false, now })
  assert.ok(told.includes('would remember'))
  assert.ok(!told.includes('days ago'))
})

void test('AC-76: a live remember line says when the record was last written, with its store and keep', () => {
  const markup = render(Notebook, { lines: [line({})], rehearsal: false, now })
  assert.ok(markup.includes('remembered'))
  assert.ok(
    markup.includes('in postgres · kept for 365 days · about a customer · remembered 12 days ago'),
  )
  assert.match(
    markup,
    /class="notebook-field chip chip-personal">lastTopic<span class="notebook-class">personal<\/span><span class="untrusted-mark" data-untrusted-mark="notebook"><svg[^]*?<\/svg>Untrusted<\/span>/u,
  )
  assert.ok(markup.includes('class="notebook-field chip chip-plain">contacts</li>'))
})

void test('AC-53: demo 1 on the view shows what was recalled and remembered and never the customer id', () => {
  const markup = render(Shelves, { run: demoRun('fakes'), rehearsal: true })
  assert.match(
    markup,
    /aria-label="Notebook".*customer-notes.*recalled.*customer-notes.*would remember/su,
  )
  assert.ok(!markup.includes('c-42'))
  assert.ok(!markup.includes(digest))
})

void test('AC-59: demo 2 on the view shows the search and each passage with its source', () => {
  const markup = render(Shelves, { run: demoRun('live'), rehearsal: false })
  assert.match(markup, /aria-label="Bookshelf".*searched policies by words.*untrusted/su)
  assert.match(
    markup,
    /refunds\.md#refund-policy<\/span><span class="shelf-source">from knowledge\/policies/u,
  )
})

void test('AC-56: a search that found nothing shows a no passage found line', () => {
  const markup = render(Bookshelf, {
    searches: [{ path: 'policies', set: 'policies', passages: [] }],
    synced: [{ set: 'policies', documents: 5, passages: 12, removed: 1 }],
  })
  assert.ok(markup.includes('No passage found'))
  assert.ok(markup.includes('read policies in: 5 documents, 12 passages, 1 removed'))
  const classed = render(Bookshelf, {
    searches: [
      { path: 'p', set: 'p', passages: [{ id: 'a.md', version: '', dataClass: 'internal' }] },
    ],
    synced: [],
  })
  assert.ok(classed.includes('from its set'))
  assert.ok(classed.includes('class="chip chip-internal">internal'))
})

void test('AC-77: an older stream draws no notebook or bookshelf, so an agent with no grant shows none', () => {
  assert.equal(render(Shelves, { run: reduceAll(refundEvents()), rehearsal: false }), '')
  const searchedOnly = reduceAll([custom(1, 'knowledge.searched', { set: 'faq', passages: [] })])
  const markup = render(Shelves, { run: searchedOnly, rehearsal: false })
  assert.ok(markup.includes('Bookshelf'))
  assert.ok(!markup.includes('Notebook'))
})

void test('AC-77: a stream with a set read in and no search yet draws the bookshelf with its counts', () => {
  const readIn = reduceAll([
    custom(1, 'knowledge.synced', { set: 'faq', documents: 3, passages: 12, removed: 1 }),
  ])
  const markup = render(Shelves, { run: readIn, rehearsal: false })
  assert.ok(markup.includes('Bookshelf'))
  assert.ok(markup.includes('read faq in: 3 documents, 12 passages, 1 removed'))
  assert.ok(!markup.includes('Notebook'))
  assert.ok(!markup.includes('searched'))
})

void test('AC-76: a live recall line says when the record was remembered, from the date the guard sent', () => {
  const recalled = line({ verb: 'recall', lastWritten: now - 3 * DAY })
  assert.equal(
    notebookMeta(recalled, false, now),
    'in postgres · kept for 365 days · about a customer · remembered 3 days ago',
  )
  assert.equal(
    notebookMeta(recalled, true, now),
    'in postgres · kept for 365 days · about a customer',
  )
  assert.equal(
    notebookMeta(line({ verb: 'recall', defaults: true }), false, now),
    'in postgres · kept for 365 days · about a customer',
  )
  assert.equal(
    notebookMeta(line({ verb: 'forget' }), false, now),
    'in postgres · kept for 365 days · about a customer',
  )
})

void test('AC-76: the notebook words say every verb, the marker and a record written today', () => {
  assert.equal(verbWords(line({ verb: 'forget' }), false), 'forgot')
  assert.equal(
    verbWords(line({ verb: 'recall', defaults: true }), false),
    'recalled, nothing remembered yet',
  )
  assert.equal(verbWords(line({ verb: 'recall' }), false), 'recalled')
  assert.equal(
    verbWords(line({ marker: true }), false),
    'did not remember: this subject is not to be remembered',
  )
  assert.equal(verbWords(line({}), false), 'remembered')
  const bare = line({ lastWritten: now - DAY / 2, subjectKind: 'shop-owner' })
  assert.equal(
    notebookMeta(bare, false, now),
    'in postgres · kept for 365 days · about a shop owner · remembered today',
  )
  const { keepDays, store, subjectKind, ...kept } = line({})
  assert.deepEqual([keepDays, store, subjectKind], [365, 'postgres', 'customer'])
  assert.equal(notebookMeta(kept, false, undefined), 'kept until forgotten')
  assert.equal(
    notebookMeta(line({ lastWritten: now + DAY }), false, now),
    'in postgres · kept for 365 days · about a customer · remembered today',
  )
  assert.equal(
    searchWords({
      path: 'c',
      set: 'contracts',
      search: 'meaning',
      subjectKind: 'customer',
      passages: [],
    }),
    'searched contracts by meaning, for one customer',
  )
  assert.equal(
    syncWords({ set: 'faq', documents: 1, passages: 2, removed: 0 }),
    'read faq in: 1 documents, 2 passages',
  )
})
