import assert from 'node:assert/strict'
import { test } from 'node:test'

import { conditionWords } from '../src/compile/condition-label.js'
import { spokenDuration } from '../src/flow/durations.js'
import { camelCase, kebabCase, pascalCase, sentenceCase, spoken } from '../src/names.js'

void test('a class name gives the key, the agent.yaml name and the title', () => {
  assert.equal(camelCase('LookupOrder'), 'lookupOrder')
  assert.equal(kebabCase('DraftRefundReply'), 'draft-refund-reply')
  assert.equal(sentenceCase('FraudCheck'), 'Fraud check')
  assert.equal(pascalCase('fraud.ok'), 'FraudOk')
  assert.equal(spoken('order.total'), 'order total')
  assert.equal(camelCase(''), '')
})

const sources: readonly (readonly [string, string])[] = [
  ["(c) => c.type === 'refund'", 'type is refund'],
  ['(c) => c.type == "refund"', 'type is refund'],
  ['(c) => c.risk.level !== `low`', 'risk level is not low'],
  ["(c) => c.risk.level != 'low'", 'risk level is not low'],
  ['(c) => c.order.total > 100', 'order total is over 100'],
  ['(c) => c.order.total < 10', 'order total is under 10'],
  ['(c) => c.order.total >= 50', 'order total is at least 50'],
  ['(c) => c.order.total <= 5', 'order total is at most 5'],
  ['(c) => c.fraud.ok', 'fraud ok'],
  ['c => c.customer?.vip', 'customer vip'],
]

for (const [source, words] of sources) {
  void test(`the condition ${source} reads as ${words}`, () => {
    assert.equal(conditionWords(source, []), words)
  })
}

void test('a condition the label rules cannot read falls back to its reads', () => {
  assert.equal(conditionWords('(c) => { return c.a && c.b }', ['a', 'b.c']), 'a and b c')
  assert.equal(conditionWords('function (c) { return c.a }', ['a']), 'a')
  assert.equal(conditionWords('(x) => c.a === 1', ['a']), 'a')
  assert.equal(conditionWords('(x) => c.a', ['a']), 'a')
})

void test('a duration from agent.yaml is said in words, an unknown one as written', () => {
  assert.equal(spokenDuration('2d'), '2 days')
  assert.equal(spokenDuration('1h'), 'an hour')
  assert.equal(spokenDuration('30s'), '30s')
})
