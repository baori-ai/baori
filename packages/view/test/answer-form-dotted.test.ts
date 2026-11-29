import assert from 'node:assert/strict'
import { test } from 'node:test'

import { changeOf, fieldText } from '../src/state/answer.js'
import { startAt, valueAt } from '../src/state/paths/dotted-path.js'

// @obligation AC-11
void test('AC-11 a dotted name reads the value at its path in the proposed values', () => {
  const proposed = { message: { subject: 'Hello', body: 'Hi' } }
  assert.equal(valueAt(proposed, 'message.subject'), 'Hello')
  assert.equal(valueAt(proposed, 'message.missing'), undefined)
})

// @obligation AC-11
void test('AC-11 a literal top-level key with the exact dotted name wins', () => {
  const proposed = { 'message.subject': 'Literal', message: { subject: 'Nested' } }
  assert.equal(valueAt(proposed, 'message.subject'), 'Literal')
})

// @obligation AC-11
void test('AC-11 the start falls back to the shown values at the dotted path', () => {
  const shows = { event: { start: '2026-11-24T10:00:00' } }
  assert.equal(startAt({}, shows, 'event.start'), '2026-11-24T10:00:00')
  assert.equal(startAt({ event: { start: 'P' } }, shows, 'event.start'), 'P')
})

// @obligation AC-11
void test('AC-11 the submitted change is keyed by the flat dotted name', () => {
  const proposed = { 'message.subject': fieldText('Hello') }
  const change = changeOf({ 'message.subject': 'Hi there' }, proposed)
  assert.deepEqual(change, { 'message.subject': 'Hi there' })
  assert.deepEqual(changeOf({ 'message.subject': 'Hello' }, proposed), {})
})
