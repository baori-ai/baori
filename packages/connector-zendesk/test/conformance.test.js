import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings, connectorSuite } from 'baori/connector'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const broken = join(folder, '..', 'baori', 'test', '__fixtures__', 'connector-packages')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const searchParameter = (name) =>
  operationOf('searchTickets').parameters.find((one) => one.name === name).schema

connectorSuite(folder)

void test('AC-1: the connector suite passes on @baori/connector-zendesk and fails on a broken package', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
  for (const name of ['write-unmarked', 'no-fake', 'host-undeclared']) {
    assert.notDeepEqual(await connectorFindings(join(broken, name)), [], name)
  }
})

void test('INV-1: only search-tickets uses read, and its query always starts with type:ticket', () => {
  const broad = Object.entries(connector.tools).filter(([, tool]) => tool.scopes.includes('read'))
  assert.deepEqual(
    broad.map(([name]) => name),
    ['search-tickets'],
  )
  const { compose } = connector.tools['search-tickets']
  assert.equal(compose.param, 'query')
  assert.equal(compose.first, 'type:ticket')
  assert.equal(
    operationOf('searchTickets').parameters.some((one) => one.name === 'query'),
    false,
  )
})

void test('AC-17: no search input accepts query syntax', () => {
  const text = new RegExp(searchParameter('text').pattern, 'u')
  for (const bad of ['type:user', 'a"b', 'a<b', 'a>b', '-open', 'a OR:b', "x'"]) {
    assert.equal(text.test(bad), false, bad)
  }
  assert.equal(text.test('damaged box'), true)
  const requester = new RegExp(searchParameter('requester').pattern, 'u')
  assert.equal(requester.test('a@example.com type:user'), false)
  assert.deepEqual(searchParameter('page'), { type: 'integer', minimum: 1, maximum: 10 })
  assert.equal(searchParameter('sort_order').const, 'desc')
})

void test('FR-12: add-comment is a closed body whose public flag defaults to an internal note', () => {
  const body = operationOf('addComment').requestBody.content['application/json'].schema
  assert.equal(body.additionalProperties, false)
  const comment = body.properties.ticket.properties.comment
  assert.equal(comment.additionalProperties, false)
  assert.equal(comment.properties.public.default, false)
})

void test('FR-13: update-status offers the six states and lets a connection choose, five by default', () => {
  const body = operationOf('updateStatus').requestBody.content['application/json'].schema
  assert.deepEqual(body.properties.ticket.properties.status.enum, [
    'new',
    'open',
    'pending',
    'hold',
    'solved',
    'closed',
  ])
  assert.deepEqual(connector.options.statuses.default, ['new', 'open', 'pending', 'hold', 'solved'])
})

void test('FR-14: each write says that Zendesk accepts no idempotency key', () => {
  for (const name of ['add-comment', 'update-status']) {
    assert.deepEqual(connector.tools[name].idempotency, { accepted: false })
  }
})
