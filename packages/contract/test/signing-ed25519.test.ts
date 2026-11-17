import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnections, checkConnector, checkEntries, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const read = (folder: string, name: string): Doc =>
  JSON.parse(readFileSync(join(here, '..', 'examples', folder, name), 'utf8')) as Doc
const connector = (): Doc => read('connectors', 'connector-ed25519.json')
const webhook = (): Doc => connector().webhook as Doc
const connections = (): Doc => read('connections', 'connections-ed25519.json')
const crmOf = (doc: Doc): Doc => (doc.connections as Record<string, Doc>).crm ?? {}
const signingOf = (doc: Doc): Doc => crmOf(doc).signing as Doc
const withSigning = (signing: Doc): Doc => {
  const doc = connections()
  return { ...doc, connections: { crm: { ...crmOf(doc), signing } } }
}
const routed = (signing: Doc): Doc => ({
  entries: 1,
  routes: [
    {
      kind: 'webhook',
      source: 'crm',
      address: '/webhooks/crm',
      agent: 'lead',
      file: 'entries/agents.ts',
      auth: { kind: 'signature', connection: 'crm' },
      public: false,
      signing: { ...signing, connection: 'crm', tolerance: 300 },
    },
  ],
})
function passes(result: { ok: boolean; problems?: unknown }): void {
  assert.ok(result.ok, result.ok ? '' : explain(result.problems as Parameters<typeof explain>[0]))
}

void test('AC-20: the ed25519 examples name the scheme with a published key, an account and webhookId, and validate', () => {
  passes(checkConnector(connector()))
  passes(checkConnections(connections()))
  passes(checkEntries(routed(signingOf(connections()))))
  assert.equal(webhook().signing, 'ed25519')
  assert.deepEqual(webhook().deliveryId, { field: 'webhookId' })
  assert.equal(webhook().account, 'locationId')
})

void test('AC-20: a public key that is not PEM or base64 text is refused in every place it is held', () => {
  for (const publicKey of [
    'short',
    'MCow{BQYD}K2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJ',
    'x'.repeat(801),
  ]) {
    assert.equal(checkConnector({ ...connector(), webhook: { ...webhook(), publicKey } }).ok, false)
    const signing = { ...signingOf(connections()), publicKey }
    assert.equal(checkConnections(withSigning(signing)).ok, false)
    assert.equal(checkEntries(routed(signing)).ok, false)
  }
})
