import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import { convertSchema } from '../src/compile/convert-schema.js'
import { BuildError } from '../src/index.js'

const owner = { cls: 'LookupOrder', property: 'output' }

void test('a zod schema converts to JSON Schema 2020-12 without $schema, keeping dataClass', () => {
  const schema = convertSchema(
    z.object({ name: z.string().meta({ dataClass: 'personal' }) }),
    owner,
    'output',
  )
  assert.deepEqual(schema, {
    type: 'object',
    properties: { name: { type: 'string', dataClass: 'personal' } },
    required: ['name'],
    additionalProperties: false,
  })
})

void test('a missing schema names the class and the property to add', () => {
  assert.throws(
    () => convertSchema(undefined, owner, 'output'),
    (error: unknown) => {
      assert.ok(error instanceof BuildError)
      assert.equal(
        error.message,
        'LookupOrder has no output. Add output = z.object({ ... }) to the class.',
      )
      return true
    },
  )
})

void test('a construct JSON Schema cannot represent is refused, never widened', () => {
  assert.throws(
    () => convertSchema(z.object({ at: z.bigint() }), owner, 'output'),
    /cannot represent \(BigInt/,
  )
})

void test('a converter that throws something other than an Error is still refused', () => {
  const odd = {
    '~standard': {
      jsonSchema: {
        output: () => {
          // eslint-disable-next-line @typescript-eslint/only-throw-error -- throws a string
          throw 'no'
        },
      },
    },
  }
  assert.throws(() => convertSchema(odd, owner, 'output'), /the converter refused it/)
})

void test('a value without a ~standard property is refused', () => {
  assert.throws(() => convertSchema(42, owner, 'output'), /no Standard JSON Schema interface/)
})
