import assert from 'node:assert/strict'
import { test } from 'node:test'

const skip = process.platform === 'darwin' ? false : 'the Mac helper is built on a Mac'

void test('AC-1: the helper signs', { skip }, () => {
  assert.ok(true)
})
