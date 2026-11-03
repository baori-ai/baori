import { test } from 'node:test'
import assert from 'node:assert/strict'
import { isTool } from './tool.js'

void test('isTool accepts a tool step', () => {
  assert.equal(isTool({ kind: 'tool' }), true)
})
