import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const base = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector.json'), 'utf8'),
  ) as Doc

const call = (method: string, path: string): Doc => ({ method, path })

const api: Doc = {
  server: 'https://api.payments.example',
  list: call('GET', '/v1/webhooks?limit=100'),
  create: call('POST', '/v1/webhooks'),
  update: call('POST', '/v1/webhooks/{id}'),
  items: 'data',
  encoding: 'form',
  address: 'url',
  events: 'enabled_events',
  id: 'id',
  secret: 'secret',
  scope: 'Webhook Endpoints: Write',
}

const found = { checked: '2026-11-17', source: 'https://docs.payments.example/webhooks' }

const registered = (registration: Doc): Doc => {
  const doc = base()
  return { ...doc, webhook: { ...(doc.webhook as Doc), registration } }
}

void test('AC-43: a package declares how its vendor registers a webhook, through the API or by hand', () => {
  assert.equal(checkConnector(registered({ ...found, api })).ok, true)
  assert.equal(
    checkConnector(registered({ ...found, manual: 'Paste the address in the dashboard.' })).ok,
    true,
  )
})

void test('AC-45: the package checker refuses a registration with no dated source, both ways or neither', () => {
  const refused: Doc[] = [
    { api },
    { ...found },
    { ...found, api, manual: 'both' },
    { ...found, checked: '17 November', manual: 'by hand' },
    { ...found, source: 'http://docs.payments.example', manual: 'by hand' },
    { ...found, api: { ...api, encoding: 'xml' } },
    { ...found, api: { ...api, scope: undefined } },
    { ...found, api: { ...api, list: call('DELETE', '/v1/webhooks') } },
  ]
  for (const registration of refused) {
    assert.equal(checkConnector(registered(registration)).ok, false, JSON.stringify(registration))
  }
})
