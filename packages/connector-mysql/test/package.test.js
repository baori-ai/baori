import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'
import { connectorPackage } from '../../../test/connectors/package-support.js'

const { spec, readme } = connectorPackage(import.meta.dirname)

const nullable = (type, extra = {}) => ({ type: [type, 'null'], ...extra })

const declared = (properties, rest = {}) => ({
  type: 'object',
  properties: { rows: { type: 'array', maxItems: 3, items: { properties } } },
  ...rest,
})

void test('AC-39: the transport is mysql with statements, and no tools, hosts, server or env of its own', () => {
  assert.equal(connector.driver, 'mysql')
  assert.equal(connector.transport, 'mysql')
  assert.equal(connector.statements, true)
  assert.deepEqual(connector.tools, {})
  assert.deepEqual(connector.hosts, [])
  assert.deepEqual(connector.env, [])
  assert.equal(spec.servers, undefined)
  assert.deepEqual(spec.paths, {})
})

void test('AC-67: the fake answers declared example rows, else a value of each mapped type', () => {
  const example = { rows: [{ id: 3 }], rowCount: 1 }
  assert.deepEqual(
    fake.statement(declared({ id: nullable('integer') }, { examples: [example] })),
    example,
  )
  const answer = fake.statement(
    declared({
      price: nullable('string', { pattern: '^-?[0-9]+(\\.[0-9]+)?$' }),
      at: nullable('string', { format: 'date-time' }),
      day: nullable('string', { format: 'date' }),
      flags: nullable('integer', { minimum: 0 }),
      paid: nullable('boolean'),
      photo: nullable('string', { pattern: '^[A-Za-z0-9+/]*={0,2}$' }),
      none: nullable('string', { pattern: '^x$' }),
      ratio: nullable('number'),
      name: nullable('string'),
      doc: {},
      odd: { type: 'array' },
    }),
  )
  assert.equal(answer.rowCount, 2)
  assert.deepEqual(answer.rows[1], {
    price: '1.50',
    at: '2026-01-15T09:30:00Z',
    day: '2026-01-15',
    flags: 1,
    paid: true,
    photo: 'AAEC',
    none: null,
    ratio: 1.5,
    name: 'example',
    doc: { example: true },
    odd: null,
  })
  assert.deepEqual(fake.statement(declared({})), { rows: [], rowCount: 0 })
})

void test('AC-67: the README states how DECIMAL, DATETIME, BIT and binary columns map, and how it is installed', () => {
  for (const words of [
    '## Install',
    'DECIMAL',
    'exact text',
    'RFC 3339',
    'UTC',
    'BIT(1)',
    'base64',
    'MAX_EXECUTION_TIME',
    'allowAllFiles',
    'multiStatements',
    'interpolateParams',
    'tls=true',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})
