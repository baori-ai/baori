import assert from 'node:assert/strict'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import type { ConnectionEvents, Connections, Entries, Route } from '@baori/contract'

import { BuildError, entry, type CatalogCode } from '../src/index.js'
import { routeOf } from '../src/compile/entries/compile-entries.js'
import { crossCheck } from '../src/compile/entries/cross-check.js'
import { connectorFindings, rules } from '../src/connector/index.js'
import { takeRecorded } from '../src/entries/recorder.js'
import { loadProject, type Project } from '../src/project/load-project.js'
import { withPackageSigning } from '../src/webhooks/signing.js'
import { rootOf } from './__fixtures__/compile.js'
import { Base } from './__fixtures__/shop/base.js'

afterEach(() => {
  takeRecorded()
})

const shape = (field: string): ConnectionEvents['emits'][string] => ({
  type: 'object',
  required: [field],
  properties: { [field]: { type: 'integer' } },
})

const events: ConnectionEvents = {
  type: { field: 'subscriptionType' },
  id: { field: 'eventId' },
  occurredAt: { field: 'occurredAt', unit: 'ms' },
  emits: { 'contact.creation': shape('objectId'), 'deal.creation': shape('objectId') },
}

const block = {
  driver: 'crm',
  webhook: {
    signing: 'hubspot-v3',
    secret: 'CRM_SECRET',
    deliveryId: { field: 'eventId' },
    events,
  },
}

const signedCrm = (): Connections =>
  withPackageSigning(
    { format: 1, connections: { crm: { driver: 'crm', settings: {}, env: [] } } },
    [],
    [{ name: '@baori/connector-crm', folder: '.', block } as never],
  ).connections

const project = async (): Promise<Project> => {
  const loaded = await loadProject(rootOf('entries-shop'))
  const changed: Project = {
    ...loaded,
    connections: signedCrm(),
    manifest: (agent: string) => ({
      ...loaded.manifest(agent),
      entry: [...(loaded.manifest(agent).entry ?? []), 'webhook:crm'],
    }),
  }
  return changed
}

const hook = { kind: 'webhook', source: 'crm', file: 'entries/a.ts', cls: 'Alpha', open: false }

const routed = async (agent: string, on?: readonly string[]): Promise<Route> =>
  routeOf(await project(), {
    ...hook,
    agent,
    signedWith: 'crm',
    ...(on === undefined ? {} : { on }),
  })

const refusedWith = async (code: CatalogCode, body: () => unknown): Promise<void> => {
  await assert.rejects(
    async () => {
      await body()
    },
    (error: unknown) => error instanceof BuildError && error.code === code,
  )
}

const checked = async (routes: Route[]): Promise<void> => {
  const entries: Entries = { entries: 1, routes }
  crossCheck(await project(), entries, new Map())
}

void test('AC-45: entry.webhook(source, Agent).signedWith(conn).on(...) records the events it subscribes to', () => {
  entry.webhook('crm', Base).signedWith('crm').on('contact.creation').on('deal.creation')
  const [route] = takeRecorded()
  assert.deepEqual(route?.on, ['contact.creation', 'deal.creation'])
})

void test('AC-55: a package connection carries the events its package declares, and its route copies only the subscribed shapes', async () => {
  assert.deepEqual(signedCrm().connections.crm?.signing?.events, events)
  const route = await routed('alpha', ['contact.creation'])
  assert.deepEqual(route.events, {
    type: { field: 'subscriptionType' },
    id: { field: 'eventId' },
    occurredAt: { field: 'occurredAt', unit: 'ms' },
    on: { 'contact.creation': shape('objectId') },
  })
  assert.equal('events' in (route.signing ?? {}), false)
  assert.equal((await routed('alpha')).events, undefined)
})

void test('AC-45: the build stops on an event the package does not declare, on .on with no event, and on an event named twice', async () => {
  await refusedWith('entry-undeclared-event', () => routed('alpha', ['contact.deletion']))
  await refusedWith('entry-undeclared-event', () => routed('alpha', []))
  await refusedWith('entry-event-twice', () =>
    routed('alpha', ['contact.creation', 'contact.creation']),
  )
})

void test('AC-57: a plain route and .on routes share a source, and the same event to one agent twice stops the build', async () => {
  const plain = await routed('alpha')
  const one = await routed('alpha', ['contact.creation'])
  const other = await routed('beta', ['contact.creation'])
  await checked([plain, one, other])
  const again = { ...(await routed('alpha', ['contact.creation'])), file: 'entries/b.ts' }
  await refusedWith('entry-event-twice', () => checked([one, again]))
  await refusedWith('entry-duplicate-source', () => checked([plain, { ...plain, agent: 'beta' }]))
  const elsewhere = { ...other, auth: { kind: 'signature', connection: 'other' } } as Route
  await refusedWith('entry-duplicate-source', () => checked([one, elsewhere]))
})

const fixtures = join(import.meta.dirname, '__fixtures__/connector-packages')

void test('AC-55: the connector suite checks each declared event against the sample its fake gives', async () => {
  assert.deepEqual(await connectorFindings(join(fixtures, 'event-sampled')), [])
  const findings = await connectorFindings(join(fixtures, 'event-misfit'))
  assert.deepEqual(
    findings.map((one) => one.rule),
    [rules.events, rules.events],
  )
  assert.match(findings[0]?.sentence ?? '', /note\.created does not fit its shape/u)
  assert.match(findings[1]?.sentence ?? '', /no sample of the event note\.deleted/u)
})
