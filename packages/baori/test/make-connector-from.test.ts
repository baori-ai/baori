import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { connectorFindings } from '../src/connector/index.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'

const text = { type: 'string' }
const note = {
  type: 'object',
  required: ['id', 'text'],
  properties: { id: { ...text, example: 'note_7' }, text: { ...text, example: 'Call back.' } },
}
const description = {
  openapi: '3.0.3',
  info: { title: 'Notes', version: '2026-03-01' },
  servers: [{ url: 'https://api.notes.example/v2' }],
  components: { schemas: { Note: note } },
  paths: {
    '/notes/{id}': {
      parameters: [{ name: 'id', in: 'path', required: true, schema: text }],
      get: {
        operationId: 'getNote',
        summary: 'Reads a note.',
        responses: {
          200: {
            description: 'The note.',
            content: { 'application/json': { schema: { $ref: '#/components/schemas/Note' } } },
          },
        },
      },
      delete: { operationId: 'deleteNote', responses: { 204: { description: 'Gone.' } } },
    },
    '/notes': {
      post: {
        operationId: 'addNote',
        requestBody: {
          content: { 'application/json': { schema: { type: 'object', properties: { text } } } },
        },
        responses: {
          201: {
            description: 'Added.',
            content: { 'application/json': { schema: { $ref: '#/components/schemas/Note' } } },
          },
        },
      },
    },
  },
}

interface Block {
  hosts: string[]
  version: string
  tools: Record<string, { access: string; idempotency?: unknown; fields: Record<string, string> }>
}

const blockIn = (root: string): Block =>
  (
    JSON.parse(readFileSync(join(root, 'connector-notes/package.json'), 'utf8')) as {
      baori: Block
    }
  ).baori

void test('AC-1: make:connector --from writes one tool per operation, read or write by method, hosts from servers, every field personal', () =>
  within({ 'notes-api.json': JSON.stringify(description) }, async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:connector', 'notes', '--from', 'notes-api.json'], io), 0)
    const block = blockIn(root)
    assert.deepEqual(Object.keys(block.tools).sort(), ['add-note', 'delete-note', 'get-note'])
    assert.equal(block.tools['get-note']?.access, 'read')
    assert.equal(block.tools['add-note']?.access, 'write')
    assert.deepEqual(block.tools['delete-note']?.idempotency, { accepted: false })
    assert.deepEqual(block.hosts, ['api.notes.example'])
    assert.equal(block.version, '2026-03-01')
    assert.deepEqual(block.tools['get-note'].fields, { id: 'personal', text: 'personal' })
    const fake = readFileSync(join(root, 'connector-notes/fake.js'), 'utf8')
    assert.match(fake, /'get-note': \(\) => \(\{"id":"note_7","text":"Call back\."\}\)/u)
    assert.deepEqual(await connectorFindings(join(root, 'connector-notes')), [])
    assert.match(io.lines[0] ?? '', /with its tools made from notes-api\.json\./u)
    assert.match(io.lines.join('\n'), /Left for a person in connector-notes\/: the scopes/u)
    assert.match(io.lines.join('\n'), /the README prose/u)
  }))

void test('AC-1: --only keeps the chosen operations, and a choice of none is refused writing nothing', () =>
  within({ 'notes-api.json': JSON.stringify(description) }, async (root) => {
    const args = ['make:connector', 'notes', '--from', 'notes-api.json', '--only', 'getNote']
    assert.equal(await main(args, keep(root)), 0)
    assert.deepEqual(Object.keys(blockIn(root).tools), ['get-note'])
    const io = keep(root)
    const none = ['make:connector', 'other', '--from', 'notes-api.json', '--only', 'gone']
    assert.equal(await main(none, io), 1)
    assert.match(io.errors.join('\n'), /gives no operation to make a tool of\. It holds: /u)
  }))

void test('AC-1: --only with no --from is refused', () =>
  within({}, async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:connector', 'notes', '--only', 'getNote'], io), 1)
    assert.match(io.errors.join('\n'), /--only only with --from/u)
  }))
