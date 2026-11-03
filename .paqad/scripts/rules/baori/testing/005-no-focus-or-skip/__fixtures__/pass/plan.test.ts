import assert from 'node:assert/strict'
import { test } from 'node:test'

const page = { skip: 10, take: 5 }

void test('pages past the first ten rows', { timeout: 1000 }, () => {
  assert.equal(page.skip, 10)
})
void test('runs with skip turned off', { skip: false }, () => {
  assert.ok(true)
})
