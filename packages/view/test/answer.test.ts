import assert from 'node:assert/strict'
import { test } from 'node:test'

import { answerKey, changeOf, fieldText } from '../src/state/answer.js'

void test('FR-41: a typed number goes as a number, and what was not changed is left out', () => {
  assert.deepEqual(changeOf({ amount: '120', note: 'x' }, { amount: 140, note: 'x' }), {
    amount: 120,
  })
  assert.deepEqual(changeOf({ amount: '140' }, { amount: 140 }), {})
})

void test('AC-24: an amount that is no number goes as typed, for the guard to refuse', () => {
  assert.deepEqual(changeOf({ amount: 'a lot' }, { amount: 140 }), { amount: 'a lot' })
  assert.deepEqual(changeOf({ amount: ' ' }, { amount: 140 }), { amount: ' ' })
})

void test('FR-40: one revision, decision and change is one answer', () => {
  assert.equal(answerKey(1, 'approved', { a: 1 }), answerKey(1, 'approved', { a: 1 }))
  assert.notEqual(answerKey(1, 'approved', { a: 1 }), answerKey(2, 'approved', { a: 1 }))
  assert.notEqual(answerKey(1, 'approved', { a: 1 }), answerKey(1, 'declined', { a: 1 }))
})

void test('FR-39: a value shows in its field as text', () => {
  assert.equal(fieldText('x'), 'x')
  assert.equal(fieldText(140), '140')
})
