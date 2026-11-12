import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { reportRootError } from '../src/data/root-errors.js'

const reported = (run: () => void): unknown[] => {
  const seen: unknown[] = []
  const before = globalThis.reportError
  globalThis.reportError = (error: unknown) => {
    seen.push(error)
  }
  try {
    run()
  } finally {
    globalThis.reportError = before
  }
  return seen
}

void test('AC-20: an error thrown under the view root is reported through reportError', () => {
  const thrown = new Error('the step card broke')
  assert.deepEqual(
    reported(() => {
      reportRootError(thrown)
    }),
    [thrown],
  )
  assert.deepEqual(
    reported(() => {
      reportRootError(thrown)
    }),
    [thrown],
  )
})

void test('AC-20: main.tsx hands both root error handlers to createRoot', () => {
  const main = readFileSync(join(import.meta.dirname, '../src/main.tsx'), 'utf8')
  assert.match(main, /onUncaughtError: reportRootError,\s+onCaughtError: reportRootError,/)
})
