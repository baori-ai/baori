import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')

const column = (type, format) => ({ type: [type, 'null'], ...(format && { format }) })

const output = (columns, extra = {}) => ({
  type: 'object',
  properties: { rows: { type: 'array', maxItems: 5, items: { properties: columns } } },
  ...extra,
})

void test('AC-39: the transport is postgres with statements, no tools, hosts, server or env of its own', () => {
  assert.equal(connector.transport, 'postgres')
  assert.equal(connector.statements, true)
  assert.deepEqual(connector.tools, {})
  assert.deepEqual(connector.hosts, [])
  assert.deepEqual(connector.env, [])
  assert.equal(spec.servers, undefined)
  assert.deepEqual(spec.paths, {})
})

void test('AC-51: the fake answers the example rows a statement declares', () => {
  const declared = { rows: [{ id: 7, status: 'open' }], rowCount: 1 }
  const answer = fake.statement(output({ id: column('integer') }, { examples: [declared] }))
  assert.deepEqual(answer, declared)
})

void test('AC-51: the fake makes rows from the column types when no example is declared', () => {
  const answer = fake.statement(
    output({
      name: column('string'),
      count: column('integer'),
      total: column('number'),
      paid: column('boolean'),
      due: column('string', 'date'),
      at: column('string', 'date-time'),
      id: column('string', 'uuid'),
      details: {},
      odd: { type: 'array' },
    }),
  )
  assert.equal(answer.rowCount, 2)
  assert.deepEqual(answer.rows[0], {
    name: 'example',
    count: 1,
    total: 1.5,
    paid: true,
    due: '2026-01-15',
    at: '2026-01-15T09:30:00Z',
    id: '00000000-0000-4000-8000-000000000001',
    details: { example: true },
    odd: null,
  })
  assert.deepEqual(fake.statement(output({})), { rows: [], rowCount: 0 })
})

void test('AC-39: the README says READ ONLY still allows side effects and recommends a role with no write grants', () => {
  for (const words of [
    'temporary tables',
    'NOTIFY',
    'advisory locks',
    'dblink',
    'no write grants',
  ]) {
    assert.ok(readme.includes(words), words)
  }
  assert.equal(/READ ONLY (?:means|guarantees) no side effects/iu.test(readme), false)
})
