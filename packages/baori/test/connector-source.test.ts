import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkConnector, type ConnectorMetadata } from '@baori/contract'

import { rules } from '../src/connector/index.js'
import { connectorPackages, sourceProblem } from '../src/connectors/package/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { installedFiles, paymentsBlock } from './connectors/package-support.js'
import { findingsWith } from './connectors/suite-support.js'

const PAYMENTS = '@baori/connector-payments'
const NAME = '@baori/connector-sound'

const changes = (tool: string, marker: string) => ({
  tool,
  marker,
  next: 'next',
  items: 'notes',
  id: 'id',
  deleted: 'deleted',
})
const metadata = (block: Record<string, unknown>): ConnectorMetadata => {
  const checked = checkConnector(block)
  assert.ok(checked.ok)
  return checked.value
}
const source = (read: string, id = 'id', listing = read) => ({
  changes: changes(listing, 'id'),
  read: { tool: read, id },
})

const listChanges = {
  get: {
    operationId: 'listChanges',
    summary: 'Lists the notes changed since a marker.',
    parameters: [{ name: 'marker', in: 'query', required: false, schema: { type: 'string' } }],
    responses: {
      '200': {
        description: 'The changes.',
        content: {
          'application/json': {
            schema: {
              type: 'object',
              required: ['next', 'notes'],
              properties: {
                next: { type: 'string' },
                notes: {
                  type: 'array',
                  items: {
                    type: 'object',
                    required: ['id', 'deleted'],
                    properties: { id: { type: 'string' }, deleted: { type: 'boolean' } },
                  },
                },
              },
            },
          },
        },
      },
    },
  },
}

const soundFake = `const refused = (input) => {
  if (typeof input?.id !== 'string') throw new Error('get-note needs an id')
  return input.id
}
export default {
  'get-note': (input) => ({ id: refused(input), body: 'A note.' }),
  'create-note': (input) => ({ id: 'note_1', body: String(input?.body) }),
  'list-changes': (input) => ({ next: 'm2', notes: LISTED }),
}
`

const listed = '[{ id: "note_1", deleted: false }, { id: "note_0", deleted: true }]'

const withSource = (fake: string) =>
  findingsWith({
    spec: (spec) => ({ ...spec, paths: { ...(spec.paths as object), '/changes': listChanges } }),
    block: (block) => ({
      ...block,
      tools: {
        ...(block.tools as object),
        'list-changes': {
          operation: 'listChanges',
          access: 'read',
          scopes: ['notes:read'],
          fields: { next: 'public', notes: 'public' },
        },
      },
      source: { changes: changes('list-changes', 'marker'), read: { tool: 'get-note', id: 'id' } },
    }),
    fake,
  })

void test('AC-41: the source assertions pass for a fake that answers changes with a marker and a deletion, and reads a body', async () => {
  assert.deepEqual(await withSource(soundFake.replace('LISTED', listed)), [])
})

void test('AC-41: a deleted facet counts as a deletion and a document with no flag as kept', async () => {
  const facet = '[{ id: "note_1" }, { id: "note_0", deleted: { state: "deleted" } }]'
  const findings = await withSource(soundFake.replace('LISTED', facet))
  assert.deepEqual(
    findings.filter((one) => one.rule === rules.source),
    [],
  )
})

