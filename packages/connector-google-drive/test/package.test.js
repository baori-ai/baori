import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { URL } from 'node:url'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

import fake from '../fake.js'
import { connector, signInAddress } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const fileScope = 'https://www.googleapis.com/auth/drive.file'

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

void test('AC-41: the connector suite, its source assertions included, passes on @baori/connector-google-drive', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
})

void test('AC-53: the person signs in asking for drive.file only, offline, with a state, through the Picker', () => {
  assert.deepEqual(connector.signIn.scopes, [fileScope])
  assert.equal(connector.signIn.picker, true)
  assert.equal(connector.signIn.token, 'https://oauth2.googleapis.com/token')
  const address = new URL(
    signInAddress({ clientId: 'client', redirectUri: 'https://shop.example/back', state: 's1' }),
  )
  assert.equal(
    `${address.origin}${address.pathname}`,
    'https://accounts.google.com/o/oauth2/v2/auth',
  )
  assert.deepEqual(Object.fromEntries(address.searchParams), {
    client_id: 'client',
    redirect_uri: 'https://shop.example/back',
    response_type: 'code',
    scope: fileScope,
    access_type: 'offline',
    prompt: 'consent',
    state: 's1',
  })
  assert.doesNotMatch(address.toString(), /drive\.readonly|include_granted_scopes/u)
})

void test('AC-53: a sign-in address with no client, redirect or state is refused', () => {
  const whole = { clientId: 'client', redirectUri: 'https://shop.example/back', state: 's1' }
  for (const missing of ['clientId', 'redirectUri', 'state']) {
    assert.throws(() => signInAddress({ ...whole, [missing]: ' ' }), /signInAddress needs/u)
  }
})

void test('AC-53, AC-69: the package names the client keys only, no refresh token, and reaches only Google hosts', () => {
  assert.deepEqual(connector.env, ['GOOGLE_DRIVE_CLIENT_ID', 'GOOGLE_DRIVE_CLIENT_SECRET'])
  assert.deepEqual(connector.hosts, ['oauth2.googleapis.com', 'www.googleapis.com'])
  assert.deepEqual(spec.servers, [{ url: connector.source.server }])
  for (const tool of Object.values(connector.tools)) assert.deepEqual(tool.scopes, ['drive.file'])
})

void test('AC-39: the source lists the picked files whole, downloads text and exports Docs, Sheets and Slides', () => {
  const { changes, read } = connector.source
  assert.deepEqual(
    [changes.full, changes.deleted, changes.media, changes.marker],
    [true, 'trashed', 'mimeType', 'pageToken'],
  )
  assert.deepEqual(read.export, { tool: 'export-file', id: 'fileId', type: 'mimeType' })
  const exportTypes = operationOf('exportFile').parameters[1].schema.enum
  assert.deepEqual(exportTypes, ['text/markdown', 'text/plain', 'text/csv'])
  const fixed = Object.fromEntries(
    [...operationOf('listFiles').parameters, ...operationOf('downloadFile').parameters]
      .filter(({ schema }) => schema.const !== undefined)
      .map(({ name, schema }) => [name, schema.const]),
  )
  assert.equal(fixed.alt, 'media')
  assert.match(fixed.fields, /files\(id,name,mimeType,trashed/u)
})

void test('AC-9: Drive signs in through the hosted flow of the guard with its Picker, and no refresh token is read from the environment', async () => {
  assert.deepEqual(Object.keys(await import('../index.js')).sort(), ['connector', 'signInAddress'])
  assert.equal(connector.signIn.kind, 'person')
  assert.equal(connector.signIn.picker, true)
  const text = readFileSync(new URL('../README.md', import.meta.url), 'utf8')
  assert.doesNotMatch(JSON.stringify(connector) + text, /REFRESH_TOKEN|refreshToken/u)
  assert.match(text, /baori connect drive/u)
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const operation = operationOf(tool.operation)
    const named = [...operation.parameters.map(({ name: field }) => field), ...answered(operation)]
    assert.deepEqual(Object.keys(tool.fields).sort(), [...new Set(named)].sort(), name)
  }
})

void test('AC-10, AC-39: the fake lists two pages with a trashed file, downloads text and exports Workspace files', () => {
  const first = fake['list-files']({})
  assert.deepEqual(
    first.files.map(({ id, trashed }) => [id, trashed]),
    [
      ['file-sizes', false],
      ['file-old-returns', true],
      ['file-returns', false],
    ],
  )
  assert.deepEqual(fake['list-files'](), first)
  const last = fake['list-files']({ pageToken: first.nextPageToken })
  assert.equal(last.nextPageToken, undefined)
  assert.deepEqual(
    last.files.map(({ mimeType }) => mimeType),
    ['application/vnd.google-apps.spreadsheet', 'application/pdf'],
  )
  assert.equal(fake['download-file']({ fileId: 'file-sizes' }).mediaType, 'text/markdown')
  assert.equal(fake['download-file']({ fileId: 'file-receipt' }).mediaType, 'application/pdf')
  assert.equal(fake['download-file']({ fileId: 'file-returns' }).content, '')
  assert.equal(fake['download-file']().content, '')
  const doc = fake['export-file']({ fileId: 'file-returns', mimeType: 'text/markdown' })
  assert.deepEqual([doc.mediaType, doc.content.startsWith('# Returns')], ['text/markdown', true])
  assert.equal(fake['export-file']({ fileId: 'file-sizes', mimeType: 'text/plain' }).content, '')
  assert.deepEqual(fake['export-file'](), { content: '', mediaType: 'text/plain' })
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
