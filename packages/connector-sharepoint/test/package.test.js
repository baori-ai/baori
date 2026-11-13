import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const propertiesOf = (schema) =>
  Object.entries(schema?.properties ?? schema?.items?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...propertiesOf(inner),
  ])

const answered = (operation) => {
  const json = operation.responses[200].content['application/json']
  return json === undefined ? ['content', 'mediaType'] : propertiesOf(json.schema)
}

void test('AC-41: the connector suite, its source assertions included, passes on @baori/connector-sharepoint', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
})

void test('AC-41: the guard signs in with client credentials for the tenant and the Graph default scope', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'client-credentials',
    token: 'https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token',
    scope: 'https://graph.microsoft.com/.default',
  })
  assert.deepEqual(connector.env, [
    'SHAREPOINT_TENANT',
    'SHAREPOINT_CLIENT_ID',
    'SHAREPOINT_CLIENT_SECRET',
  ])
  assert.match(readme, /`Sites\.Selected`/u)
  assert.match(readme, /live check is pending until a tenant is named/u)
})

void test('AC-41: the hosts are Graph and the sign-in host, and the site host is named on each connection', () => {
  assert.deepEqual(connector.hosts, ['graph.microsoft.com', 'login.microsoftonline.com'])
  assert.equal(connector.siteHost, '.sharepoint.com')
  assert.deepEqual(spec.servers, [{ url: connector.source.server }])
  assert.ok(operationOf('downloadFile').responses[302])
})

void test('AC-10: the source keeps the delta link, withdraws the deleted facet and reads within the drive', () => {
  const { changes, read } = connector.source
  assert.deepEqual(
    [changes.marker, changes.next, changes.done, changes.deleted, changes.location, changes.full],
    ['token', '@odata.nextLink', '@odata.deltaLink', 'deleted', 'drive_id', undefined],
  )
  assert.deepEqual([read.id, read.location], ['item_id', 'drive_id'])
  assert.ok(operationOf('listChanges').responses[410])
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const operation = operationOf(tool.operation)
    const named = [...operation.parameters.map(({ name: field }) => field), ...answered(operation)]
    assert.deepEqual(Object.keys(tool.fields).sort(), [...new Set(named)].sort(), name)
  }
})

void test('AC-10: the fake pages through the delta to its delta link, with a folder and a deleted item', () => {
  const first = fake['list-changes']({ drive_id: 'drive-policies' })
  assert.deepEqual(
    first.value.map(({ id, deleted, folder: kind }) => [
      id,
      deleted !== undefined,
      kind !== undefined,
    ]),
    [
      ['item-root', false, true],
      ['item-returns', false, false],
      ['item-old-returns', true, false],
    ],
  )
  assert.deepEqual(fake['list-changes'](), first)
  const last = fake['list-changes']({ drive_id: 'drive-policies', token: 'page-2' })
  assert.match(last['@odata.deltaLink'], /token=delta-1$/u)
  assert.deepEqual(fake['list-changes']({ token: last['@odata.deltaLink'] }).value, [])
  assert.deepEqual(fake['list-changes']({ token: 'unknown' }), first)
  assert.deepEqual(fake['download-file']({ drive_id: 'drive-policies', item_id: 'item-sizes' }), {
    content: 'Order half a size up for wide feet.\n',
    mediaType: 'text/plain',
  })
  assert.equal(fake['download-file']({ item_id: 'item-contract' }).mediaType, 'application/pdf')
  assert.deepEqual(fake['download-file'](), { content: '', mediaType: 'text/plain' })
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
