import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')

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
  ...Object.values(operation.responses).flatMap(({ content }) =>
    fieldsOf(content['application/json'].schema),
  ),
]

const SCOPES = [
  'crm.objects.contacts.read',
  'crm.objects.contacts.write',
  'crm.objects.deals.read',
  'crm.objects.deals.write',
]

void test('AC-2: the hosts are api.hubapi.com and the scopes are oauth and the four CRM scopes', () => {
  assert.deepEqual(connector.hosts, ['api.hubapi.com'])
  assert.deepEqual(connector.scopes, [...SCOPES, 'oauth'])
  assert.deepEqual(connector.signIn.scopes, ['oauth', ...SCOPES])
  assert.deepEqual(connector.env, ['HUBSPOT_CLIENT_ID', 'HUBSPOT_CLIENT_SECRET'])
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.hubapi.com'],
  )
})

void test('AC-2: each of the nine tools is marked read or write with its scope', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [name, tool.access])
  assert.deepEqual(declared, [
    ['get-contact', 'read'],
    ['search-contacts', 'read'],
    ['create-contact', 'write'],
    ['update-contact', 'write'],
    ['get-deal', 'read'],
    ['search-deals', 'read'],
    ['update-deal', 'write'],
    ['create-note', 'write'],
    ['search-notes', 'read'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.ok(tool.scopes.every((scope) => SCOPES.includes(scope)))
  }
})

void test('AC-2: every field of every tool carries a data class, and contact names, email and phone are personal', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields).sort(), named, name)
  }
  for (const field of ['email', 'phone', 'firstname', 'lastname']) {
    assert.equal(connector.tools['get-contact'].fields[field], 'personal', field)
  }
})

void test('AC-4: the sign-in addresses are package data on the 2026-09 token and 2026-03 revoke paths', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'person',
    authorize: 'https://app.hubspot.com/oauth/authorize',
    token: 'https://api.hubapi.com/oauth/2026-09/token',
    revoke: 'https://api.hubapi.com/oauth/2026-03/token/revoke',
    revokeMethod: 'POST',
    scopes: ['oauth', ...SCOPES],
  })
  assert.equal(connector.version, '2026-09')
})

void test('AC-5: no OAuth v1 address, numbered CRM path or token in a path or query is declared', () => {
  const { authorize, token, revoke } = connector.signIn
  for (const address of [authorize, token, revoke]) {
    assert.match(address, /^https:\/\/[a-z.]+\/[a-z0-9/-]+$/u, address)
    assert.doesNotMatch(address, /\/oauth\/v\d|token=|secret|refresh_token|access_token/iu)
  }
  for (const path of Object.keys(spec.paths)) {
    assert.match(path, /^\/crm\/(objects|associations)\/2026-09\//u)
  }
  const text = JSON.stringify({ connector, spec })
  assert.doesNotMatch(text, /\/crm\/v\d|\/oauth\/v\d|hapikey|Service Key/iu)
})

void test('FR-14: the README records the inferred notes path, the sources dated 15 November 2026 and the open points', () => {
  for (const words of [
    '15 November 2026',
    '/crm/objects/2026-09/notes',
    'inferred',
    'public address',
    'account',
  ]) {
    assert.ok(readme.includes(words), words)
  }
  assert.deepEqual(connector.webhook, {
    signing: 'hubspot-v3',
    secret: 'HUBSPOT_CLIENT_SECRET',
    deliveryId: { field: 'eventId' },
    account: 'portalId',
    events: connector.webhook.events,
  })
})

void test('the package runs nothing on install and is private', () => {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.equal(manifest.private, true)
})
