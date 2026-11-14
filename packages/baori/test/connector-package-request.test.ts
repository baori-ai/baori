import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Connections, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { withPackageHosts, type ConnectorPackage } from '../src/connectors/package/registry.js'
import { packageRequest } from '../src/connectors/package/package-request.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const packages = join(dirname(fileURLToPath(import.meta.url)), '..', '..')
const packageOf = (driver: string): ConnectorPackage => {
  const folder = join(packages, `connector-${driver}`)
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
    baori: ConnectorMetadata
  }
  return { name: `@baori/connector-${driver}`, folder, block: manifest.baori }
}
const toolOf = (driver: string, name: string): ConnectorTool => {
  const found = toolsOfPackage(driver, packageOf(driver)).find(
    ([grant]) => grant === `${driver}/${name}`,
  )
  assert.ok(found !== undefined, `${driver}/${name} is built`)
  return found[1]
}

const requestIn = (driver: string, name: string): NonNullable<ConnectorTool['request']> => {
  const { request } = toolOf(driver, name)
  assert.ok(request !== undefined, `${driver}/${name} has a request block`)
  return request
}

void test('AC-41: Stripe create-refund is sent form encoded with the operation id as Idempotency-Key', () => {
  const request = requestIn('stripe', 'create-refund')
  assert.equal(request.encoding, 'form')
  assert.deepEqual(request.idempotency, { header: 'Idempotency-Key' })
  assert.equal(request.failed, undefined)
})

void test('AC-41: Slack post-message accepts no idempotency key and fails when ok is false', () => {
  const request = requestIn('slack', 'post-message')
  assert.equal(request.encoding, 'json')
  assert.equal(request.idempotency, undefined)
  assert.deepEqual(request.failed, { field: 'ok', equals: false, reason: 'error' })
})

void test('AC-41: a read with no mechanism leaves idempotency and failed empty', () => {
  const request = requestIn('stripe', 'retrieve-customer')
  assert.equal(request.idempotency, undefined)
  assert.equal(request.failed, undefined)
  assert.ok(request.refused === undefined)
})

void test('AC-41: an idempotency field is placed when the write declares one', () => {
  const block = { encoding: 'json' } as ConnectorMetadata
  const declared = {
    operation: 'x',
    access: 'write',
    idempotency: { accepted: true, field: 'client_msg_id' },
  } as ConnectorMetadata['tools'][string]
  assert.deepEqual(packageRequest({ body: 'flat', encoding: 'json' }, block, declared), {
    body: 'flat',
    encoding: 'json',
    idempotency: { field: 'client_msg_id' },
  })
  assert.deepEqual(packageRequest({ refused: 'why' }, block, declared), { refused: 'why' })
  assert.deepEqual(
    packageRequest(undefined, block, { ...declared, idempotency: { accepted: true } }),
    {
      encoding: 'json',
    },
  )
})

void test('AC-42: a Stripe connection carries its pinned Stripe-Version and its server', () => {
  const connections: Connections = {
    format: 1,
    connections: { stripe: { driver: 'stripe', settings: {}, env: [] } },
  }
  const { headers, server } = {
    ...withPackageHosts(connections, [packageOf('stripe')]).connections.stripe,
  }
  assert.deepEqual(headers, { 'Stripe-Version': '2024-06-20' })
  assert.equal(server, 'https://api.stripe.com')
})
