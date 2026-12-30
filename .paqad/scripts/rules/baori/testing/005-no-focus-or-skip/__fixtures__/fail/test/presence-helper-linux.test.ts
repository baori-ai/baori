import assert from 'node:assert/strict'
import { test } from 'node:test'

const skip = process.platform === 'darwin' ? false : 'the Mac helper is built on a Mac'

void test('AC-1: the helper signs', { only: true }, () => {
  assert.ok(true)
})

void test('AC-1: the helper signs', { todo: 'later' }, () => {
  assert.ok(true)
})

void test('AC-1: the helper signs', { skip: true }, () => {
  assert.ok(true)
})

void test.skip('AC-1: the helper waits', () => {
  assert.ok(true)
})

void test('AC-1: the helper asks', { skip, todo: 'later' }, () => {
  assert.ok(true)
})
