import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  inputOf,
  propertiesOf,
} from '../../../test/connectors/package-support.js'

const { folder, readme, operationOf } = connectorPackage(import.meta.dirname)

const named = (operation) => {
  const code = Object.keys(operation.responses).find((one) => one.startsWith('2'))
  const answer = operation.responses[code].content?.['application/json'].schema
  return [...inputOf(operation, propertiesOf), ...propertiesOf(answer)]
}

void test('AC-27: no fixed host, the connection names its data centre host, and the key goes as a bearer token', () => {
  assert.deepEqual(connector.hosts, [])
  assert.equal(connector.siteHost, '.api.mailchimp.com')
  assert.deepEqual(connector.scopes, ['read', 'write'])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.equal(connector.version, '3.0')
  assert.deepEqual(connector.env, ['MAILCHIMP_API_KEY'])
  assert.equal(Object.hasOwn(connector, 'webhook'), false)
})

void test('AC-41: each tool is read or write with the one key permission it needs, and no campaign is sent', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['get-list', 'read', 'read'],
    ['get-member', 'read', 'read'],
    ['upsert-member', 'write', 'write'],
    ['tag-member', 'write', 'write'],
    ['list-campaigns', 'read', 'read'],
  ])
  for (const [name, tool] of Object.entries(connector.tools)) {
    assert.equal(tool.operation, name)
    if (tool.access === 'write') assert.deepEqual(tool.idempotency, { accepted: false }, name)
  }
  for (const left of [
    'send-campaign',
    'create-campaign',
    'delete-member',
    'archive-member',
    'batch',
  ])
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
})

void test('AC-41: every field of every tool has a data class, and the email, its hash and names are personal', () => {
  assertFieldsClassed(connector, operationOf, named)
  const { tools } = connector
  for (const tool of ['get-member', 'upsert-member']) {
    for (const field of [
      'email_address',
      'subscriber_hash',
      'id',
      'full_name',
      'merge_fields',
      'unique_email_id',
    ])
      assert.equal(tools[tool].fields[field], 'personal', `${tool} ${field}`)
  }
  assert.equal(tools['tag-member'].fields.subscriber_hash, 'personal')
  assert.equal(tools['list-campaigns'].fields.subject_line, 'internal')
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'MCP server',
    'https://mailchimp.com/developer/marketing/build/ai-tools/mcp-server/',
    'https://mailchimp.com/developer/marketing/api-concepts/authentication/',
    'https://mailchimp.com/developer/marketing/api-concepts/rate-limits-and-timeouts/',
    'https://mailchimp.com/developer/marketing/api-concepts/webhooks/',
    'X-Mailchimp-Signature',
    'MD5',
    'Unconfirmed',
    'broadcast',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is private', () => {
  assertInstallsNothing(folder)
})
