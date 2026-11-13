import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkConnector,
  dataClasses,
  explain,
  schemaIds,
  schemas,
  type ConnectorMetadata,
} from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const block = (name = 'connector.json'): Doc =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', name), 'utf8')) as Doc

const withTool = (change: Doc): Doc => {
  const tools = block().tools as Record<string, Doc>
  return { ...block(), tools: { 'create-refund': { ...tools['create-refund'], ...change } } }
}

void test('AC-56: both example connector blocks pass checkConnector', () => {
  for (const name of [
    'connector.json',
    'connector-chat.json',
    'connector-source.json',
    'connector-signin.json',
  ]) {
    const result = checkConnector(block(name))
    assert.ok(result.ok, result.ok ? name : explain(result.problems))
  }
  assert.equal(schemaIds.connector, (schemas.connector as { $id: string }).$id)
})

void test('AC-56: a checked block reads as ConnectorMetadata with its tools by name', () => {
  const result = checkConnector(block())
  assert.ok(result.ok)
  const metadata: ConnectorMetadata = result.value
  assert.deepEqual(Object.keys(metadata.tools), ['create-refund', 'retrieve-customer'])
  assert.equal(metadata.tools['create-refund']?.idempotency?.header, 'Idempotency-Key')
})

void test('AC-56: a block of another kind, with a part missing or with an unknown field is refused', () => {
  assert.equal(checkConnector({ ...block(), kind: 'model' }).ok, false)
  for (const part of ['env', 'hosts', 'scopes', 'description', 'fake', 'suite', 'baori', 'tools']) {
    assert.equal(checkConnector({ ...block(), [part]: undefined }).ok, false, part)
  }
  assert.equal(checkConnector({ ...block(), key: 'fake-key' }).ok, false)
})

void test('AC-48: a tool may name input fields it requires, as a list of field names that is not empty', () => {
  const chat = block('connector-chat.json').tools as Record<string, Doc>
  assert.deepEqual(chat['reply-to-message']?.required, ['thread'])
  assert.equal(checkConnector(withTool({ required: ['amount'] })).ok, true)
  assert.equal(checkConnector(withTool({ required: [] })).ok, false)
  assert.equal(checkConnector(withTool({ required: ['amount', 'amount'] })).ok, false)
  assert.equal(checkConnector(withTool({ required: ['not a name'] })).ok, false)
  assert.equal(checkConnector(withTool({ required: 'amount' })).ok, false)
})

void test('AC-56: an env entry is a key name, never a value', () => {
  assert.equal(checkConnector({ ...block(), env: ['fake-key'] }).ok, false)
  assert.equal(checkConnector({ ...block(), env: [{ PAYMENTS_API_KEY: 'fake-key' }] }).ok, false)
})

void test('AC-56: a file that leaves the package folder or a host with a scheme is refused', () => {
  assert.equal(checkConnector({ ...block(), description: '../openapi.json' }).ok, false)
  assert.equal(checkConnector({ ...block(), fake: 'src/fake.js' }).ok, false)
  assert.equal(checkConnector({ ...block(), hosts: ['https://api.payments.example'] }).ok, false)
  assert.equal(checkConnector({ ...block(), hosts: [] }).ok, false)
})

void test('AC-56: a tool with an unknown access, data class, encoding or idempotency field is refused', () => {
  assert.equal(checkConnector(withTool({ access: 'admin' })).ok, false)
  assert.equal(checkConnector(withTool({ fields: { amount: 'private' } })).ok, false)
  assert.equal(checkConnector(withTool({ idempotency: { header: 'Idempotency-Key' } })).ok, false)
  assert.equal(checkConnector(withTool({ idempotency: { accepted: true, key: 'x' } })).ok, false)
  assert.equal(checkConnector({ ...block(), encoding: 'xml' }).ok, false)
  assert.equal(checkConnector(withTool({ failed: { field: 'ok', equals: false } })).ok, false)
  assert.equal(
    checkConnector(withTool({ failed: { field: 'ok', equals: 0, reason: 'e' } })).ok,
    false,
  )
  const failed = { field: 'ok', equals: false, reason: 'error' }
  assert.equal(checkConnector(withTool({ failed })).ok, true)
  assert.equal(checkConnector({ ...block(), tools: {} }).ok, false)
})

