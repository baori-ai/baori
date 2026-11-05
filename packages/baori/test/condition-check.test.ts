import assert from 'node:assert/strict'
import { test } from 'node:test'

import { conditionCheck } from '../src/compile/condition/check.js'
import type { Scope } from '../src/compile/scope.js'

const scope: Scope = {
  input: {},
  flowKeys: new Set(),
  keys: new Map([
    [
      'payment',
      {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          total: { type: 'number' },
          note: { type: 'string' },
        },
      },
    ],
  ]),
}

const shapes: readonly [string, unknown][] = [
  ['(c) => c.payment.total > 100', { read: 'payment.total', op: '>', value: 100 }],
  ['(c) => c.payment.total >= 100.5', { read: 'payment.total', op: '>=', value: 100.5 }],
  ['(c) => c.payment.total < -1', { read: 'payment.total', op: '<', value: -1 }],
  ['(c) => c.payment.total <= 0', { read: 'payment.total', op: '<=', value: 0 }],
  ["(c) => c.payment.note === 'open'", { read: 'payment.note', op: '===', value: 'open' }],
  ['(c) => c.payment.note !== "x y"', { read: 'payment.note', op: '!==', value: 'x y' }],
  ['(c) => c.payment.total === 3', { read: 'payment.total', op: '===', value: 3 }],
  ['(c) => c.payment.ok === true', { read: 'payment.ok', op: '===', value: true }],
  ['(c) => c.payment.ok !== false', { read: 'payment.ok', op: '!==', value: false }],
  ['(c) => c.payment.note === null', { read: 'payment.note', op: '===', value: null }],
  ['(c) => c.payment?.total > 1', { read: 'payment.total', op: '>', value: 1 }],
  ['c => c.payment.total > 1', { read: 'payment.total', op: '>', value: 1 }],
  ['(c) => c.payment.ok', { read: 'payment.ok', op: '===', value: true }],
  ['(c) => !c.payment.ok', { read: 'payment.ok', op: '===', value: false }],
]

const noCheck: readonly string[] = [
  '(c) => c.payment.total > 1 && c.payment.ok',
  '(c) => c.payment.total > 1 || c.payment.ok',
  '(c) => c.payment.total > 1 ? true : false',
  '(c) => (c.payment.total > 1, c.payment.ok)',
  '(c) => c.payment.total ?? 1 > 2',
  '(c) => !(c.payment.total > 1)',
  '(c) => c.payment.total > 1 === false',
  '(c) => { return c.payment.total > 1 }',
  '(c) => c.payment.total == 1',
  '(c) => c.payment.total != 1',
  '(c) => c.payment.total === undefined',
  '(c) => c.payment.total > c.payment.total',
  "(c) => c.payment.note === 'it\\'s'",
  '(c) => c.payment.note === `a${c}`',
  "(c) => c.payment.note > 'a'",
  '(c) => c.payment.ok > true',
  '(c) => other.payment.total > 1',
  '(c) => other.payment.ok',
  '(c) => c.payment.total',
  '(c) => !c.payment.note',
  '(c) => c.payment.total > 1 + 1',
  '(c) => check(c)',
  'function (c) { return c.payment.total > 1 }',
]

for (const [source, check] of shapes) {
  void test(`a check is written for ${source}`, () => {
    assert.deepEqual(conditionCheck(source, scope), check)
  })
}

for (const source of noCheck) {
  void test(`no check is written for ${source}`, () => {
    assert.equal(conditionCheck(source, scope), undefined)
  })
}
