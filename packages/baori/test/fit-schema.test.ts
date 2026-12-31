// @obligation AC-130
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { fitSchema } from '../src/case-test/evals/fit-schema.js'

const text = (more: object = {}) => ({ type: 'string', ...more })
const made = 'made up'
/** Each field with the value a scrub leaves and what must stand there after it. */
const fields = {
  name: [text(), made, made],
  email: [
    text({ format: 'email', pattern: '^[^@ ]+@[^@ ]+[.][a-z]+$' }),
    made,
    'made.up@example.com',
  ],
  site: [text({ format: 'uri' }), made, 'https://example.com'],
  phone: [text({ pattern: '^[+][1-9][0-9]{6,14}$' }), made, '+10000000000'],
  day: [text({ format: 'date' }), made, '2000-01-01'],
  at: [text({ format: 'date-time' }), made, '2000-01-01T00:00:00Z'],
  id: [text({ format: 'uuid' }), made, '00000000-0000-4000-8000-000000000000'],
  kind: [text({ const: 'private' }), made, 'private'],
  code: [text({ pattern: '^X-[0-9]$', examples: ['X-1'] }), made, 'X-1'],
  long: [text({ minLength: 10 }), made, 'made up' + 'mad'],
  short: [text({ maxLength: 4 }), made, 'made'],
  digits: [text({ pattern: '^[0-9]{6}$', minLength: 6 }), made, '000000'],
  age: [{ type: 'number', minimum: 18 }, 1, 18],
  size: [{ type: 'number', exclusiveMinimum: 4, exclusiveMaximum: 7 }, 1, 5],
  yes: [{ type: 'boolean', const: true }, false, true],
} as const

void test('AC-130: a made-up value fits its field where the schema says enough', () => {
  const properties = Object.fromEntries(Object.entries(fields).map(([key, [one]]) => [key, one]))
  const list = { type: 'array', items: { $ref: '#/$defs/person' } }
  const schema = {
    type: 'object',
    properties: { ...properties, people: list, 'a/b': properties.day },
    $defs: { person: { type: 'object', properties: { email: properties.email } } },
  }
  const input = {
    ...Object.fromEntries(Object.entries(fields).map(([key, [, given]]) => [key, given])),
    people: [{ email: 'a.b@example.com' }, { email: made }],
    'a/b': made,
  }
  const { input: fitted, left } = fitSchema(input, schema)
  assert.deepEqual(left, [])
  assert.deepEqual(fitted, {
    ...Object.fromEntries(Object.entries(fields).map(([key, [, , wanted]]) => [key, wanted])),
    people: [{ email: 'a.b@example.com' }, { email: 'made.up@example.com' }],
    'a/b': '2000-01-01',
  })
})

void test('AC-130: a field no made-up value fits is named with what its schema wants, and the others still fit', () => {
  const vat = text({ pattern: '^NL[0-9]{9}B[0-9]{2}$' })
  const people = { type: 'object', propertyNames: { maxLength: 3 } }
  const schema = {
    type: 'object',
    properties: { who: { type: 'object', properties: { vat } }, day: fields.day[0], people },
  }
  const input = { who: { vat: made }, day: made, people: { 'made up 1': made } }
  const { input: fitted, left } = fitSchema(input, schema)
  assert.deepEqual(fitted, { ...input, day: '2000-01-01' })
  assert.equal(left.length, 2)
  assert.match(left[0] ?? '', /^\/who\/vat must match pattern/u)
  assert.match(left[1] ?? '', /^\/people /u)
})

void test('AC-130: an input whose schema cannot be read is kept and named as a whole', () => {
  const input = { who: made }
  const lost = { type: 'object', properties: { who: { $ref: '#/$defs/gone' } } }
  assert.deepEqual(fitSchema(input, lost), {
    input,
    left: ['/ cannot be checked, as its schema cannot be read'],
  })
})
