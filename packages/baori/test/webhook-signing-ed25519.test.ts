import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnections, type Connections } from '@baori/contract'

import { connectionHealth } from '../src/connections/health.js'
import { signingFindings } from '../src/connector/checks-signing.js'
import { withPackageSigning } from '../src/webhooks/signing.js'

const PUBLISHED = 'MCowBQYDK2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJrHCDiOg='

const webhook = {
  signing: 'ed25519',
  secret: 'CRM_WEBHOOK_PUBLIC_KEY',
  publicKey: PUBLISHED,
  deliveryId: { field: 'webhookId' },
  account: 'locationId',
}

const signedWith = (block: Record<string, unknown>, driver = 'crm'): Connections =>
  withPackageSigning(
    { format: 1, connections: { crm: { driver, settings: { account: 'loc-1' }, env: [] } } },
    [],
    [{ name: '@baori/connector-crm', folder: '.', block: { driver, webhook: block } } as never],
  ).connections

void test('AC-20: a package naming ed25519 gives its connection the published key, the account and webhookId', () => {
  const connections = signedWith(webhook)
  assert.deepEqual(connections.connections.crm?.signing, {
    scheme: 'ed25519',
    secret: 'CRM_WEBHOOK_PUBLIC_KEY',
    publicKey: PUBLISHED,
    deliveryId: { field: 'webhookId' },
    account: { field: 'locationId', id: 'loc-1' },
  })
  assert.ok(checkConnections(connections).ok)
})

void test('AC-20: doctor needs no env key for a published public key, and still needs one when none is published', () => {
  const signed = new Set(['crm'])
  const inputs = { granted: new Set<string>(), present: new Set<string>(), signed }
  const [published] = connectionHealth(signedWith(webhook, 'fakes'), inputs)
  assert.equal(published?.state, 'green')
  const unpublished = Object.fromEntries(
    Object.entries(webhook).filter(([field]) => field !== 'publicKey'),
  )
  const [bare] = connectionHealth(signedWith(unpublished, 'fakes'), inputs)
  assert.deepEqual(bare?.missing, ['CRM_WEBHOOK_PUBLIC_KEY not set'])
})

void test('AC-20: the connector rule accepts the ed25519 scheme', () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-ed25519-'))
  const baori = { env: ['CRM_WEBHOOK_PUBLIC_KEY'], webhook }
  writeFileSync(
    join(folder, 'package.json'),
    JSON.stringify({ name: '@baori/connector-crm', baori }),
  )
  assert.deepEqual(signingFindings(folder), [])
})
