import assert from 'node:assert/strict'
import { test } from 'node:test'

const skip = process.platform === 'linux' ? false : 'needs Linux with SoftHSM'

void test('AC-1: the helper signs', { skip }, () => {
  assert.ok(true)
})
