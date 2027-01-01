// @obligation AC-130
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { scrubInput } from '../src/case-test/evals/scrub-input.js'
import { scanText } from '../src/scrub/scan.js'

const personal = { type: 'string', dataClass: 'personal' }
const text = { type: 'string' }
const of = (properties: Record<string, unknown>, more: Record<string, unknown> = {}) => ({
  type: 'object',
  properties,
  ...more,
})
const input = (value: Record<string, unknown>, schema: unknown) =>
  scrubInput(value, schema, scanText).input

void test('AC-130: a personal value in a tuple, a patterned field or a recursive shape is replaced', () => {
  const pair = { type: 'array', prefixItems: [personal, text], items: personal }
  assert.deepEqual(
    input(
      { people: [['Femke Visser', 'late', 'Joris']] },
      of({
        people: { type: 'array', items: pair },
      }),
    ),
    { people: [['made up', 'late', 'made up']] },
  )
  const old = { type: 'array', items: [personal], additionalItems: personal }
  assert.deepEqual(input({ pair: ['Femke Visser', 'Joris'] }, of({ pair: old })), {
    pair: ['made up', 'made up'],
  })
  const patterns = { type: 'object', patternProperties: { '^guest': personal, '(': text } }
  assert.deepEqual(
    input({ seats: { guest1: 'Femke', table: 'by the door' } }, of({ seats: patterns })),
    {
      seats: { 'made up 1': 'made up', table: 'by the door' },
    },
  )
  const tree = of({ name: personal, next: { $ref: '#' } })
  assert.deepEqual(input({ name: 'Femke', next: { name: 'Joris' } }, tree), {
    name: 'made up',
    next: { name: 'made up' },
  })
})

void test('AC-130: a value whose schema cannot be found is taken away', () => {
  const lost = of({ who: { $ref: '#/$defs/gone' }, far: { $ref: 'https://example.com/s.json' } })
  assert.deepEqual(input({ who: { name: 'Femke' }, far: 'Joris' }, lost), {
    who: { 'made up 1': 'made up' },
    far: 'made up',
  })
  const loop = of({ who: { $ref: '#/$defs/a' } }, { $defs: { a: { $ref: '#/$defs/a' } } })
  assert.deepEqual(input({ who: 'late' }, loop), { who: 'late' })
})

void test('AC-130: a name used as a key of a record goes, and a named field of a personal object stays', () => {
  const ill = { type: 'object', additionalProperties: personal }
  assert.deepEqual(
    input(
      { ill: { 'Femke Visser': 'flu' }, note: 'Femke Visser is ill' },
      of({
        ill,
        note: text,
      }),
    ),
    { ill: { 'made up 1': 'made up' }, note: 'made up is ill' },
  )
  const byName = { type: 'object', propertyNames: personal, additionalProperties: text }
  assert.deepEqual(input({ days: { Femke: 'monday' } }, of({ days: byName })), {
    days: { 'made up 1': 'monday' },
  })
  const person = { ...of({ name: text, tall: { type: 'boolean' } }), dataClass: 'personal' }
  assert.deepEqual(
    input({ person: { name: 'Femke', tall: true, 'Joris Bakker': 3, none: null } }, of({ person })),
    {
      person: { name: 'made up', tall: false, 'made up 1': 1, 'made up 2': null },
    },
  )
})

void test('AC-130: a personal number or a name of two letters is found again elsewhere, and not inside a word', () => {
  const schema = of({ age: { type: 'number', dataClass: 'personal' }, name: personal, note: text })
  assert.deepEqual(
    input({ age: 47, name: 'Bo', note: 'Bo and Bob, aged 47', years: 47, days: 5 }, schema),
    { age: 1, name: 'made up', note: 'made up and Bob, aged made up', years: 1, days: 5 },
  )
})
