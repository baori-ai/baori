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

void test('FR-40, FR-1: one approval, revision, decision, change and name is one answer', () => {
  const answer = { id: 'apr_1', revision: 1, decision: 'approved', change: { a: 1 }, by: 'sara' }
  assert.equal(answerKey(answer), answerKey({ ...answer }))
  assert.notEqual(answerKey(answer), answerKey({ ...answer, id: 'apr_2' }))
  assert.notEqual(answerKey(answer), answerKey({ ...answer, revision: 2 }))
  assert.notEqual(answerKey(answer), answerKey({ ...answer, decision: 'declined' }))
  assert.notEqual(answerKey(answer), answerKey({ ...answer, comment: 'why' }))
  assert.notEqual(answerKey(answer), answerKey({ ...answer, by: 'omar' }))
})

void test('FR-39: a value shows in its field as text', () => {
  assert.equal(fieldText('x'), 'x')
  assert.equal(fieldText(140), '140')
})
