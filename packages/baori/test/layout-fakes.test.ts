import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { BuildError } from '../src/index.js'
import { scanLayout } from '../src/project/layout.js'

void test('AC-23: the shared fake files are listed sorted, with test files left out', () => {
  const { fakeFiles } = scanLayout(
    fileURLToPath(new URL('./__fixtures__/worker-shop/', import.meta.url)),
  )
  assert.deepEqual(fakeFiles, ['app/fakes/ai.ts', 'app/fakes/system.ts'])
})

void test('AC-23: a fake inside a module stops the build, naming the file', () => {
  const root = fileURLToPath(new URL('./__fixtures__/misplaced-fakes/', import.meta.url))
  assert.throws(
    () => scanLayout(root),
    (error) => {
      assert.ok(error instanceof BuildError)
      assert.equal(error.code, 'misplaced-fakes')
      assert.match(error.message, /app\/support\/fakes\/ai\.ts/)
      return true
    },
  )
})

void test('a fake folder deeper under app/fakes is not listed', () => {
  const root = fileURLToPath(new URL('./__fixtures__/deep-fakes/', import.meta.url))
  assert.deepEqual(scanLayout(root).fakeFiles, ['app/fakes/top.ts'])
})
