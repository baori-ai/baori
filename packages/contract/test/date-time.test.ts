import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { ValidateFunction } from 'ajv/dist/2020.js'

import { checkValue } from '../src/check-value.js'
import { isDateTime } from '../src/date-time.js'
import { eventTypes } from '../src/event-types.js'
import { run } from '../src/validate.js'

void test('date-time: a date and a time with a zone are read as RFC 3339 reads them', () => {
  for (const good of [
    '2026-11-13T10:00:00Z',
    '2024-02-29T10:00:00.5+01:00',
    '2026-12-31 23:59:60Z',
    '2026-12-31T22:59:60-01:00',
    '2026-12-31t23:59:59+0100',
  ])
    assert.equal(isDateTime(good), true, good)
  for (const bad of [
    '2026-11-13',
    '2026-11-13T10:00:00Z extra',
    '2026-13-01T10:00:00Z',
    '2026-00-01T10:00:00Z',
    '2026-11-00T10:00:00Z',
    '2023-02-29T10:00:00Z',
    '2026-04-31T10:00:00Z',
    '26-11-13T10:00:00Z',
    '2026-11-13T10:00Z',
    '2026-11-13T10:00:00+24:00',
    '2026-11-13T10:00:00+01:60',
    '2026-11-13T10:00:60Z',
    '2026-11-13T24:00:00Z',
  ])
    assert.equal(isDateTime(bad), false, bad)
})

void test('checkValue: a schema that throws something other than an error still gives one problem', () => {
  const schema = {}
  Object.defineProperty(schema, 'type', {
    enumerable: true,
    get: () => {
      throw 'unreadable' as unknown as Error
    },
  })
  assert.match(JSON.stringify(checkValue(schema, 1)), /"ok":false.*unreadable/u)
})

void test('run: a validator with no errors or no message gives the root path and invalid', () => {
  const none = Object.assign(() => false, { errors: null }) as unknown as ValidateFunction
  assert.deepEqual(run(none, 1), { ok: false, problems: [] })
  const bare = Object.assign(() => false, {
    errors: [{ instancePath: '', keyword: 'x', schemaPath: '#', params: {} }],
  }) as unknown as ValidateFunction
  assert.deepEqual(run(bare, 1), { ok: false, problems: [{ path: '/', message: 'invalid' }] })
})

void test('event types: every AG-UI event Baori emits is named once', () => {
  assert.equal(new Set(eventTypes).size, eventTypes.length)
  assert.ok(eventTypes.includes('RUN_STARTED'))
})
