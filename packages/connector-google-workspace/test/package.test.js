import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')
const GOOGLE = 'https://www.googleapis.com/auth/'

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

const inputOf = (operation) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fieldsOf(schema)),
]

const namedBy = (operation) => [
  ...inputOf(operation),
  ...Object.values(operation.responses).flatMap(({ content }) =>
    fieldsOf(content['application/json'].schema),
  ),
]

void test('AC-2: the hosts are Gmail, Calendar and the Google token host, and the scopes are exactly gmail.readonly, gmail.send and calendar.events', () => {
  assert.deepEqual(connector.hosts, [
    'gmail.googleapis.com',
    'oauth2.googleapis.com',
    'www.googleapis.com',
  ])
  assert.deepEqual(connector.scopes, ['calendar.events', 'gmail.readonly', 'gmail.send'])
  assert.deepEqual(connector.signIn.scopes, [
    `${GOOGLE}gmail.readonly`,
    `${GOOGLE}gmail.send`,
    `${GOOGLE}calendar.events`,
  ])
  assert.equal(connector.signIn.endUser, true)
  assert.deepEqual(connector.env, ['GOOGLE_WORKSPACE_CLIENT_ID', 'GOOGLE_WORKSPACE_CLIENT_SECRET'])
})

void test('AC-2: each of the five tools is marked read or write with its scope', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [name, tool.access])
  assert.deepEqual(declared, [
    ['search-messages', 'read'],
    ['read-message', 'read'],
    ['send-message', 'write'],
    ['list-events', 'read'],
    ['create-event', 'write'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.ok(tool.scopes.every((scope) => connector.scopes.includes(scope)))
  }
})

void test('AC-2: every field of every tool carries a data class, and addresses, subjects, bodies and guests are personal', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields).sort(), named, name)
  }
  const personal = {
    'search-messages': ['from', 'subject'],
    'read-message': ['from', 'to', 'cc', 'subject', 'text'],
    'send-message': ['to', 'cc', 'subject', 'body'],
    'create-event': ['summary', 'description', 'attendees', 'email'],
  }
  for (const [name, fields] of Object.entries(personal)) {
    for (const field of fields) assert.equal(connector.tools[name].fields[field], 'personal', field)
  }
})

void test('AC-2: no tool takes raw message text or raw query syntax, and no webhook signing scheme is named', () => {
  for (const tool of Object.values(connector.tools)) {
    const input = inputOf(operationOf(tool.operation))
    for (const raw of ['raw', 'q', 'query', 'mime']) assert.ok(!input.includes(raw), raw)
  }
  assert.equal(connector.webhook, undefined)
  assert.deepEqual(connector.tools['search-messages'].compose, {
    param: 'q',
    first: 'in:inbox',
    terms: { from: 'from:', subject: 'subject:', after: 'after:', before: 'before:' },
  })
  const subject = operationOf('searchMessages').parameters.find(({ name }) => name === 'subject')
  const word = new RegExp(subject.schema.pattern, 'u')
  for (const bad of ['a b', 'from:x', 'a"b', '(x', '-x']) assert.equal(word.test(bad), false, bad)
})

void test('AC-7: send-message refuses a line break in its subject and takes only plain addresses', () => {
  const body = operationOf('sendMessage').requestBody.content['application/json'].schema
  const line = new RegExp(body.properties.subject.pattern, 'u')
  assert.equal(line.test('Hello\r\nBcc: someone@example.com'), false)
  assert.equal(line.test('Hello'), true)
  const address = new RegExp(body.properties.to.items.pattern, 'u')
  assert.equal(address.test('a@example.com\nBcc: b@example.com'), false)
  assert.equal(body.additionalProperties, false)
  assert.deepEqual(connector.tools['send-message'].message, {
    kind: 'compose',
    field: 'raw',
    sender: { operation: 'getProfile', field: 'emailAddress' },
  })
})

void test('AC-8: create-event invites every guest, says so, and keys on its operation id', () => {
  const [sendUpdates] = operationOf('createEvent').parameters
  assert.deepEqual(sendUpdates.schema, {
    type: 'string',
    default: 'all',
    oneOf: [{ const: 'all', title: 'an invitation goes to every guest' }],
  })
  assert.deepEqual(connector.tools['create-event'].idempotency, {
    accepted: true,
    field: 'id',
    alphabet: 'base32hex',
    duplicate: 409,
  })
  assert.deepEqual(connector.tools['send-message'].idempotency, { accepted: false })
})

void test('AC-9 AC-10: the sign-in is Google OAuth with its RFC 7009 revoke, on the package own keys', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'person',
    authorize: 'https://accounts.google.com/o/oauth2/v2/auth',
    token: 'https://oauth2.googleapis.com/token',
    revoke: 'https://oauth2.googleapis.com/revoke',
    revokeMethod: 'POST',
    scopes: [`${GOOGLE}gmail.readonly`, `${GOOGLE}gmail.send`, `${GOOGLE}calendar.events`],
    endUser: true,
  })
  assert.doesNotMatch(JSON.stringify(connector), /GOOGLE_DRIVE/u)
})

void test('FR-4 FR-6: the README records the sources dated 15 November 2026 and gmail.readonly as restricted', () => {
  for (const words of [
    '15 November 2026',
    'restricted',
    'test users',
    'gmail.googleapis.com',
    'collisions',
    'Pub/Sub',
  ]) {
    assert.ok(readme.includes(words), words)
  }
  assert.match(connector.tools['read-message'].message.kind, /^read$/u)
})
