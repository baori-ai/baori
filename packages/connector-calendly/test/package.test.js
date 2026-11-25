import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as support from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { folder, readme, operationOf } = support.connectorPackage(import.meta.dirname)

const answerOf = ({ responses }) =>
  Object.entries(responses).find(([code]) => code.startsWith('2'))[1].content['application/json']
    .schema
const named = (operation) => [
  ...support.inputOf(operation, support.propertiesOf),
  ...support.propertiesOf(answerOf(operation)),
]

void test('AC-24: one host, JSON bodies, and the personal access token sent as a bearer token', () => {
  assert.deepEqual(connector.hosts, ['api.calendly.com'])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.equal(connector.encoding, 'json')
  assert.equal(connector.version, 'v2')
  assert.deepEqual(connector.env, ['CALENDLY_API_TOKEN', 'CALENDLY_WEBHOOK_SIGNING_KEY'])
  assert.deepEqual(connector.scopes, [
    'users:read',
    'scheduled_events:read',
    'scheduled_events:write',
    'scheduling_links:write',
  ])
})

void test('AC-41: each tool is read or write on the one Calendly scope its endpoint needs, and nothing books or deletes', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['get-current-user', 'read', 'users:read'],
    ['list-scheduled-events', 'read', 'scheduled_events:read'],
    ['get-scheduled-event', 'read', 'scheduled_events:read'],
    ['list-event-invitees', 'read', 'scheduled_events:read'],
    ['cancel-scheduled-event', 'write', 'scheduled_events:write'],
    ['create-scheduling-link', 'write', 'scheduling_links:write'],
  ])
  for (const [name, tool] of Object.entries(connector.tools)) {
    assert.equal(tool.operation, name)
    if (tool.access === 'write') assert.deepEqual(tool.idempotency, { accepted: false }, name)
  }
  for (const left of [
    'create-event-invitee',
    'mark-no-show',
    'delete-invitee-data',
    'create-webhook-subscription',
    'create-event-type',
  ])
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
})

void test('AC-41: every field of every tool has a data class, and people, emails, answers and reasons are personal', () => {
  support.assertFieldsClassed(connector, operationOf, named)
  const { tools } = connector
  for (const field of [
    'name',
    'email',
    'questions_and_answers',
    'answer',
    'reason',
    'text_reminder_number',
  ])
    assert.equal(tools['list-event-invitees'].fields[field], 'personal', field)
  for (const field of ['email', 'name', 'scheduling_url'])
    assert.equal(tools['get-current-user'].fields[field], 'personal', field)
  for (const field of ['user_email', 'event_guests', 'location', 'invitee_email'])
    assert.equal(tools['list-scheduled-events'].fields[field], 'personal', field)
  assert.equal(tools['cancel-scheduled-event'].fields.reason, 'personal')
  assert.equal(tools['get-scheduled-event'].fields.start_time, 'internal')
})

void test('AC-20: the webhook reads the Stripe-style signature from Calendly-Webhook-Signature and keys each event by its time and type', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'stripe',
    secret: 'CALENDLY_WEBHOOK_SIGNING_KEY',
    signatureHeader: 'Calendly-Webhook-Signature',
    deliveryId: { field: 'created_at', with: 'event' },
    registration: {
      checked: '2026-11-17',
      source: 'https://developer.calendly.com/api-docs/c1ddc06ce1f1b-create-webhook-subscription',
      manual:
        "Create a webhook subscription with this URL and the events below, with a signing key you also set as the connection's signing secret.",
    },
  })
  assert.deepEqual(events.type, { field: 'event' })
  assert.deepEqual(events.id, { field: 'created_at', with: 'event' })
  assert.deepEqual(events.occurredAt, { field: 'created_at', unit: 'iso' })
  assert.deepEqual(Object.keys(events.emits), ['invitee.created', 'invitee.canceled'])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'MCP server',
    'personal access tokens',
    'https://developer.calendly.com/docs/mcp/calendly-mcp-server',
    'https://developer.calendly.com/docs/authentication/scopes',
    'https://developer.calendly.com/api-docs/overview/rate-limits',
    'https://developer.calendly.com/api-docs/overview/webhooks/webhook-signatures',
    'https://developer.calendly.com/api-docs/overview/webhooks/webhook-errors',
    'Calendly-Webhook-Signature',
    'X-RateLimit-Reset',
    'Event is already canceled',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  support.assertInstallsNothing(folder)
})
