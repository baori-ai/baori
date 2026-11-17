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
const webhook = (): Doc => declared().webhook as Doc
const events = (): Doc => webhook().events as Doc
const shape = (): Doc => (events().emits as Doc)['contact.creation'] as Doc
const named = (names: readonly string[]): Doc =>
  Object.fromEntries(names.map((name) => [name, shape()]))
const emitting = (names: readonly string[]): Doc => ({
  ...declared(),
  webhook: { ...webhook(), events: { ...events(), emits: named(names) } },
})
const BAD = ['Contact Create', '1Contact', 'Contact-Create', '.ContactCreate', 'Contact.', '_x']
function passes(result: { ok: boolean; problems?: unknown }): void {
  assert.ok(result.ok, result.ok ? '' : explain(result.problems as Parameters<typeof explain>[0]))
}

void test('AC-61: an emitted event name may start with a capital letter, as a vendor writes it', () => {
  passes(checkConnector(emitting(['ContactCreate', 'OpportunityStageUpdate', 'contact.creation'])))
  passes(checkConnector(emitting(['Ticket.Created', 'ticket.created'])))
  for (const bad of BAD) {
    assert.equal(checkConnector(emitting([bad])).ok, false, bad)
  }
})

void test('AC-61: a connection and a route take a capitalised event name and refuse a bad one', () => {
  const connections = read('connections', 'connections.json')
  const all = connections.connections as Record<string, Doc>
  const [name, connection] = Object.entries(all).find(([, one]) => one.signing !== undefined) ?? []
  assert.ok(name !== undefined && connection !== undefined)
  const withNames = (names: readonly string[]): Doc => {
    const signing = { ...(connection.signing as Doc), events: { ...events(), emits: named(names) } }
    return { ...connections, connections: { ...all, [name]: { ...connection, signing } } }
  }
  passes(checkConnections(withNames(['ContactCreate', 'NoteCreate'])))
  assert.equal(checkConnections(withNames(['Contact Create'])).ok, false)
  const entries = read('entries', 'events.json')
  const [first] = entries.routes as Doc[]
  const on = (names: readonly string[]): Doc => ({
    ...entries,
    routes: [{ ...first, events: { ...(first?.events as Doc), on: named(names) } }],
  })
  passes(checkEntries(on(['ContactCreate', 'OpportunityStatusUpdate'])))
  for (const bad of BAD) {
    assert.equal(checkEntries(on([bad])).ok, false, bad)
  }
})

void test('AC-61: an event name may hold a colon between segments, as Jira writes jira:issue_created', () => {
  passes(checkConnector(emitting(['jira:issue_created', 'jira:issue_updated', 'comment_created'])))
  for (const bad of [':issue_created', 'jira:', 'jira::issue', 'jira:1issue', 'jira: issue']) {
    assert.equal(checkConnector(emitting([bad])).ok, false, bad)
  }
  const entries = read('entries', 'events.json')
  const [first] = entries.routes as Doc[]
  const on = { ...(first?.events as Doc), on: named(['jira:issue_created']) }
  passes(checkEntries({ ...entries, routes: [{ ...first, events: on }] }))
})

void test('AC-61: an event name may hold a slash between segments, as Shopify writes orders/create', () => {
  passes(checkConnector(emitting(['orders/create', 'orders/updated', 'customers/create'])))
  for (const bad of ['/orders', 'orders/', 'orders//create', 'orders/1create', 'orders/ create']) {
    assert.equal(checkConnector(emitting([bad])).ok, false, bad)
  }
  const entries = read('entries', 'events.json')
  const [first] = entries.routes as Doc[]
  const on = { ...(first?.events as Doc), on: named(['orders/create']) }
  passes(checkEntries({ ...entries, routes: [{ ...first, events: on }] }))
})
