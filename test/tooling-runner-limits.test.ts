import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const runner = readFileSync(join(import.meta.dirname, '..', 'scripts/test-tooling.mjs'), 'utf8')

void test('a root suite that never settles fails by name within ten minutes instead of holding the run', () => {
  assert.match(runner, /const TEST_LIMIT_MS = 600_000/)
  assert.match(runner, /`--test-timeout=\$\{TEST_LIMIT_MS\}`/)
})

void test('a root suite whose tests are done but whose handles stay open is made to exit', () => {
  assert.match(runner, /'--test-force-exit'/)
})