void test('AC-56: the data classes of a field are the ones the contract exports', () => {
  const defs = (schemas.connector as { $defs: { packageTool: { properties: Doc } } }).$defs
  const fields = defs.packageTool.properties.fields as { additionalProperties: { enum: string[] } }
  assert.deepEqual(fields.additionalProperties.enum, [...dataClasses])
})

void test('AC-24: a webhook block names a known scheme and an env key, never a value', () => {
  assert.equal(checkConnector(block()).ok, true)
  const noScheme = { ...block(), webhook: { secret: 'PAYMENTS_WEBHOOK_SECRET' } }
  assert.equal(checkConnector(noScheme).ok, false)
  const unknown = { ...block(), webhook: { signing: 'md5', secret: 'PAYMENTS_WEBHOOK_SECRET' } }
  assert.equal(checkConnector(unknown).ok, false)
  const value = { ...block(), webhook: { signing: 'stripe', secret: 'fake-secret-value' } }
  assert.equal(checkConnector(value).ok, false)
})

void test('FR-13: a connector can declare the source ability, naming what lists changes and what reads one document', () => {
  const result = checkConnector(block('connector-source.json'))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.deepEqual(result.value.source, {
    changes: {
      tool: 'list-changes',
      marker: 'cursor',
      next: 'nextCursor',
      items: 'changes',
      id: 'fileId',
      deleted: 'removed',
    },
    read: { tool: 'read-file', id: 'fileId' },
    server: 'https://api.docs.example',
  })
  assert.equal(block().source, undefined)
})

void test('FR-13: a source with no deletion field, no resume marker or an unknown field is refused', () => {
  const source = block('connector-source.json').source as { changes: Doc; read: Doc }
  for (const field of ['marker', 'next', 'deleted']) {
    const changes = { ...source.changes }
    Reflect.deleteProperty(changes, field)
    const broken = { ...block('connector-source.json'), source: { ...source, changes } }
    assert.equal(checkConnector(broken).ok, false, field)
  }
  const extra = { ...source, write: { tool: 'x' } }
  assert.equal(checkConnector({ ...block('connector-source.json'), source: extra }).ok, false)
  const noRead = { changes: source.changes }
  assert.equal(checkConnector({ ...block('connector-source.json'), source: noRead }).ok, false)
})

void test('FR-20: a package signs in by key, by a person with a refresh token, or by client credentials', () => {
  const signIns = [
    { kind: 'key', header: 'Authorization', prefix: 'Bearer' },
    {
      kind: 'person',
      authorize: 'https://accounts.google.com/o/oauth2/v2/auth',
      token: 'https://oauth2.googleapis.com/token',
      scopes: ['https://www.googleapis.com/auth/drive.file'],
      picker: true,
    },
    {
      kind: 'client-credentials',
      token: 'https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token',
      scope: 'https://graph.microsoft.com/.default',
    },
  ]
  for (const signIn of signIns) {
    const result = checkConnector({
      ...block('connector-source.json'),
      signIn,
      headers: { 'Notion-Version': '2022-06-28' },
    })
    assert.ok(result.ok, result.ok ? signIn.kind : explain(result.problems))
  }
  const site = checkConnector({ ...block('connector-source.json'), siteHost: '.sharepoint.com' })
  assert.ok(site.ok)
})

void test('FR-20: a sign-in with an unknown kind, a plain http token address, no scopes or a secret value is refused', () => {
  const bad = [
    { kind: 'password' },
    {
      kind: 'person',
      authorize: 'https://a.example/auth',
      token: 'http://a.example/token',
      scopes: ['x'],
    },
    {
      kind: 'person',
      authorize: 'https://a.example/auth',
      token: 'https://a.example/token',
      scopes: [],
    },
    { kind: 'client-credentials', token: 'https://a.example/token', scope: 'x', secret: 'abc' },
  ]
  for (const signIn of bad)
    assert.equal(checkConnector({ ...block('connector-source.json'), signIn }).ok, false)
  assert.equal(
    checkConnector({ ...block('connector-source.json'), siteHost: 'sharepoint.com' }).ok,
    false,
  )
})

void test('FR-20: the source read block names the fields holding the text and its media type', () => {
  const source = block('connector-source.json').source as Doc
  const read = { ...(source.read as Doc), body: 'content', media: 'mimeType' }
  const result = checkConnector({ ...block('connector-source.json'), source: { ...source, read } })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const wrong = { ...source, read: { ...read, media: 'mime type' } }
  assert.equal(checkConnector({ ...block('connector-source.json'), source: wrong }).ok, false)
})
