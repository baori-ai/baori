import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  checkValue,
  OUTSIDE_SCHEMA_MAX_BYTES,
  OUTSIDE_SCHEMA_MAX_DEPTH,
  outsideSchemaRefusal,
} from '../src/index.js'

/** A schema nesting objects `levels` deep, each level one walk step for the object and one for properties. */
const nested = (levels: number): object => {
  let schema: object = { type: 'string' }
  for (let at = 0; at < levels; at += 1) schema = { type: 'object', properties: { a: schema } }
  return schema
}

/** A schema of about `bytes` bytes as JSON. */
const sized = (bytes: number): object => {
  const schema = { type: 'string', description: '' }
  schema.description = 'x'.repeat(bytes - JSON.stringify(schema).length)
  return schema
}

void test('AC-12: a schema at the size and depth caps compiles and one just over each is refused', () => {
  const atSize = sized(OUTSIDE_SCHEMA_MAX_BYTES)
  assert.equal(new TextEncoder().encode(JSON.stringify(atSize)).length, OUTSIDE_SCHEMA_MAX_BYTES)
  assert.equal(outsideSchemaRefusal(atSize), undefined)
  assert.ok(checkValue(atSize, 'fine').ok)
  assert.deepEqual(outsideSchemaRefusal(sized(OUTSIDE_SCHEMA_MAX_BYTES + 1))?.limit, 'size')
  const levels = OUTSIDE_SCHEMA_MAX_DEPTH / 2
  assert.equal(outsideSchemaRefusal(nested(levels)), undefined)
  assert.ok(checkValue(nested(levels), {}).ok)
  const over = outsideSchemaRefusal(nested(levels + 1))
  assert.equal(over?.limit, 'depth')
  assert.match(over.reason, new RegExp(`deeper than ${String(OUTSIDE_SCHEMA_MAX_DEPTH)} levels`))
})

void test('AC-12: a catastrophic-backtracking pattern is refused by the check, not by a timing', () => {
  const unsafe = { type: 'string', pattern: '^(a+)+$' }
  const refusal = outsideSchemaRefusal(unsafe)
  assert.equal(refusal?.limit, 'pattern')
  assert.match(refusal.reason, /\(a\+\)\+/)
  const keyed = { type: 'object', patternProperties: { '^(\\w*)*$': { type: 'string' } } }
  assert.equal(outsideSchemaRefusal(keyed)?.limit, 'pattern')
  const safe = {
    type: 'object',
    patternProperties: { '^x-': { type: 'string', pattern: '^[a-z]+$' } },
  }
  assert.equal(outsideSchemaRefusal(safe), undefined)
  assert.equal(outsideSchemaRefusal([{ type: 'string' }]), undefined)
})

void test('AC-12: a schema too deep for a recursive walk is refused by the depth cap without a throw', () => {
  assert.equal(outsideSchemaRefusal(nested(20_000))?.limit, 'depth')
})