void test('AC-41, AC-10: the source assertions fail for a broken fake, naming the tool and what it lacks', async () => {
  for (const [listing, tool, said] of [
    ['[{ id: "note_1", deleted: false }]', 'list-changes', /no document deleted in deleted/u],
    ['[]', 'list-changes', /lists no document in notes/u],
    [
      '[{ id: 1, deleted: false }]',
      'list-changes',
      /needs its id in id, and in deleted true, false, a deleted facet or nothing/u,
    ],
    ['[{ id: "note_0", deleted: true }]', 'list-changes', /no document that was not deleted/u],
    ['[{ id: "note_0", deleted: "yes" }]', 'list-changes', /a deleted facet or nothing/u],
    [
      '[{ id: "x", deleted: false }, { id: "y", deleted: true }]',
      'get-note',
      /gives no document body/u,
    ],
  ] as const) {
    const fake = soundFake
      .replace('LISTED', listing)
      .replace("body: 'A note.'", "body: input?.id === 'x' ? '' : 'A note.'")
    const findings = (await withSource(fake)).filter((one) => one.rule === rules.source)
    assert.deepEqual(
      findings.map((one) => one.tool),
      [tool],
    )
    assert.match(findings[0]?.sentence ?? '', said)
  }
  const unmarked = soundFake.replace("({ next: 'm2', notes: LISTED })", '({ notes: LISTED })')
  const unmarkedFindings = await withSource(unmarked.replace('LISTED', listed))
  const none = unmarkedFindings.find((one) => one.rule === rules.source)
  assert.match(none?.sentence ?? '', /no resume marker in next/u)
  const refusing = soundFake
    .replace(
      "(input) => ({ next: 'm2'",
      "(input) => { if (input?.marker === 'm2') throw new Error('no'); return { next: 'm2'",
    )
    .replace('notes: LISTED })', 'notes: LISTED } }')
  const refusedFindings = await withSource(refusing.replace('LISTED', listed))
  const refused = refusedFindings.find((one) => one.rule === rules.source)
  assert.match(refused?.sentence ?? '', /refuses the resume marker it gave/u)
})

void test('FR-13: a source naming a write tool or a tool the package lacks is a wrong shape', async () => {
  for (const [tool, said] of [
    ['create-note', 'its source names the tool create-note, which is not a read tool'],
    ['gone', 'its source names the tool gone, which is not a read tool'],
  ] as const) {
    const findings = await findingsWith({ block: (block) => ({ ...block, source: source(tool) }) })
    assert.deepEqual(
      findings.map(({ rule }) => rule),
      [rules.shape],
    )
    assert.match(findings[0]?.sentence ?? '', new RegExp(said, 'u'))
  }
})

void test('FR-13: a source naming an input field its operation does not take names the tool and the field', async () => {
  const findings = await findingsWith({
    block: (block) => ({ ...block, source: source('get-note', 'fileId') }),
  })
  assert.deepEqual(
    findings.map(({ sentence }) => sentence),
    [
      `${NAME}, tool get-note: wrong shape: its source names the input field fileId, which ` +
        "the operation of get-note does not take. Name a field of the operation's input.",
    ],
  )
})

void test('FR-13: a read location its operation does not take names the tool and the field', async () => {
  const located = {
    ...source('get-note'),
    read: { tool: 'get-note', id: 'id', location: 'driveId' },
  }
  const findings = await findingsWith({ block: (block) => ({ ...block, source: located }) })
  assert.match(findings[0]?.sentence ?? '', /names the input field driveId/u)
  assert.equal(findings.length, 1)
})

void test('AC-34: a source search names its query field and a read tool of the package', async () => {
  const searched = (tool: string, query: string, read = 'get-note') => ({
    ...source(read),
    search: { tool, query, items: 'notes', id: 'id' },
  })
  const findings = await findingsWith({
    block: (block) => ({ ...block, source: searched('get-note', 'question') }),
  })
  assert.match(findings[0]?.sentence ?? '', /names the input field question/u)
  assert.equal(findings.length, 1)
  const writes = { ...paymentsBlock(), source: searched('create-refund', 'q', 'retrieve-customer') }
  assert.match(sourceProblem(metadata(writes)) ?? '', /names the tool create-refund/u)
})

void test('FR-13: the registry reads the source of a package and stops on one it cannot use', async () => {
  const listing = { ...paymentsBlock(), source: source('retrieve-customer') }
  assert.equal(sourceProblem(metadata(listing)), undefined)
  assert.equal(sourceProblem(metadata(paymentsBlock())), undefined)
  const writes = { ...paymentsBlock(), source: source('retrieve-customer', 'id', 'create-refund') }
  const message = await within(installedFiles({ [PAYMENTS]: writes }), (root) =>
    refuses(
      Promise.resolve().then(() => connectorPackages(root)),
      'connector-package-bad',
    ),
  )
  assert.match(message, /its source names the tool create-refund, which is not a read tool/u)
  const read = await within(installedFiles({ [PAYMENTS]: listing }), (root) =>
    Promise.resolve(connectorPackages(root)),
  )
  assert.deepEqual(read[0]?.block.source?.read, { tool: 'retrieve-customer', id: 'id' })
})
