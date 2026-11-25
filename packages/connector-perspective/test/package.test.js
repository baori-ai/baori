import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  fieldsOf,
  inputOf,
} from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { folder, spec, readme, operationOf } = connectorPackage(import.meta.dirname)

const named = (operation) => [
  ...inputOf(operation),
  ...fieldsOf(operation.responses[200].content['application/json'].schema),
]

void test('AC-41: the one host, the one read scope and the key in its own header', () => {
  assert.deepEqual(connector.hosts, ['api.perspective.co'])
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.perspective.co'],
  )
  assert.deepEqual(connector.scopes, ['crm:read'])
  assert.deepEqual(connector.signIn, { kind: 'key', header: 'x-perspective-api-key' })
  assert.deepEqual(connector.env, ['PERSPECTIVE_TOKEN'])
  assert.deepEqual(Object.keys(spec.paths), ['/v1/funnels/{funnelId}/contacts/{contactId}'])
})

void test('AC-41: the one tool is a read with crm:read, and no write is declared', () => {
  assert.deepEqual(Object.keys(connector.tools), ['get-contact'])
  const tool = connector.tools['get-contact']
  assert.equal(tool.access, 'read')
  assert.deepEqual(tool.scopes, ['crm:read'])
  assert.equal(Object.hasOwn(tool, 'idempotency'), false)
})

void test('AC-41: every field has a data class, and names, contact details, address and answers are personal', () => {
  assertFieldsClassed(connector, operationOf, named)
  const { fields } = connector.tools['get-contact']
  for (const field of [
    'firstName',
    'lastName',
    'name',
    'email',
    'phone',
    'address',
    'properties',
  ]) {
    assert.equal(fields[field], 'personal', field)
  }
  assert.equal(fields.contactId, 'internal')
  assert.equal(fields.funnelId, 'internal')
})

void test('AC-20: the webhook is an unsigned hint that fetches with get-contact by contactId and names no secret', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'hint',
    fetch: 'get-contact',
    deliveryId: { field: 'contactId' },
    registration: {
      checked: '2026-11-17',
      source:
        'https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel',
      manual: "In the funnel's Webhooks integration, set this URL for the New Lead trigger.",
    },
  })
  assert.equal(connector.tools[connector.webhook.fetch].access, 'read')
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '16 November 2026',
    'HTTP executor',
    'https://developers.perspective.co/api-reference/contacts/get-contact',
    'https://developers.perspective.co/getting-started/errors',
    'https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel',
    'Unconfirmed',
    'contactId',
    'funnelId',
    'RateLimit-Reset',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
