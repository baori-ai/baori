import assert from 'node:assert/strict'
import { test } from 'node:test'

import { conditionWords } from '../src/compile/condition/words.js'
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
  ['(c) => c.a && c.b', 'a and b'],
  ['(c) => c.a || c.b', 'a or b'],
  ['(c) => c.a && c.b || c.c', 'a and b, or c'],
  ['(c) => c.a || c.b && c.c', 'a, or b and c'],
  ['(c) => !c.fraud.ok', 'not fraud ok'],
  ['(c) => c.other.risky || c.screen?.risky', 'other risky or screen risky'],
  ["(c) => c.a === 'x && y'", 'a is x && y'],
  ["(c) => c.a === 'x' && c.b", 'a is x and b'],
  ['(c) => c.a === "it\'s"', "a is it's"],
  ['(c) => c.a === null', 'a is not set'],
  ['(c) => c.a == undefined', 'a is not set'],
  ['(c) => c.a !== null', 'a is set'],
  ['(c) => c.a != undefined', 'a is set'],
  ['(c) => c.a === true', 'a is true'],
  ['(c) => c.a === false', 'a is false'],
  ['(c) => c.a.b > c.c.dE', 'a b is over c d e'],
  ['(c) => c.a === -1.5', 'a is -1.5'],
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
  void test(`AC-6: the condition ${source} reads as ${words}`, () => {
    assert.equal(conditionWords(source), words)
  })
}

const unreadable: readonly string[] = [
  '(c) => { return c.a && c.b }',
  'function (c) { return c.a }',
  '(x) => c.a === 1',
  '(x) => c.a',
  '() => true',
  '(c) => true',
  '(c) => c',
  '(c, d) => c.a',
  '(c) => helper(c.a)',
  '(c) => c.a > other.b',
  '(c) => c.a > helper()',
  '(c) => (c.a && c.b) || c.c',
  '(c) => !(c.a)',
  '(c) => !!c.a',
  '(c) => !c.a === 1',
  '(c) => c.a + 1 > 2',
  '(c) => c.a ? c.b : c.c',
  '(c) => c.a ?? c.b',
  '(c) => c.a > null',
  "(c) => c.a === ''",
  "(c) => c.a === 'a\\nb'",
  "(c) => c.a === 'it\\'s'",
  '(c) => c.a === `${c.b}`',
  'async (c) => c.a',
]

for (const source of unreadable) {
  void test(`AC-12: the condition ${source} is too complicated to read`, () => {
    assert.equal(conditionWords(source), undefined)
  })
}

void test('a duration from agent.yaml is said in words, an unknown one as written', () => {
  assert.equal(spokenDuration('2d'), '2 days')
  assert.equal(spokenDuration('1h'), 'an hour')
  assert.equal(spokenDuration('30s'), '30s')
})
