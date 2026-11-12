import { createPortal } from 'react-dom'
import { test } from 'node:test'
import assert from 'node:assert/strict'

void test('a portal is made', () => {
  const made = createPortal(<b>x</b>, document.body)
  assert.ok(made)
})
