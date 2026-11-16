import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import { checked } from '../src/worker/sealed/validate.js'

void test('AC-8: a value refused in a nested field names the field path in its issue', async () => {
  const schema = z.object({ order: z.object({ lines: z.array(z.object({ sku: z.string() })) }) })
  const result = await checked(schema, { order: { lines: [{ sku: 'a' }, { sku: 4 }] } })
  assert.ok(!result.valid)
  assert.match(result.why, /^order\.lines\.1\.sku: /)
})

void test('AC-8: a path given as key segments reads the same, and a root issue keeps its message alone', async () => {
  const schema = {
    '~standard': {
      version: 1 as const,
      vendor: 'test',
      validate: () => ({
        issues: [
          { message: 'is missing', path: [{ key: 'order' }, { key: 2 }] },
          { message: 'is not an object' },
        ],
      }),
    },
  }
  const result = await checked(schema, {})
  assert.deepEqual(result, { valid: false, why: 'order.2: is missing; is not an object' })
})
