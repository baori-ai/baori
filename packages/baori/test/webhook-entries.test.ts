import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import type { Connections, Entries, Route } from '@baori/contract'

import { BuildError, entry, type CatalogCode } from '../src/index.js'
import { waysTable } from '../src/cli/entries/table.js'
import { routeOf } from '../src/compile/entries/compile-entries.js'
import { crossCheck } from '../src/compile/entries/cross-check.js'
import { compileConnections } from '../src/connections/compile-connections.js'
import { env, openConfig } from '../src/connections/env.js'
import { connectionHealth } from '../src/connections/health.js'
import { accessOf } from '../src/entries/group.js'
import { takeRecorded } from '../src/entries/recorder.js'
import { loadProject, type Project } from '../src/project/load-project.js'
import { signedConnections } from '../src/webhooks/signing.js'
import { rootOf } from './__fixtures__/compile.js'
import { Base } from './__fixtures__/shop/base.js'

afterEach(() => {
  takeRecorded()
})

const refusedWith = (code: CatalogCode, body: () => unknown): void => {
  assert.throws(body, (error: unknown) => error instanceof BuildError && error.code === code)
}

const zendesk = (spec: Record<string, unknown>): Connections =>
  compileConnections([
    {
      file: 'config/connections.ts',
      connection: 'zendesk',
      spec: { driver: 'webhook', ...spec },
    },
  ])

openConfig()

const signed = zendesk({ secret: env('ZENDESK_WEBHOOK_SECRET') })

const withConnections = async (connections: Connections): Promise<Project> => ({
  ...(await loadProject(rootOf('entries-shop'))),
  connections,
})

const found = {
  kind: 'webhook',
  source: 'zendesk',
  agent: 'alpha',
  file: 'entries/a.ts',
  cls: 'Alpha',
}

void test('FR-1: entry.webhook records its source and the connection it is signed with', () => {
  entry.webhook('zendesk', Base).signedWith('zendesk').repeatWindow('12 hours')
  const [route] = takeRecorded()
  assert.equal(route?.kind, 'webhook')
  assert.equal(route.source, 'zendesk')
  assert.equal(route.signedWith, 'zendesk')
  assert.equal(route.repeatWindow, '12 hours')
  refusedWith('entry-bad-way', () => entry.webhook('Zen Desk', Base))
})

void test('FR-8, AC-19: the webhook driver compiles names only: the key of its secret and the Zendesk headers', () => {
  const connection = signed.connections.zendesk
  assert.deepEqual(connection?.signing, {
    scheme: 'hmac-sha256',
    secret: 'ZENDESK_WEBHOOK_SECRET',
    deliveryId: { header: 'X-Zendesk-Webhook-Invocation-Id' },
    signatureHeader: 'X-Zendesk-Webhook-Signature',
    timestampHeader: 'X-Zendesk-Webhook-Signature-Timestamp',
    encoding: 'base64',
  })
  assert.deepEqual(connection.env, [
    { setting: 'secret', key: 'ZENDESK_WEBHOOK_SECRET', fallback: false },
  ])
  const named = zendesk({
    secret: env('HOOKS_SECRET'),
    encoding: 'hex',
    deliveryHeader: 'X-Hook-Id',
  })
  assert.equal(named.connections.zendesk?.signing?.encoding, 'hex')
  assert.deepEqual(named.connections.zendesk.signing.deliveryId, { header: 'X-Hook-Id' })
})

void test('FR-8: a plain secret, no secret or an unknown encoding on the webhook driver stops the build', () => {
  refusedWith('connection-bad-setting', () => zendesk({ secret: 'fake-plain-secret' }))
  refusedWith('connection-bad-setting', () => zendesk({}))
  refusedWith('connection-bad-setting', () =>
    zendesk({ secret: env('ZENDESK_WEBHOOK_SECRET'), encoding: 'utf8' }),
  )
})

void test('FR-3: a signed webhook compiles to /webhooks/<source> with signature auth and the signing of its connection', async () => {
  const project = await withConnections(signed)
  const route = routeOf(project, {
    ...found,
    open: false,
    signedWith: 'zendesk',
    repeatWindow: '1 day',
  })
  assert.equal(route.address, '/webhooks/zendesk')
  assert.equal(route.source, 'zendesk')
  assert.deepEqual(route.auth, { kind: 'signature', connection: 'zendesk' })
  assert.equal(route.signing?.secret, 'ZENDESK_WEBHOOK_SECRET')
  assert.equal(route.signing.tolerance, 300)
  assert.equal(route.repeatWindow, 86_400)
  assert.equal(route.public, false)
})

