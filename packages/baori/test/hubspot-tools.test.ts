import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connections, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { signingFindings } from '../src/connector/checks-signing.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { packageTools, toolsOfPackage } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-hubspot'
const folder = join(import.meta.dirname, '..', '..', 'connector-hubspot')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')
const signIn = `clientId: env('HUBSPOT_CLIENT_ID'), clientSecret: env('HUBSPOT_CLIENT_SECRET')`

const project = (settings: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'leads', dependencies: { [NAME]: '*' } }),
  [`node_modules/${NAME}/package.json`]: own('package.json'),
  [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
  [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  'config/connections.ts': connectionsFile(
    `{ hubspot: { driver: 'hubspot', ${signIn}${settings} } }`,
  ),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

const SCOPES =
  'oauth crm.objects.contacts.read crm.objects.contacts.write crm.objects.deals.read crm.objects.deals.write'

const hubspotOf = async (root: string): Promise<Connections['connections'][string]> => {
  const { hubspot } = (await built(root)).connections
  assert.ok(hubspot)
  return hubspot
}

const compiled = async (root: string): Promise<Map<string, ConnectorTool>> =>
  new Map(packageTools(await built(root), connectorPackages(root)))

void test('AC-34: the nine tools compile to guard tools with hashes, scopes and access', () =>
  within(project(''), async (root) => {
    const tools = await compiled(root)
    assert.equal(tools.size, 9)
    const writes = ['create-contact', 'create-note', 'update-contact', 'update-deal']
    const shown = [...tools].map(([grant, tool]) => [
      grant,
      tool.access,
      tool.hash.startsWith('sha256:'),
    ])
    const access = (grant: string): string =>
      writes.includes(grant.slice('hubspot/'.length)) ? 'write' : 'read'
    assert.deepEqual(
      shown,
      [...tools.keys()].map((grant) => [grant, access(grant), true]),
    )
    assert.equal(
      [...tools.values()].filter((tool) => tool.request?.refused !== undefined).length,
      0,
    )
    const hubspot = await hubspotOf(root)
    assert.deepEqual(hubspot.hosts, ['api.hubapi.com'])
    assert.deepEqual(hubspot.signIn, {
      kind: 'person',
      authorize: 'https://app.hubspot.com/oauth/authorize',
      token: 'https://api.hubapi.com/oauth/2026-09/token',
      revoke: 'https://api.hubapi.com/oauth/2026-03/token/revoke',
      revokeMethod: 'POST',
      scopes: SCOPES.split(' '),
    })
  }))

void test('AC-34: create-note carries its association as a default the guard fills before the approval', () =>
  within(project(''), async (root) => {
    const note = (await compiled(root)).get('hubspot/create-note')
    const input = note?.input as {
      properties: { associations: { items: { properties: { types: { default: unknown } } } } }
    }
    assert.deepEqual(input.properties.associations.items.properties.types.default, [
      { associationCategory: 'HUBSPOT_DEFINED', associationTypeId: 202 },
    ])
  }))

void test('FR-31: the connection names its account, and its signing holds the portalId field and the id', () =>
  within(project(`, account: '12345678'`), async (root) => {
    const hubspot = await hubspotOf(root)
    assert.deepEqual(hubspot.signing, {
      scheme: 'hubspot-v3',
      secret: 'HUBSPOT_CLIENT_SECRET',
      deliveryId: { field: 'eventId' },
      account: { field: 'portalId', id: '12345678' },
      events: hubspot.signing?.events,
    })
    assert.equal(hubspot.settings.account, '12345678')
  }))

void test('FR-31: with no account the signing holds none, so the guard refuses every event', () =>
  within(project(''), async (root) => {
    assert.equal((await hubspotOf(root)).signing?.account, undefined)
  }))

void test('AC-35: the connector rule accepts the hubspot-v3 scheme the package names', () => {
  assert.deepEqual(signingFindings(folder), [])
})

void test('AC-9: the Go live proofs run the nine tools exactly as the build makes them', () => {
  const proofs = join(folder, '..', '..', 'runtime', 'internal', 'connector', 'testdata')
  const held = JSON.parse(readFileSync(join(proofs, 'hubspot-tools.json'), 'utf8')) as {
    tools: Record<string, ConnectorTool>
  }
  const block = (JSON.parse(own('package.json')) as { baori: ConnectorMetadata }).baori
  const built = toolsOfPackage('hubspot', { name: NAME, folder, block })
  assert.deepEqual(held.tools, Object.fromEntries(built))
})
