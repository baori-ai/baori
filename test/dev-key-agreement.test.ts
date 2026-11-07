import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { devKey } from '../packages/contract/src/index.js'

const root = fileURLToPath(new URL('..', import.meta.url))

void test('FR-36: the dev key of the contract and of the guard is one string', () => {
  const go = readFileSync(`${root}runtime/internal/keys/keys.go`, 'utf8')
  const held = /const DevKey = "([^"]+)"/.exec(go)?.[1]
  assert.equal(held, devKey)
})
