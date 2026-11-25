import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as support from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { folder, readme, operationOf } = support.connectorPackage(import.meta.dirname)

const answerOf = ({ responses }) => {
  const answer = responses['200']
  const content = Object.keys(answer.content ?? {})
  if (content.length > 0) return ['content', 'mediaType']
  return Object.keys(answer.headers ?? {}).map((name) => name.toLowerCase())
}
const named = (operation) => [
  ...support.inputOf(operation, support.propertiesOf),
  ...(operation.requestBody === undefined ? [] : ['body']),
  ...answerOf(operation),
]

void test('AC-66: no fixed host, each connection names one, and calls are signed with SigV4 for s3', () => {
  assert.deepEqual(connector.hosts, [])
  assert.equal(connector.siteHost, '.')
  assert.equal(connector.accountField, 'Bucket')
  assert.equal(connector.encoding, 'text')
  assert.deepEqual(connector.scopes, ['read', 'write'])
  assert.deepEqual(connector.signIn, { kind: 'key', sigv4: 's3' })
  assert.deepEqual(connector.env, ['AWS_ACCESS_KEY_ID', 'AWS_SECRET_ACCESS_KEY'])
  assert.equal(Object.hasOwn(connector, 'webhook'), false)
})

void test('AC-41: each tool is read or write with the one permission it needs, and nothing deletes', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['get-object', 'read', 'read'],
    ['head-object', 'read', 'read'],
    ['list-objects', 'read', 'read'],
    ['put-object', 'write', 'write'],
  ])
  for (const [name, tool] of Object.entries(connector.tools)) assert.equal(tool.operation, name)
  assert.deepEqual(connector.tools['put-object'].idempotency, { accepted: false })
  for (const left of [
    'delete-object',
    'delete-objects',
    'create-bucket',
    'put-bucket-policy',
    'copy-object',
  ])
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
})

void test('AC-41: every field of every tool has a data class, and object content is personal', () => {
  support.assertFieldsClassed(connector, operationOf, named)
  assert.equal(connector.tools['get-object'].fields.content, 'personal')
  assert.equal(connector.tools['put-object'].fields.body, 'personal')
  assert.equal(connector.tools['list-objects'].fields.content, 'personal')
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'MCP server',
    '## Install',
    'npm install',
    'https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html',
    'https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html',
    'https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html',
    'https://docs.aws.amazon.com/AmazonS3/latest/userguide/NotificationHowTo.html',
    's3:GetObject',
    's3:ListBucket',
    's3:PutObject',
    'Signature Version 4',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  support.assertInstallsNothing(folder)
})

// @obligation AC-28
void test('AC-28: the package declares documentHome naming its own tools, and update takes the etag', () => {
  const home = connector.documentHome
  assert.deepEqual(home, {
    store: 'put-object',
    list: 'list-objects',
    update: { tool: 'put-object', ifMatch: 'etag' },
  })
  assert.equal(connector.tools[home.store].access, 'write')
  assert.equal(connector.tools[home.list].access, 'read')
  assert.equal(connector.tools[home.update.tool].access, 'write')
  assert.ok(home.update.ifMatch in connector.tools[home.update.tool].fields)
})
