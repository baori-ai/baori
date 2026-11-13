import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Bookshelf } from '../src/components/diagram/shelves/Bookshelf.js'
import { shapedWords, shelfCostWords } from '../src/state/notebook/notebook-words.js'
import type { ShelfSearch } from '../src/state/notebook/reduce-memory.js'
import { reduceAll } from '../src/state/reduce-run.js'
import type { RunState } from '../src/state/run-state.js'
import { render } from './draw-support.js'
import { custom, stepRef } from './events-support.js'

const first = (run: RunState): ShelfSearch | undefined => run.bookshelf?.at(0)

const question = 'I want my money back'
const passageText = 'Shoes worn once indoors can be returned within 30 days.'

const byMeaning = custom(2, 'knowledge.searched', {
  step: stepRef('policies', 'knowledge'),
  set: 'policies',
  search: 'meaning',
  store: 'postgres',
  passages: [{ id: 'Returns > Worn shoes', version: 'sha256:1', source: 'knowledge/policies' }],
  cost: { money: { amount: 0.000002, currency: 'USD' }, tokensIn: 12 },
  shaping: {
    shaped: true,
    model: 'anthropic:claude-haiku',
    sources: 1,
    cost: { money: { amount: 0.0004, currency: 'EUR' }, tokensIn: 300 },
  },
})

const readIn = custom(1, 'knowledge.synced', {
  set: 'policies',
  documents: 6,
  passages: 9,
  removed: 0,
  possiblyPersonal: 1,
})

void test('AC-20: the bookshelf state keeps the by-meaning cost, the shaped result and the personal count', () => {
  const run = reduceAll([readIn, byMeaning])
  assert.deepEqual(first(run)?.cost, { amount: 0.000002, currency: 'USD', tokensIn: 12 })
  assert.deepEqual(first(run)?.shaped, {
    shaped: true,
    sources: 1,
    model: 'anthropic:claude-haiku',
    cost: { amount: 0.0004, currency: 'EUR', tokensIn: 300 },
  })
  assert.equal(run.shelfSynced?.[0]?.possiblyPersonal, 1)
})

void test('AC-20: the bookshelf says the cost by meaning, the shaped result and the possible personal data', () => {
  const run = reduceAll([readIn, byMeaning])
  const markup = render(Bookshelf, { searches: run.bookshelf ?? [], synced: run.shelfSynced ?? [] })
  assert.match(markup, /searched policies by meaning/u)
  assert.match(markup, /asking by meaning cost 0\.000002 USD, 12 tokens/u)
  assert.match(
    markup,
    /shaped by anthropic:claude-haiku from 1 sources, still untrusted, cost 0\.0004 EUR/u,
  )
  assert.match(markup, /read policies in: 6 documents, 9 passages, 1 may hold personal data/u)
  assert.ok(!markup.includes(question))
  assert.ok(!markup.includes(passageText))
})

void test('AC-20: shaping that did not fit and a cost with no money say so in words', () => {
  assert.equal(
    shapedWords({ shaped: false, sources: 0 }),
    'shaping did not fit the budget, so the passages are given',
  )
  assert.equal(shelfCostWords({ tokensIn: 4 }), '4 tokens')
  assert.equal(shelfCostWords({}), 'no cost recorded')
  const odd = reduceAll([
    custom(1, 'knowledge.searched', { set: 'p', passages: [], cost: 'free', shaping: 3 }),
  ])
  assert.equal(first(odd)?.cost, undefined)
  assert.equal(first(odd)?.shaped, undefined)
  const noMoney = reduceAll([
    custom(1, 'knowledge.searched', { set: 'p', passages: [], cost: { tokensIn: 3 }, shaping: {} }),
  ])
  assert.deepEqual(first(noMoney)?.cost, { tokensIn: 3 })
  assert.deepEqual(first(noMoney)?.shaped, { shaped: false, sources: 0 })
})