void test('AC-23: a webhook signed by a connection whose driver does not sign stops the build', async () => {
  const fakes: Connections = {
    format: 1,
    connections: { zendesk: { driver: 'fakes', settings: {}, env: [] } },
  }
  const project = await withConnections(fakes)
  assert.throws(
    () => routeOf(project, { ...found, open: false, signedWith: 'zendesk' }),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'entry-webhook-connection' &&
      error.message.includes('whose driver fakes does not sign'),
  )
})

void test('AC-23: a webhook kind missing from the manifest stops the build, and a routed one no longer warns', async () => {
  const project = await withConnections(signed)
  const route = routeOf(project, { ...found, open: false, signedWith: 'zendesk' })
  const entries: Entries = { entries: 1, routes: [route] }
  assert.throws(
    () => crossCheck(project, entries, new Map()),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'entry-undeclared-kind' &&
      error.message.includes('does not list webhook:zendesk under entry'),
  )
  const declared = {
    ...project,
    manifest: (agent: string) => {
      const manifest = project.manifest(agent)
      const added = agent === 'alpha' ? ['webhook:zendesk'] : []
      return { ...manifest, entry: [...(manifest.entry ?? []), ...added] }
    },
  } as Project
  const warnings = crossCheck(declared, { entries: 1, routes: [route] }, new Map())
  assert.equal(
    warnings.some((one) => one.message.includes('webhook')),
    false,
  )
})

void test('AC-25, FR-26: a group burst joins the rate limit, and no burst compiles to no burst field', () => {
  entry.group({ rateLimit: '60/min', burst: 120 }, () => {
    entry.http('/a', Base)
  })
  entry.group({ rateLimit: '60/min' }, () => {
    entry.http('/b', Base)
  })
  const [withBurst, without] = takeRecorded().map((route) => accessOf(route, 'the route'))
  assert.deepEqual(withBurst?.rateLimit, { count: 60, per: 'min', burst: 120 })
  assert.deepEqual(without?.rateLimit, { count: 60, per: 'min' })
  for (const burst of [59, 60.5]) {
    assert.throws(
      () => entry.group({ rateLimit: '60/min', burst }, () => undefined),
      (error: unknown) => error instanceof BuildError && error.code === 'entry-bad-burst',
    )
  }
  refusedWith('entry-bad-burst', () => entry.group({ burst: 10 }, () => undefined))
})

void test('FR-2: a group gives a webhook only its rate limit, never its prefix or by', async () => {
  entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '10/min' }, () => {
    entry.webhook('zendesk', Base).signedWith('zendesk')
  })
  const [recorded] = takeRecorded()
  const project = await withConnections(signed)
  const route = routeOf(project, {
    ...found,
    ...recorded,
    open: recorded?.open ?? false,
    agent: 'alpha',
    file: 'entries/a.ts',
    cls: 'Alpha',
  })
  assert.equal(route.address, '/webhooks/zendesk')
  assert.equal(route.group, undefined)
  assert.deepEqual(route.auth, { kind: 'signature', connection: 'zendesk' })
  assert.deepEqual(route.rateLimit, { count: 10, per: 'min' })
})

const hook: Route = {
  kind: 'webhook',
  source: 'zendesk',
  address: '/webhooks/zendesk',
  agent: 'refund',
  file: 'entries/agents.ts',
  auth: { kind: 'signature', connection: 'zendesk' },
  public: false,
  rateLimit: { count: 60, per: 'min', burst: 120 },
}

void test('AC-26: the ways table says signed by <connection> and shows a burst beside count/per', () => {
  const [, row] = waysTable({ entries: 1, routes: [hook] })
  assert.match(
    row ?? '',
    /webhook +\/webhooks\/zendesk +refund +- +signed by zendesk +60\/min burst 120/,
  )
})

void test('AC-22: doctor holds a signed connection grey and not ready until its signing secret is set', () => {
  const stripe: Connections = {
    format: 1,
    connections: {
      payments: {
        driver: 'fakes',
        settings: {},
        env: [],
        signing: { scheme: 'stripe', secret: 'STRIPE_WEBHOOK_SECRET', deliveryId: { field: 'id' } },
      },
    },
  }
  const signedBy = signedConnections({
    entries: 1,
    routes: [{ ...hook, auth: { kind: 'signature', connection: 'payments' } }],
  })
  const [unset] = connectionHealth(stripe, {
    granted: new Set(),
    present: new Set(),
    signed: signedBy,
  })
  assert.equal(unset?.state, 'grey')
  assert.equal(unset.granted, true)
  assert.deepEqual(unset.missing, ['STRIPE_WEBHOOK_SECRET not set'])
  const [set] = connectionHealth(stripe, {
    granted: new Set(),
    present: new Set(['STRIPE_WEBHOOK_SECRET']),
    signed: signedBy,
  })
  assert.equal(set?.state, 'green')
  const [unused] = connectionHealth(stripe, { granted: new Set(), present: new Set() })
  assert.equal(unused?.state, 'green')
  assert.deepEqual([...signedConnections(undefined)], [])
})
