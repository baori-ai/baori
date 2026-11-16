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
const connector = (): Doc => read('connectors', 'connector-hint.json')
const webhook = (): Doc => connector().webhook as Doc
const connections = (): Doc => read('connections', 'connections-hint.json')
const funnelOf = (doc: Doc): Doc => (doc.connections as Record<string, Doc>).funnel ?? {}
const signingOf = (): Doc => funnelOf(connections()).signing as Doc
const withSigning = (signing: Doc): Doc => {
  const doc = connections()
  return { ...doc, connections: { funnel: { ...funnelOf(doc), signing } } }
}
const routed = (signing: Doc): Doc => ({
  entries: 1,
  routes: [
    {
      kind: 'webhook',
      source: 'funnel',
      address: '/webhooks/funnel',
      agent: 'lead',
      file: 'entries/agents.ts',
      auth: { kind: 'signature', connection: 'funnel' },
      public: false,
      signing: { ...signing, connection: 'funnel', tolerance: 300 },
    },
  ],
})
const unfetched = (): Doc =>
  Object.fromEntries(Object.entries(signingOf()).filter(([field]) => field !== 'fetch'))
function passes(result: { ok: boolean; problems?: unknown }): void {
  assert.ok(result.ok, result.ok ? '' : explain(result.problems as Parameters<typeof explain>[0]))
}
function refusedEverywhere(signing: Doc): void {
  const { scheme, ...rest } = signing
  assert.equal(checkConnector({ ...connector(), webhook: { ...rest, signing: scheme } }).ok, false)
  assert.equal(checkConnections(withSigning(signing)).ok, false)
  assert.equal(checkEntries(routed(signing)).ok, false)
}

void test('AC-20: the hint examples name a fetch tool and a delivery id field with no secret, and validate', () => {
  passes(checkConnector(connector()))
  passes(checkConnections(connections()))
  passes(checkEntries(routed(signingOf())))
  assert.equal(webhook().signing, 'hint')
  assert.equal(webhook().fetch, 'get-contact')
  assert.equal(webhook().secret, undefined)
})

void test('AC-20: a hint with a secret, with no fetch tool or with a header delivery id is refused', () => {
  refusedEverywhere({ ...signingOf(), secret: 'FUNNEL_WEBHOOK_SECRET' })
  refusedEverywhere(unfetched())
  refusedEverywhere({ ...signingOf(), deliveryId: { header: 'X-Request-Id' } })
})

void test('AC-20: another scheme still needs its secret and may not name a fetch tool', () => {
  const signed = unfetched()
  refusedEverywhere({ ...signed, scheme: 'hmac-sha256' })
  refusedEverywhere({ ...signingOf(), scheme: 'hmac-sha256', secret: 'FUNNEL_WEBHOOK_SECRET' })
  passes(
    checkConnections(withSigning({ ...signed, scheme: 'hmac-sha256', secret: 'FUNNEL_SECRET' })),
  )
})
