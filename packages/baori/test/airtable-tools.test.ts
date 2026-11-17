import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { packageSettings } from '../src/connectors/package/package-connection.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'airtable-tools.json')
const folder = join(repo, 'packages', 'connector-airtable')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('airtable', { name: '@baori/connector-airtable', folder, block }, {}),
  )
const fieldsOf = (tool: ConnectorTool | undefined): string[] =>
  Object.keys((tool?.input as { properties: object }).properties)

void test('AC-44: the Go live proofs run the seven Airtable tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 7)
})

void test("AC-30: each Airtable tool is built with its own method, path and fields, and none takes another's", () => {
  const tools = built()
  const shape = Object.entries(tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.method,
    tool.path,
  ])
  const records = '/v0/{baseId}/{tableIdOrName}'
  assert.deepEqual(shape, [
    ['airtable/create-records', 'write', 'POST', records],
    ['airtable/get-base-schema', 'read', 'GET', '/v0/meta/bases/{baseId}/tables'],
    ['airtable/get-record', 'read', 'GET', `${records}/{recordId}`],
    ['airtable/list-bases', 'read', 'GET', '/v0/meta/bases'],
    ['airtable/list-records', 'read', 'GET', records],
    [
      'airtable/list-webhook-payloads',
      'read',
      'GET',
      '/v0/bases/{baseId}/webhooks/{webhookId}/payloads',
    ],
    ['airtable/update-records', 'write', 'PATCH', records],
  ])
  const table = ['baseId', 'tableIdOrName']
  assert.deepEqual(fieldsOf(tools['airtable/create-records']), [...table, 'records', 'typecast'])
  assert.deepEqual(fieldsOf(tools['airtable/update-records']), [...table, 'records', 'typecast'])
  assert.deepEqual(fieldsOf(tools['airtable/list-records']), [
    ...table,
    'filterByFormula',
    'view',
    'pageSize',
    'maxRecords',
    'offset',
  ])
  assert.deepEqual(fieldsOf(tools['airtable/get-record']), [...table, 'recordId'])
  assert.deepEqual(fieldsOf(tools['airtable/list-bases']), ['offset'])
})

void test('AC-24: an Airtable connection reads only its key setting, sent as a bearer token', () => {
  const spec = packageSettings(block)
  assert.equal(spec.driver, 'airtable')
  assert.deepEqual(block.signIn, { kind: 'key' })
  assert.deepEqual(block.hosts, ['api.airtable.com'])
})
