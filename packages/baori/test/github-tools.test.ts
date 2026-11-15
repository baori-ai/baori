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

const NAME = '@baori/connector-github'
const folder = join(import.meta.dirname, '..', '..', 'connector-github')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')
const block = (JSON.parse(own('package.json')) as { baori: ConnectorMetadata }).baori
const signIn = `clientId: env('GITHUB_CLIENT_ID'), clientSecret: env('GITHUB_CLIENT_SECRET')`
const LISTED = `, repositories: ['octo-example/widgets', 'octo-example/gadgets']`

const project = (settings: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'triage', dependencies: { [NAME]: '*' } }),
  [`node_modules/${NAME}/package.json`]: own('package.json'),
  [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
  [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  'config/connections.ts': connectionsFile(
    `{ github: { driver: 'github', ${signIn}${settings} } }`,
  ),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

const tools = async (root: string): Promise<Map<string, ConnectorTool>> =>
  new Map(packageTools(await built(root), connectorPackages(root)))

void test('AC-17: a connection lists its repositories, and each tool takes only a listed pair or searches only them', () =>
  within(project(LISTED), async (root) => {
    const made = await tools(root)
    const input = made.get('github/get-issue')?.input as {
      properties: Record<string, { enum?: string[] }>
    }
    assert.deepEqual(input.properties.owner?.enum, ['octo-example'])
    assert.deepEqual(input.properties.repo?.enum, ['gadgets', 'widgets'])
    assert.deepEqual(made.get('github/add-comment')?.request?.allowed, {
      fields: ['owner', 'repo'],
      separator: '/',
      values: ['octo-example/gadgets', 'octo-example/widgets'],
    })
    const search = made.get('github/search-issues')?.request
    assert.deepEqual(search?.compose?.fixed, [
      'repo:octo-example/gadgets',
      'repo:octo-example/widgets',
    ])
    assert.equal(search.allowed, undefined)
  }))

void test('AC-17: a connection with no repositories, an empty list or a value that is not owner/repo stops the build', async () => {
  for (const [settings, words] of [
    ['', /needs repositories/u],
    [', repositories: []', /gives repositories no value/u],
    [", repositories: ['widgets']", /the value widgets, which is not one owner\/repo name/u],
  ] as const) {
    await within(project(settings), async (root) => {
      await assert.rejects(tools(root), words)
    })
  }
})

void test('AC-21 AC-26: the signing names github, its delivery id header and the repositories a delivery must name', () =>
  within(project(LISTED), async (root) => {
    const { github } = (await built(root)).connections
    assert.deepEqual(github?.signing, {
      scheme: 'github',
      secret: 'GITHUB_WEBHOOK_SECRET',
      deliveryId: { header: 'X-GitHub-Delivery' },
      listed: {
        field: 'repository.full_name',
        values: ['octo-example/gadgets', 'octo-example/widgets'],
      },
      events: github?.signing?.events,
    })
    assert.equal(github.signIn?.grantedScope, 'comma')
    assert.equal(github.signIn.revokeAuth, 'client-basic')
  }))

void test('AC-26: the connector rule accepts the github scheme the package names', () => {
  assert.deepEqual(signingFindings(folder), [])
})

void test('AC-17: the Go live proofs run the five tools exactly as the build makes them', () => {
  const proofs = join(folder, '..', '..', 'runtime', 'internal', 'connector', 'testdata')
  const held = JSON.parse(readFileSync(join(proofs, 'github-tools.json'), 'utf8')) as {
    tools: Record<string, ConnectorTool>
  }
  const repositories = ['octo-example/widgets', 'octo-example/gadgets']
  const made = toolsOfPackage('github', { name: NAME, folder, block }, { repositories })
  assert.deepEqual(held.tools, Object.fromEntries(made))
})
