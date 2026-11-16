import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  checkValue,
  OUTSIDE_SCHEMA_MAX_BYTES,
  OUTSIDE_SCHEMA_MAX_DEPTH,
  outsideSchemaRefusal,
  withoutUnsafePatterns,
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

void test('AC-12: a catastrophic-backtracking pattern is taken out and left unenforced, not compiled', () => {
  const unsafe = {
    type: 'object',
    required: ['q'],
    properties: { q: { type: 'string', maxLength: 5, pattern: '^(a+)+$' } },
  }
  assert.equal(outsideSchemaRefusal(unsafe), undefined)
  const { schema, patterns } = withoutUnsafePatterns(unsafe)
  assert.deepEqual(patterns, ['^(a+)+$'])
  assert.deepEqual(schema, {
    type: 'object',
    required: ['q'],
    properties: { q: { type: 'string', maxLength: 5 } },
  })
  assert.ok(checkValue(schema, { q: 'bbb' }).ok)
  assert.equal(checkValue(schema, { q: 'bbbbbb' }).ok, false)
  assert.equal(checkValue(schema, {}).ok, false)
  assert.equal(checkValue(schema, { q: 3 }).ok, false)
  const safe = {
    type: 'object',
    patternProperties: { '^x-': { type: 'string', pattern: '^[a-z]+$' } },
  }
  assert.deepEqual(withoutUnsafePatterns(safe), { schema: safe, patterns: [] })
  assert.deepEqual(withoutUnsafePatterns([{ type: 'string' }]).patterns, [])
})

void test('AC-12: a flagged patternProperties key is dropped with its object additionalProperties', () => {
  const keyed = {
    type: 'object',
    properties: { id: { type: 'string', pattern: '^[a-z]+$' } },
    patternProperties: { '^(\\w*)*$': { type: 'string' }, '^x-': { type: 'number' } },
    additionalProperties: false,
  }
  const { schema, patterns } = withoutUnsafePatterns(keyed)
  assert.deepEqual(patterns, ['^(\\w*)*$'])
  assert.deepEqual(schema, {
    type: 'object',
    properties: { id: { type: 'string', pattern: '^[a-z]+$' } },
    patternProperties: { '^x-': { type: 'number' } },
  })
  assert.ok(checkValue(schema, { id: 'ab', other: 'kept' }).ok)
  assert.equal(checkValue(schema, { id: 'AB' }).ok, false)
  assert.equal(checkValue(schema, { 'x-a': 'not a number' }).ok, false)
  const lone = { type: 'object', patternProperties: { '^(a+)+$': { type: 'string' } } }
  assert.deepEqual(withoutUnsafePatterns(lone).schema, { type: 'object' })
})

void test('AC-12: a pattern key inside const, enum, default or examples is data and stays', () => {
  const data = { pattern: '^(a+)+$' }
  const schema = { type: 'object', const: data, enum: [data], default: data, examples: [data] }
  assert.deepEqual(withoutUnsafePatterns(schema), { schema, patterns: [] })
})

/** The patterns safe-regex2 flags in the first-party hubspot, workspace, zendesk and github tool schemas. */
const firstParty = [
  '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$',
  '^[0-9]+(\\.[0-9]{1,2})?$',
  '^[\\p{L}\\p{N}]+( [\\p{L}\\p{N}]+)*$',
  '^[\\p{L}\\p{N}._-]+( [\\p{L}\\p{N}._-]+){0,9}$',
  '^[A-Za-z_]+(/[A-Za-z_+-]+)*$',
]

void test('AC-12: the date-time, decimal, word-list and time-zone patterns of real tools leave the schema usable', () => {
  for (const pattern of firstParty) {
    const field = {
      type: 'object',
      required: ['v'],
      properties: { v: { type: 'string', pattern } },
    }
    assert.equal(outsideSchemaRefusal(field), undefined, pattern)
    const { schema, patterns } = withoutUnsafePatterns(field)
    assert.deepEqual(patterns, [pattern])
    assert.deepEqual(schema, {
      type: 'object',
      required: ['v'],
      properties: { v: { type: 'string' } },
    })
    assert.ok(checkValue(schema, { v: 'anything' }).ok)
    assert.equal(checkValue(schema, { v: 1 }).ok, false)
  }
})

void test('AC-12: a schema too deep for a recursive walk is refused by the depth cap without a throw', () => {
  assert.equal(outsideSchemaRefusal(nested(20_000))?.limit, 'depth')
})
