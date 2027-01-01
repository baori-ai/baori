import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkValue, everyProblem } from '../src/index.js'
import { compiled } from '../src/runtime-ajv.js'

const ticket = {
  type: 'object',
  required: ['id'],
  additionalProperties: false,
  properties: { id: { type: 'string' }, email: { type: 'string', dataClass: 'personal' } },
}

void test('a value its schema accepts is given back', () => {
  const result = checkValue(ticket, { id: 'T-1', email: 'ada@example.com' })
  assert.ok(result.ok)
  assert.deepEqual(result.value, { id: 'T-1', email: 'ada@example.com' })
})

void test('AC-8: a value its schema refuses comes back with the path of its first problem', () => {
  const result = checkValue(ticket, { id: 7 })
  const problems = result.ok ? [] : result.problems
  assert.deepEqual(
    problems.map((problem) => problem.path),
    ['/id'],
  )
})

void test('the same schema checks two values in a row', () => {
  assert.ok(checkValue(ticket, { id: 'T-1' }).ok)
  assert.equal(checkValue(ticket, {}).ok, false)
})

void test('a schema that cannot be read is one problem and not a throw', () => {
  const result = checkValue({ type: 7 }, 'anything')
  assert.equal(result.ok, false)
  const [problem, ...rest] = result.problems
  assert.deepEqual(rest, [])
  assert.equal(problem?.path, '/')
  assert.match(problem.message, /^the schema itself cannot be read: /)
})

void test('AC-9: one schema is compiled once and two schemas never share a validator', () => {
  const first = { type: 'object', properties: { id: { type: 'string', 'x-shown': true } } }
  const second = { type: 'object', properties: { id: { type: 'number', 'x-shown': true } } }
  assert.equal(compiled(first), compiled(first))
  assert.notEqual(compiled(first), compiled(second))
  assert.ok(checkValue(first, { id: 'a' }).ok)
  assert.ok(checkValue(second, { id: 1 }).ok)
  assert.equal(checkValue(second, { id: 'a' }).ok, false)
  const sameId = { $id: 'https://example.com/a', type: 'string' }
  const otherSameId = { $id: 'https://example.com/a', type: 'number' }
  assert.ok(checkValue(sameId, 'a').ok)
  assert.ok(checkValue(otherSameId, 1).ok)
  const broken = { type: 7 }
  assert.throws(() => compiled(broken))
  assert.equal(checkValue(broken, 'x').ok, false)
})

const draft07 = {
  $schema: 'http://json-schema.org/draft-07/schema#',
  type: 'object',
  required: ['point'],
  additionalProperties: false,
  definitions: { coordinate: { type: 'number' } },
  properties: {
    point: {
      type: 'array',
      items: [{ $ref: '#/definitions/coordinate' }, { $ref: '#/definitions/coordinate' }],
      additionalItems: false,
    },
  },
}

// @obligation AC-502
void test('AC-502: a draft-07 schema is checked by a draft-07 Ajv chosen by its $schema and is never rewritten', () => {
  const bytes = JSON.stringify(draft07)
  assert.ok(checkValue(draft07, { point: [1, 2] }).ok)
  const refused = checkValue(draft07, { point: [1, 'two'] })
  assert.deepEqual(refused.ok ? [] : refused.problems.map((problem) => problem.path), ['/point/1'])
  assert.equal(checkValue(draft07, { point: [1, 2, 3] }).ok, false)
  assert.equal(JSON.stringify(draft07), bytes)
  const withoutHash = { ...draft07, $schema: 'http://json-schema.org/draft-07/schema' }
  assert.ok(checkValue(withoutHash, { point: [1, 2] }).ok)
  assert.equal(checkValue(withoutHash, { point: ['one', 2] }).ok, false)
})

// @obligation AC-502
void test('AC-502: a 2020-12 schema, or one with no $schema, stays on the 2020-12 Ajv', () => {
  const tuple = { type: 'array', prefixItems: [{ type: 'string' }], items: false, minItems: 1 }
  const named = { $schema: 'https://json-schema.org/draft/2020-12/schema', ...tuple }
  for (const schema of [tuple, named]) {
    assert.ok(checkValue(schema, ['a']).ok)
    assert.equal(checkValue(schema, ['a', 'b']).ok, false)
    assert.equal(checkValue(schema, [1]).ok, false)
  }
  const unnamedDraft07Tuple = checkValue({ type: 'array', items: [{ type: 'string' }] }, ['a'])
  assert.match(
    unnamedDraft07Tuple.ok ? '' : String(unnamedDraft07Tuple.problems[0]?.message),
    /cannot be read/,
  )
})

// @obligation AC-502
void test('AC-502: each draft registers its own x-* vendor keywords', () => {
  const vendor07 = {
    $schema: 'http://json-schema.org/draft-07/schema#',
    type: 'string',
    'x-hint': 'a',
  }
  const vendor2020 = { type: 'string', 'x-hint': 'a' }
  assert.ok(checkValue(vendor07, 'a').ok)
  assert.ok(checkValue(vendor2020, 'a').ok)
  assert.ok(
    checkValue(
      { $schema: 'http://json-schema.org/draft-07/schema#', type: 'number', 'x-hint': 'b' },
      1,
    ).ok,
  )
})

void test('AC-130: every problem of a value is named, not the first only, and a schema that cannot be read throws', () => {
  const text = { type: 'string', minLength: 3, 'x-vendor': true }
  const problems = everyProblem({ type: 'object', properties: { a: text, b: text } })
  assert.deepEqual(problems({ a: 'abc', b: 'abc' }), [])
  assert.deepEqual(
    problems({ a: 1, b: 'x' }).map(({ path }) => path),
    ['/a', '/b'],
  )
  assert.throws(() => everyProblem({ $ref: '#/$defs/gone' }))
})
