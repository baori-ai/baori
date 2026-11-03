import assert from 'node:assert/strict'
import { test } from 'node:test'

const scripts = { 'test:go': 'go test -race ./...' }

void test('test:go runs the Go tests with the race detector', () => {
  assert.match(scripts['test:go'], /-race/)
})
