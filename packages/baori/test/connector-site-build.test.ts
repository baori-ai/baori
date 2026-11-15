import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { packageTools } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'

const DESK = '@baori/connector-helpdesk'
const example = join(import.meta.dirname, '..', '..', 'contract', 'examples', 'connectors')
const block = JSON.parse(readFileSync(join(example, 'connector-site.json'), 'utf8')) as object

const text = { type: 'string' }
const answer = { 200: { description: 'ok', content: { 'application/json': { schema: {} } } } }
const spec = {
  openapi: '3.1.0',
  info: { title: 'desk', version: '2' },
  servers: [{ url: 'https://{site}/api/v2' }],
  paths: {
    '/search': {
      get: {
        operationId: 'search',
        parameters: ['status', 'text'].map((name) => ({ name, in: 'query', schema: text })),
        responses: answer,
      },
    },
    '/tickets/{ticket_id}': {
      put: {
        operationId: 'setStatus',
        parameters: [{ name: 'ticket_id', in: 'path', required: true, schema: text }],
        requestBody: {
          content: {
            'application/json': {
              schema: {
                type: 'object',
                properties: {
                  status: { type: 'string', enum: ['new', 'open', 'solved', 'closed'] },
                },
              },
            },
          },
        },
        responses: answer,
      },
    },
  },
}

const fields = `clientId: env('DESK_ID'), clientSecret: env('DESK_SECRET')`

const project = (settings: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'shop', dependencies: { [DESK]: '*' } }),
  [`node_modules/${DESK}/package.json`]: JSON.stringify({ name: DESK, baori: block }),
  [`node_modules/${DESK}/openapi.json`]: JSON.stringify(spec),
  'config/connections.ts': connectionsFile(
    `{ desk: { driver: 'helpdesk', ${fields}${settings === '' ? '' : `, ${settings}`} } }`,
  ),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

const statusEnum = async (root: string): Promise<unknown> => {
  const tools = packageTools(await built(root), connectorPackages(root))
  const tool = tools.find(([grant]) => grant === 'desk/set-status')?.[1]
  const input = tool?.input as { properties: { status: { enum: unknown } } }
  return input.properties.status.enum
}

void test('AC-4: the compiled server and sign-in addresses are plain https on the one site host', () =>
  within(project(`site: 'acme-shop.helpdesk.example'`), async (root) => {
    const desk = (await built(root)).connections.desk
    assert.ok(desk)
    const at = 'https://acme-shop.helpdesk.example'
    assert.equal(desk.server, `${at}/api/v2`)
    assert.deepEqual(desk.hosts, ['acme-shop.helpdesk.example'])
    assert.equal(desk.signIn?.authorize, `${at}/oauth/authorizations/new`)
    assert.equal(desk.signIn.token, `${at}/oauth/tokens`)
    assert.equal(desk.signIn.revoke, `${at}/api/v2/oauth/tokens/current`)
    assert.equal(desk.signIn.revokeMethod, 'DELETE')
    assert.equal(desk.signIn.tokenScope, true)
    assert.equal(desk.signIn.rotatesRefresh, true)
    assert.equal(JSON.stringify(desk).includes('{site}'), false)
  }))

void test('AC-4: the tools of a {site} package are called live, not refused, and compose their query', () =>
  within(project(`site: 'acme-shop.helpdesk.example'`), async (root) => {
    const tools = packageTools(await built(root), connectorPackages(root))
    const search = tools.find(([grant]) => grant === 'desk/search')?.[1]
    assert.equal(search?.request?.refused, undefined)
    assert.deepEqual(search?.request?.compose, {
      param: 'query',
      first: 'type:ticket',
      terms: { status: 'status:', text: '' },
    })
  }))

void test('AC-5: a site with a dot in its name, a slash, an at sign, a port or another ending is refused', async () => {
  for (const site of [
    'acme.shop.helpdesk.example',
    'acme/x.helpdesk.example',
    'a@b.helpdesk.example',
    'acme.helpdesk.example:8443',
    'acme.evil.example',
    '.helpdesk.example',
    '-acme.helpdesk.example',
  ]) {
    const message = await within(project(`site: '${site}'`), (root) =>
      refuses(runConfig(root), 'connection-bad-setting'),
    )
    assert.match(message, /Connection desk .*needs site/u, site)
  }
})

void test('AC-23: with no statuses setting the status enum is the default list', () =>
  within(project(`site: 'acme.helpdesk.example'`), async (root) => {
    assert.deepEqual(await statusEnum(root), ['new', 'open', 'solved'])
  }))

void test('AC-23: a statuses setting narrows the status enum to exactly those values', () =>
  within(project(`site: 'acme.helpdesk.example', statuses: ['open', 'closed']`), async (root) => {
    assert.deepEqual(await statusEnum(root), ['open', 'closed'])
    const desk = (await built(root)).connections.desk
    assert.deepEqual(desk?.settings.statuses, ['open', 'closed'])
  }))

void test('AC-24: an empty statuses list or a value outside the far side states fails the build', async () => {
  for (const [given, named] of [
    ['[]', /Connection desk .*gives statuses no value/u],
    [`['open', 'archived']`, /Connection desk .*statuses the value archived/u],
    [`'open'`, /Connection desk .*gives statuses no value/u],
  ] as const) {
    await within(project(`site: 'acme.helpdesk.example', statuses: ${given}`), async (root) => {
      const connections = await built(root)
      assert.throws(() => packageTools(connections, connectorPackages(root)), named)
    })
  }
})

void test('FR-13: a statuses setting read through env() is refused, since it is a plain setting', async () => {
  const files = project(`site: 'acme.helpdesk.example', statuses: env('DESK_STATUSES')`)
  await within(files, async (root) => {
    const connections = await built(root)
    const named = /Connection desk .*reads statuses through env\(\)/u
    assert.throws(() => packageTools(connections, connectorPackages(root)), named)
  })
})
