import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import { connectorPackage, fieldsOf, inputOf } from '../../../test/connectors/package-support.js'

const { readme, operationOf } = connectorPackage(import.meta.dirname)
const LOGIN = 'https://login.microsoftonline.com/common/oauth2/v2.0/'

const namedBy = (operation) => [
  ...inputOf(operation),
  ...Object.values(operation.responses).flatMap(({ content }) =>
    fieldsOf(content?.['application/json'].schema),
  ),
]

const bodyOf = (id) => operationOf(id).requestBody.content['application/json'].schema

void test('AC-41: the hosts are Graph and the Microsoft login host, and each tool takes its narrowest scope', () => {
  assert.deepEqual(connector.hosts, ['graph.microsoft.com', 'login.microsoftonline.com'])
  assert.deepEqual(connector.scopes, [
    'calendars.read',
    'calendars.readwrite',
    'mail.read',
    'mail.send',
  ])
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes,
  ])
  assert.deepEqual(declared, [
    ['search-messages', 'read', ['mail.read']],
    ['read-message', 'read', ['mail.read']],
    ['send-message', 'write', ['mail.send']],
    ['list-events', 'read', ['calendars.read']],
    ['create-event', 'write', ['calendars.readwrite']],
  ])
  const granted = connector.signIn.scopes.map((scope) => scope.toLowerCase())
  for (const tool of Object.values(connector.tools)) {
    assert.ok(tool.scopes.every((scope) => connector.scopes.includes(scope)))
    assert.ok(tool.scopes.every((scope) => granted.includes(scope)))
  }
})

void test('AC-41: every field of every tool carries a data class, and addresses, subjects and bodies are personal', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    const extra = tool.idempotency?.field === undefined ? [] : [tool.idempotency.field]
    assert.deepEqual(
      Object.keys(tool.fields).sort(),
      [...new Set([...named, ...extra])].sort(),
      name,
    )
  }
  const personal = {
    'search-messages': ['from', 'subject', 'address', 'bodyPreview'],
    'read-message': ['from', 'toRecipients', 'ccRecipients', 'subject', 'content'],
    'send-message': ['toRecipients', 'ccRecipients', 'subject', 'content', 'address'],
    'list-events': ['subject', 'attendees', 'address'],
    'create-event': ['subject', 'content', 'attendees', 'address'],
  }
  for (const [name, fields] of Object.entries(personal)) {
    for (const field of fields) assert.equal(connector.tools[name].fields[field], 'personal', field)
  }
})

void test('AC-42: no tool takes raw query syntax or MIME, the search is a quoted $search and no webhook is named', () => {
  for (const tool of Object.values(connector.tools)) {
    const input = inputOf(operationOf(tool.operation))
    for (const raw of ['$search', '$filter', 'search', 'filter', 'q', 'query', 'mime']) {
      assert.ok(!input.includes(raw), raw)
    }
  }
  assert.equal(connector.webhook, undefined)
  assert.deepEqual(connector.tools['search-messages'].compose, {
    param: '$search',
    quoted: true,
    terms: { from: 'from:', subject: 'subject:', after: 'received>', before: 'received<' },
  })
  const subject = operationOf('searchMessages').parameters.find(({ name }) => name === 'subject')
  const word = new RegExp(subject.schema.pattern, 'u')
  for (const bad of ['a b', 'from:x', 'a"b', '(x', 'a\\b']) assert.equal(word.test(bad), false, bad)
})

void test('AC-42: send-message takes a one-line subject, plain text only and plain addresses', () => {
  const message = bodyOf('sendMessage').properties.message
  assert.equal(new RegExp(message.properties.subject.pattern, 'u').test('Hi\r\nBcc: x'), false)
  assert.deepEqual(message.properties.body.properties.contentType.const, 'Text')
  const address = message.properties.toRecipients.items.properties.emailAddress.properties.address
  assert.equal(new RegExp(address.pattern, 'u').test('a@example.com\nBcc: b@example.com'), false)
  assert.equal(message.additionalProperties, false)
  assert.equal(bodyOf('sendMessage').additionalProperties, false)
})

void test('AC-30: send-message has no idempotency key, and create-event keys on its transactionId', () => {
  assert.deepEqual(connector.tools['send-message'].idempotency, { accepted: false })
  assert.deepEqual(connector.tools['create-event'].idempotency, {
    accepted: true,
    field: 'transactionId',
  })
  assert.ok(!('transactionId' in bodyOf('createEvent').properties))
})

void test('AC-46: the sign-in is the Microsoft identity platform on common, with the package own client keys', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'person',
    authorize: `${LOGIN}authorize`,
    token: `${LOGIN}token`,
    scopes: ['offline_access', 'Mail.Read', 'Mail.Send', 'Calendars.Read', 'Calendars.ReadWrite'],
    grantedScope: 'entra',
    endUser: true,
  })
  assert.deepEqual(connector.env, ['MICROSOFT_365_CLIENT_ID', 'MICROSOFT_365_CLIENT_SECRET'])
  assert.doesNotMatch(JSON.stringify(connector), /TEAMS|SHAREPOINT|GOOGLE/u)
})

void test('AC-43: the README dates its Microsoft sources, states the HTTP path and why, and the unconfirmed facts', () => {
  for (const words of [
    '17 November 2026',
    'https://learn.microsoft.com/',
    'Path taken',
    'Agent 365',
    'Copilot Credits',
    'Retry-After',
    'validationToken',
    'clientState',
    'Not confirmed on a live tenant',
    '`common`',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})
