import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'
import {
  assertFakeOffline,
  assertInstallsNothing,
  assertSuitePasses,
  connectorPackage,
  inputAndAnswerOf,
  propertiesOf,
} from '../../../test/connectors/package-support.js'

const { folder, spec, operationOf } = connectorPackage(import.meta.dirname)

const namedBy = (operation) => inputAndAnswerOf(operation, propertiesOf)

void test('AC-41: the connector suite, its source assertions included, passes on @baori/connector-notion', async () => {
  await assertSuitePasses(folder, connector)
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

void test('AC-49, TD-01M7ASCM0G8X5QEZ36QZH3K6X2: a page is paged by its cursor and its child blocks read, within 50 calls and depth 3', () => {
  const { read } = connector.source
  assert.deepEqual(read.pages, {
    cursor: 'start_cursor',
    next: 'next_cursor',
    children: 'has_children',
    calls: 50,
    depth: 3,
  })
  const parameters = operationOf('listBlockChildren').parameters.map(({ name }) => name)
  assert.ok(parameters.includes(read.pages.cursor) && parameters.includes(read.id))
  const fields = connector.tools[read.tool].fields
  assert.ok(
    [read.pages.next, read.pages.children, read.pages.cursor].every((name) => name in fields),
  )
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
  await assertFakeOffline(folder, connector, fake)
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})

void test('AC-34: the source search is Notion search, matching page titles only', () => {
  assert.deepEqual(connector.source.search, {
    tool: 'search-pages',
    query: 'query',
    items: 'results',
    id: 'id',
  })
  assert.equal(operationOf('searchPages').operationId, 'searchPages')
  const found = fake['search-pages']({ query: 'Sizes' })
  assert.deepEqual(
    found.results.map(({ id }) => id),
    ['page-sizes'],
  )
  assert.deepEqual(fake['search-pages']({ query: 'wide feet' }).results, [])
  assert.equal(fake['search-pages']().results.length, 2)
})
