import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const fieldsOf = (schema) =>
  Object.entries(schema?.properties ?? schema?.items?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...fieldsOf(inner),
  ])

const namedBy = (operation) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fieldsOf(schema)),
  ...fieldsOf(operation.responses[200].content['application/json'].schema),
]

void test('AC-41: the connector suite, its source assertions included, passes on @baori/connector-notion', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
})

void test('AC-41: the package signs in with the integration token and sends the Notion version on api.notion.com', () => {
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.deepEqual(connector.env, ['NOTION_TOKEN'])
  assert.deepEqual(connector.headers, { 'Notion-Version': connector.version })
  assert.deepEqual(connector.hosts, ['api.notion.com'])
  assert.deepEqual(spec.servers, [{ url: connector.source.server }])
  assert.deepEqual(connector.scopes, [])
})

void test('AC-41: the source lists a database whole by its query, a POST that only queries, and reads page blocks', () => {
  const { changes, read } = connector.source
  assert.equal(connector.tools[changes.tool].query, true)
  assert.equal(connector.tools[changes.tool].access, 'read')
  assert.equal(connector.tools[read.tool].access, 'read')
  assert.deepEqual(
    [changes.full, changes.location, changes.deleted, changes.marker],
    [true, 'database_id', 'archived', 'start_cursor'],
  )
  assert.deepEqual([read.id, read.body, read.media], ['block_id', 'results', 'type'])
  assert.equal(operationOf('queryDatabase').parameters[0].name, changes.location)
})

void test('TD-01M7ASCM0G8X5QEZ36QZH3K6X2: a page is read in one call of its block list, at most a hundred blocks and no children', () => {
  const { read } = connector.source
  assert.deepEqual(Object.keys(read).sort(), ['body', 'id', 'media', 'tool'])
  const pageSize = operationOf('listBlockChildren').parameters.find(
    ({ name }) => name === 'page_size',
  )
  assert.equal(pageSize.schema.maximum, 100)
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields).sort(), named, name)
  }
})

void test('AC-10: the fake lists two pages of a database, an archived page among them, and reads blocks as the block type', () => {
  const first = fake['query-database']({ database_id: 'policies' })
  assert.deepEqual(
    first.results.map(({ id, archived }) => [id, archived]),
    [
      ['page-returns', false],
      ['page-old-returns', true],
    ],
  )
  const last = fake['query-database']({ database_id: 'policies', start_cursor: first.next_cursor })
  assert.deepEqual(
    [last.next_cursor, last.has_more, last.results[0].id],
    [null, false, 'page-sizes'],
  )
  const blocks = fake['read-blocks']({ block_id: 'page-returns' })
  assert.equal(blocks.type, 'block')
  assert.equal(blocks.results[0].heading_1.rich_text[0].plain_text, 'Returns')
  assert.deepEqual(fake['read-blocks']({ block_id: 'page-gone' }).results, [])
  assert.deepEqual(fake['read-blocks']().results, [])
  assert.equal(fake['query-database']().results.length, 2)
})

void test('RL-bf60: on fakes the package reaches no network', async () => {
  const reached = []
  const original = globalThis.fetch
  globalThis.fetch = (address) => {
    reached.push(String(address))
    throw new Error('no network on fakes')
  }
  try {
    assert.deepEqual(await connectorFindings(folder), [])
    for (const tool of Object.keys(connector.tools)) fake[tool]({})
  } finally {
    globalThis.fetch = original
  }
  assert.deepEqual(reached, [])
})

void test('the package runs nothing on install and is private', () => {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.equal(manifest.private, true)
  assert.equal(manifest.type, 'module')
})
