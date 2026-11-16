import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnections } from '@baori/contract'

import { connectionHealth } from '../src/connections/health.js'
import { signingFindings } from '../src/connector/checks-signing.js'
import { withPackageSigning } from '../src/webhooks/signing.js'

const webhook = { signing: 'hint', fetch: 'get-contact', deliveryId: { field: 'contactId' } }
const tools = { 'get-contact': { access: 'read' }, 'add-note': { access: 'write' } }

const signedWith = (block: Record<string, unknown>, driver = 'funnel') =>
  withPackageSigning(
    { format: 1, connections: { funnel: { driver, settings: {}, env: [] } } },
    [],
    [{ name: '@baori/connector-funnel', folder: '.', block: { driver, webhook: block } } as never],
  )

const findings = (baori: Record<string, unknown>) => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-hint-'))
  const manifest = { name: '@baori/connector-funnel', baori }
  writeFileSync(join(folder, 'package.json'), JSON.stringify(manifest))
  return signingFindings(folder).map(({ sentence }) => sentence)
}

void test('AC-20: a package naming hint gives its connection the fetch tool and the id field, and no secret key', () => {
  const { connections, keys } = signedWith(webhook)
  const signing = connections.connections.funnel?.signing
  assert.deepEqual(signing, {
    scheme: 'hint',
    fetch: 'get-contact',
    deliveryId: { field: 'contactId' },
  })
  assert.deepEqual(keys, [])
  assert.ok(checkConnections(connections).ok)
  const inputs = {
    granted: new Set<string>(),
    present: new Set<string>(),
    signed: new Set(['funnel']),
  }
  const [health] = connectionHealth(signedWith(webhook, 'fakes').connections, inputs)
  assert.equal(health?.state, 'green')
})

void test('AC-20: the connector rule accepts a hint that fetches with a read tool of the package', () => {
  assert.deepEqual(findings({ env: [], tools, webhook }), [])
})

void test('AC-20: the connector rule refuses a hint fetching with a write tool, an unknown tool or none', () => {
  for (const fetch of ['add-note', 'get-deal', undefined]) {
    const [sentence] = findings({ env: [], tools, webhook: { ...webhook, fetch } })
    assert.match(sentence ?? '', /is not a read tool of the package/)
  }
  assert.match(findings({ env: [], webhook })[0] ?? '', /is not a read tool/)
})

void test('AC-20: the connector rule refuses a hint naming a secret, and a signed scheme naming fetch', () => {
  const secret = 'FUNNEL_WEBHOOK_SECRET'
  const [hinted] = findings({ env: [secret], tools, webhook: { ...webhook, secret } })
  assert.match(hinted ?? '', /Leave secret out/)
  const signed = { signing: 'hmac-sha256', secret, fetch: 'get-contact' }
  const [fetched] = findings({ env: [secret], tools, webhook: signed })
  assert.match(fetched ?? '', /Only the hint scheme fetches/)
})
