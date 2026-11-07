import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkKeys, devKey, explain } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (): { keys: Record<string, unknown>[] } =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'keys', 'keys.json'), 'utf8')) as {
    keys: Record<string, unknown>[]
  }

void test('FR-30: the example keys file passes checkKeys', () => {
  const result = checkKeys(example())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-21: a key holding a bare wildcard, an unknown form or a raw value is refused', () => {
  const base = example().keys[0] ?? {}
  for (const permissions of [['*'], ['refund'], ['refund:write'], []]) {
    assert.equal(
      checkKeys({ keys: [{ ...base, permissions }] }).ok,
      false,
      JSON.stringify(permissions),
    )
  }
  assert.equal(checkKeys({ keys: [{ ...base, key: 'raw' }] }).ok, false)
  assert.equal(checkKeys({ keys: [{ ...base, hash: 'short' }] }).ok, false)
})

void test('FR-36: the dev key is the public string DEV_KEY', () => {
  assert.equal(devKey, 'DEV_KEY')
})
