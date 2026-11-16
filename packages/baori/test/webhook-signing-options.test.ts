import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkConnections } from '@baori/contract'

import { withPackageSigning } from '../src/webhooks/signing.js'

const options = {
  signatureHeader: 'X-Hub-Signature',
  encoding: 'hex',
  algorithm: 'sha1',
  prefix: 'sha1=',
  timestamp: false,
} as const

const signedWith = (webhook: Record<string, unknown>): unknown =>
  withPackageSigning(
    { format: 1, connections: { desk: { driver: 'desk', settings: {}, env: [] } } },
    [],
    [{ name: '@baori/connector-desk', folder: '.', block: { driver: 'desk', webhook } } as never],
  ).connections

void test('AC-21: a package naming the hmac-sha256 options gives its connection the same options', () => {
  const connections = signedWith({
    signing: 'hmac-sha256',
    secret: 'DESK_SECRET',
    deliveryId: { field: 'id' },
    ...options,
  }) as { connections: { desk: { signing: unknown } } }
  assert.deepEqual(connections.connections.desk.signing, {
    scheme: 'hmac-sha256',
    secret: 'DESK_SECRET',
    deliveryId: { field: 'id' },
    ...options,
  })
  assert.ok(checkConnections(connections).ok)
})

void test('AC-21: a package naming no option keeps the sha256 default, with nothing added', () => {
  const connections = signedWith({ signing: 'github', secret: 'DESK_SECRET' }) as {
    connections: { desk: { signing: Record<string, unknown> } }
  }
  const { signing } = connections.connections.desk
  for (const name of Object.keys(options)) assert.equal(name in signing, false, name)
})
