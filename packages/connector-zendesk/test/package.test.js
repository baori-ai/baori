import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const fieldsOf = (schema) =>
  Object.entries(schema?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...fieldsOf(inner),
    ...fieldsOf(inner.items),
  ])

const namedBy = (operation) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fieldsOf(schema)),
  ...fieldsOf(operation.responses[200].content['application/json'].schema),
]

void test('AC-2: the block has no API token key and signs a person in at the {site} addresses', () => {
  assert.deepEqual(connector.env, [
    'ZENDESK_CLIENT_ID',
    'ZENDESK_CLIENT_SECRET',
    'ZENDESK_WEBHOOK_SECRET',
  ])
  assert.equal(
    connector.env.some((key) => /TOKEN|API_KEY|PASSWORD|EMAIL/u.test(key)),
    false,
  )
  assert.deepEqual(connector.signIn, {
    kind: 'person',
    authorize: 'https://{site}/oauth/authorizations/new',
    token: 'https://{site}/oauth/tokens',
    revoke: 'https://{site}/api/v2/oauth/tokens/current',
    revokeMethod: 'DELETE',
    tokenScope: true,
    rotatesRefresh: true,
    scopes: ['read', 'tickets:read', 'tickets:write'],
  })
  assert.deepEqual(connector.hosts, [])
  assert.equal(connector.siteHost, '.zendesk.com')
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://{site}/api/v2'],
  )
})

void test('AC-2: each of the five tools declares its access and scopes', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['add-comment', 'write', 'tickets:write'],
    ['get-ticket', 'read', 'tickets:read'],
    ['list-ticket-comments', 'read', 'tickets:read'],
    ['search-tickets', 'read', 'read'],
    ['update-status', 'write', 'tickets:write'],
  ])
  const needed = Object.values(connector.tools).flatMap((tool) => tool.scopes)
  assert.deepEqual(connector.scopes, [...new Set(needed)].sort())
})

void test('AC-2: every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields).sort(), named, name)
  }
})

void test('AC-2: the package names the hmac-sha256 scheme with the Zendesk headers', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'hmac-sha256',
    secret: 'ZENDESK_WEBHOOK_SECRET',
    deliveryId: { header: 'X-Zendesk-Webhook-Invocation-Id' },
    events: connector.webhook.events,
  })
})

void test('AC-32: requester email and name, comment bodies and ticket text are personal', () => {
  const { tools } = connector
  assert.equal(tools['get-ticket'].fields.email, 'personal')
  assert.equal(tools['get-ticket'].fields.name, 'personal')
  assert.equal(tools['search-tickets'].fields.requester, 'personal')
  for (const field of ['subject', 'description']) {
    assert.equal(tools['get-ticket'].fields[field], 'personal', field)
  }
  assert.equal(tools['list-ticket-comments'].fields.body, 'personal')
  assert.equal(tools['add-comment'].fields.body, 'personal')
})

void test('FR-19: the fake reads a ticket with its requester and refuses one it does not hold', () => {
  const read = fake['get-ticket']({ ticket_id: 1 })
  assert.equal(read.ticket.status, 'open')
  assert.equal(read.users[0].email, 'customer@example.com')
  assert.throws(() => fake['get-ticket']({ ticket_id: 404 }), /RecordNotFound/u)
})

void test('FR-19: the fake pages comments oldest first and the cursor gives the rest', () => {
  const first = fake['list-ticket-comments']({ ticket_id: 1 })
  assert.equal(first.comments.length, 100)
  assert.equal(first.meta.has_more, true)
  const rest = fake['list-ticket-comments']({
    ticket_id: 1,
    'page[after]': first.meta.after_cursor,
  })
  assert.equal(rest.comments.length, 20)
  assert.equal(rest.meta.has_more, false)
  assert.equal(rest.meta.after_cursor, null)
  const ids = [...first.comments, ...rest.comments].map(({ id }) => id)
  assert.deepEqual(
    ids,
    [...ids].sort((a, b) => a - b),
  )
  const small = fake['list-ticket-comments']({ ticket_id: 3, 'page[size]': 1 })
  assert.equal(small.comments.length, 1)
})

void test('FR-19: the fake searches by each plain filter, newest first', () => {
  const ids = (input) => fake['search-tickets'](input).results.map(({ id }) => id)
  assert.deepEqual(ids({}), [3, 2, 1])
  assert.deepEqual(ids({ status: 'open' }), [1])
  assert.deepEqual(ids({ requester: 'customer@example.com' }), [3, 1])
  assert.deepEqual(ids({ text: 'Damaged' }), [1])
  assert.deepEqual(ids({ created_since: '2026-01-06' }), [3, 2])
  assert.deepEqual(ids({ updated_since: '2026-01-07' }), [3])
  assert.deepEqual(ids({ status: 'hold' }), [])
  assert.equal(fake['search-tickets']().count, 3)
})

void test('FR-19: the fake adds a comment and sets a status, and refuses a closed ticket', () => {
  const body = { ticket: { comment: { body: 'An example note.' } } }
  assert.equal(fake['add-comment']({ ticket_id: 1, ...body }).ticket.id, 1)
  const set = fake['update-status']({ ticket_id: 3, ticket: { status: 'solved' } })
  assert.equal(set.ticket.status, 'solved')
  assert.throws(
    () => fake['update-status']({ ticket_id: 2, ticket: { status: 'open' } }),
    /closed/u,
  )
  assert.throws(() => fake['add-comment']({ ticket_id: 2, ...body }), /closed/u)
})

void test('the package runs nothing on install and is private', () => {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.equal(manifest.private, true)
  assert.equal(manifest.type, 'module')
})
