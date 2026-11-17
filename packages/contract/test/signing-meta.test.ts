import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnections, checkConnector, checkEntries } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const texts = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector-texts.json'), 'utf8'),
  ) as Doc
const items = { path: ['entry', 'changes', 'value'], lists: ['messages', 'statuses'] }
const signed = {
  signatureHeader: 'X-Hub-Signature-256',
  encoding: 'hex',
  prefix: 'sha256=',
  timestamp: false,
  items: { ...items, keep: ['metadata'] },
  verifyToken: 'CHATS_VERIFY_TOKEN',
}
const deliveryId = { field: 'id', with: 'status' }
const connector = (more: Doc = {}): Doc => {
  const base = texts()
  const webhook = base.webhook as Doc
  return {
    ...base,
    webhook: {
      ...webhook,
      signing: 'hmac-sha256',
      deliveryId,
      account: 'metadata.phone_number_id',
      events: { ...(webhook.events as Doc), id: deliveryId },
      ...signed,
      ...more,
    },
  }
}
const signing = { scheme: 'hmac-sha256', secret: 'CHATS_APP_SECRET', deliveryId, ...signed }

void test('AC-21: a connector names where Meta nests its events, a nested account and its verify token', () => {
  assert.ok(checkConnector(connector()).ok)
  for (const bad of [
    { items: { path: ['entry'] } },
    { items: { ...items, lists: [] } },
    { items: { ...items, path: ['entry changes'] } },
    { verifyToken: 'verify-token' },
    { account: 'metadata..phone_number_id' },
    { deliveryId: { field: 'id', with: 'a status' } },
  ]) {
    assert.equal(checkConnector(connector(bad)).ok, false, JSON.stringify(bad))
  }
})

void test('AC-21: a connection and a route carry the nested items, the id with its status and the token', () => {
  const account = { field: 'metadata.phone_number_id', id: '106540352242922' }
  const connection = {
    driver: 'whatsapp',
    settings: { account: account.id },
    env: [{ setting: 'appSecret', key: 'CHATS_APP_SECRET', fallback: false }],
    hosts: ['graph.facebook.com'],
    signing: { ...signing, account },
  }
  assert.ok(checkConnections({ format: 1, connections: { chats: connection } }).ok)
  const route = {
    kind: 'webhook',
    source: 'chats',
    address: '/webhooks/chats',
    agent: 'chats',
    file: 'entries/agents.ts',
    auth: { kind: 'signature', connection: 'chats' },
    public: false,
    signing: { ...signing, connection: 'chats', tolerance: 300, account },
  }
  assert.ok(checkEntries({ entries: 1, routes: [route] }).ok)
  const extra = { ...route, signing: { ...route.signing, items: { ...items, more: true } } }
  assert.equal(checkEntries({ entries: 1, routes: [extra] }).ok, false)
})
