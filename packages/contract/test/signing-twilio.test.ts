import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector, checkEntries } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const connector = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector-texts.json'), 'utf8'),
  ) as Doc
const webhook = (): Doc => connector().webhook as Doc
const events = (): Doc => webhook().events as Doc
const typed = (type: Doc): Doc => ({
  ...connector(),
  webhook: { ...webhook(), events: { ...events(), type } },
})

void test('AC-20: a connector names the twilio scheme, its account field and two typed events', () => {
  assert.ok(checkConnector(connector()).ok)
  assert.equal(checkConnector({ ...connector(), accountField: 'Account Sid' }).ok, false)
  assert.equal(
    checkConnector({ ...connector(), webhook: { ...webhook(), signing: 'twilio-v2' } }).ok,
    false,
  )
})

void test('AC-20: a type named for a present or absent field is an event name', () => {
  const field = 'MessageStatus'
  assert.ok(checkConnector(typed({ field, absent: 'message.received' })).ok)
  assert.equal(checkConnector(typed({ field, present: 'message status' })).ok, false)
  assert.equal(checkConnector(typed({ field, absent: '' })).ok, false)
})

void test('AC-20: a route signs with twilio and types its events by a present or absent field', () => {
  const route = {
    kind: 'webhook',
    source: 'texts',
    address: '/webhooks/texts',
    agent: 'texts',
    file: 'entries/agents.ts',
    auth: { kind: 'signature', connection: 'texts' },
    public: false,
    signing: {
      scheme: 'twilio',
      connection: 'texts',
      secret: 'TEXTS_AUTH_TOKEN',
      tolerance: 300,
      deliveryId: { header: 'I-Twilio-Idempotency-Token' },
    },
    events: {
      type: events().type,
      id: events().id,
      on: { 'message.status': (events().emits as Doc)['message.status'] },
    },
  }
  assert.ok(checkEntries({ entries: 1, routes: [route] }).ok)
})
