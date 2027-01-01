import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkSlicePolicy, readSlicePolicy } from '../src/index.js'

const policy = (dials: Record<string, unknown>): Record<string, unknown> => ({
  contract_version: '1',
  ...dials,
})
const bounds = { lanes: [1, 8], checkpoint_seconds: [5, 60], slice_seconds: [45, 840] } as const

void test('AC-54: a slice policy takes each dial at its bounds and refuses one step past them', () => {
  assert.equal(checkSlicePolicy(policy({})).ok, true)
  for (const [dial, [low, high]] of Object.entries(bounds)) {
    for (const value of [low, high])
      assert.equal(checkSlicePolicy(policy({ [dial]: value })).ok, true, dial)
    for (const value of [low - 1, high + 1, low + 0.5, String(low), null, [low]])
      assert.equal(checkSlicePolicy(policy({ [dial]: value })).ok, false, dial)
  }
})

void test('AC-54: a slice policy holds dials and nothing that runs or points anywhere', () => {
  for (const field of ['command', 'module', 'url', 'path', 'signals'])
    assert.equal(checkSlicePolicy(policy({ [field]: 'x' })).ok, false, field)
  assert.equal(checkSlicePolicy({ lanes: 4 }).ok, false)
  assert.equal(readSlicePolicy(policy({ added_later: 1 })).ok, true)
  assert.equal(readSlicePolicy(policy({ lanes: 9 })).ok, false)
})

void test('AC-54: the example of the slice policy is one the guard takes', () => {
  const path = new URL('../examples/slice-policy/slice-policy.json', import.meta.url)
  assert.equal(checkSlicePolicy(JSON.parse(readFileSync(path, 'utf8'))).ok, true)
})
