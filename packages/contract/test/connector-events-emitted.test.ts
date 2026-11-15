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
const declared = (): Doc => read('connectors', 'connector-events.json')
const eventsOf = (block: Doc): Doc => (block.webhook as Doc).events as Doc
const withEvents = (events: Doc): Doc => {
  const block = declared()
  return {
    ...block,
    webhook: { ...(block.webhook as Doc), events: { ...eventsOf(block), ...events } },
  }
}
function passes(result: { ok: boolean; problems?: unknown }): void {
  assert.ok(result.ok, result.ok ? '' : explain(result.problems as Parameters<typeof explain>[0]))
}

void test('AC-55: a connector block declares the events it emits with their shapes, and one declaring none stays valid', () => {
  passes(checkConnector(declared()))
  passes(checkConnector(read('connectors', 'connector-account.json')))
  assert.deepEqual(Object.keys(eventsOf(declared()).emits as Doc), [
    'contact.creation',
    'contact.propertyChange',
  ])
})

void test('AC-55: an events block names where the type and the id are read and at least one event', () => {
  for (const events of [{ type: {} }, { id: {} }, { emits: {} }]) {
    assert.equal(checkConnector(withEvents(events)).ok, false, JSON.stringify(events))
  }
  assert.equal(checkConnector(withEvents({ occurredAt: { field: 'at', unit: 'week' } })).ok, false)
  const named = { 'Contact Created': { type: 'object', required: [], properties: {} } }
  assert.equal(checkConnector(withEvents({ emits: named })).ok, false)
})

void test('AC-56: a declared shape may not close the object, so a vendor field added later still passes', () => {
  const closed = {
    'contact.creation': {
      type: 'object',
      required: [],
      properties: {},
      additionalProperties: false,
    },
  }
  assert.equal(checkConnector(withEvents({ emits: closed })).ok, false)
})

void test('AC-57: several webhook routes share a source, a plain one beside routes subscribed with on', () => {
  const entries = read('entries', 'events.json')
  passes(checkEntries(entries))
  const routes = entries.routes as Doc[]
  assert.deepEqual(
    routes.map((route) => Object.keys((route.events as Doc | undefined)?.on ?? {})),
    [['contact.creation', 'contact.propertyChange'], ['contact.creation'], [], ['ticket.created']],
  )
  const bare = { ...routes[0], events: { ...(routes[0]?.events as Doc), on: {} } }
  assert.equal(checkEntries({ ...entries, routes: [bare] }).ok, false)
})

void test('AC-55: a connection carries the events its package declares beside its signing', () => {
  const connections = read('connections', 'connections.json')
  const all = connections.connections as Record<string, Doc>
  const signed = Object.entries(all).find(([, one]) => one.signing !== undefined)
  assert.ok(signed !== undefined)
  const [name, connection] = signed
  const signing = { ...(connection.signing as Doc), events: eventsOf(declared()) }
  passes(
    checkConnections({
      ...connections,
      connections: { ...all, [name]: { ...connection, signing } },
    }),
  )
})
