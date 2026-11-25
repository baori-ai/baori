import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { test } from 'node:test'

import { events } from '../events.js'
import { connector } from '../index.js'

const read = (name) => readFileSync(resolve(import.meta.dirname, '..', name), 'utf8')
const pinned = JSON.parse(read('pinned.json'))
const readme = read('README.md')
const { mcp, webhook } = connector
const between = (start, end) => readme.slice(readme.indexOf(start), readme.indexOf(end))

void test('AC-41: six Linear tools on the Linear server, each read or write within its scopes', () => {
  assert.deepEqual(connector.hosts, ['mcp.linear.app'])
  assert.equal(mcp.url, 'https://mcp.linear.app/mcp')
  assert.deepEqual(connector.signIn, { kind: 'key' })
  const access = Object.fromEntries(
    pinned.tools.map(({ tool }) => [tool, mcp.read.includes(tool) ? 'read' : 'write']),
  )
  assert.deepEqual(access, {
    'create-comment': 'write',
    'create-issue': 'write',
    'get-issue': 'read',
    'list-issues': 'read',
    'list-teams': 'read',
    'update-issue': 'write',
  })
  const used = new Set()
  for (const [tool, { scopes }] of Object.entries(mcp.tools)) {
    assert.equal(scopes.length, 1, tool)
    assert.ok(connector.scopes.includes(scopes[0]), tool)
    assert.equal(scopes[0] !== 'read', access[tool] === 'write', tool)
    used.add(scopes[0])
  }
  assert.deepEqual([...used].sort(), [...connector.scopes].sort())
  assert.ok(!connector.scopes.includes('write') && !connector.scopes.includes('admin'))
})

void test('AC-41: the Linear status change takes only the issue and its new state', () => {
  const update = pinned.tools.find(({ tool }) => tool === 'update-issue')
  assert.deepEqual(Object.keys(update.input.properties).sort(), ['id', 'state'])
  assert.equal(update.input.additionalProperties, false)
  for (const { input } of pinned.tools) assert.equal(input.additionalProperties, false)
})

void test('AC-21: the Linear webhook is the bare hex HMAC of the body with Linear-Delivery as delivery id', () => {
  const { events: declared, ...signing } = webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'LINEAR_WEBHOOK_SECRET',
    deliveryId: { header: 'Linear-Delivery' },
    signatureHeader: 'Linear-Signature',
    encoding: 'hex',
    algorithm: 'sha256',
    timestamp: false,
    registration: {
      checked: '2026-11-17',
      source: 'https://linear.app/developers/webhooks',
      manual:
        'Create a Linear webhook with this URL for the resource types of the events below, as a workspace admin.',
    },
  })
  assert.deepEqual(declared.occurredAt, { field: 'createdAt', unit: 'iso' })
  assert.deepEqual(declared.type, { field: 'type' })
  assert.deepEqual(declared.id, { header: 'Linear-Delivery' })
  assert.ok(connector.env.includes(signing.secret))
})

void test('AC-20: each Linear event has a sample that holds what its shape requires', () => {
  const { emits } = webhook.events
  assert.deepEqual(Object.keys(emits).sort(), ['Comment', 'Issue'])
  assert.deepEqual(Object.keys(events).sort(), Object.keys(emits).sort())
  for (const [name, sample] of Object.entries(events)) {
    assert.equal(sample.type, name)
    assert.ok(Number.isInteger(sample.webhookTimestamp), name)
    assert.ok(!Number.isNaN(Date.parse(sample.createdAt)), name)
    for (const field of emits[name].required) assert.ok(field in sample, `${name} ${field}`)
    for (const field of emits[name].properties.data.required) {
      assert.ok(field in sample.data, `${name} data ${field}`)
    }
  }
})

void test('AC-43: each Linear vendor fact names a Linear page or says it was not found', () => {
  const facts = between('## Vendor facts and sources', '## Smoke test')
  assert.match(facts, /checked on 17 November 2026/u)
  const lines = facts.split('\n').filter((line) => line.startsWith('- '))
  assert.ok(lines.length >= 5)
  for (const line of lines) {
    assert.match(line, /https:\/\/linear\.app\/(docs|developers)\/|not found on the pages read/u)
  }
  assert.match(readme, /## Path\n\nLinear runs an official remote MCP server/u)
})

void test('AC-24: no Linear key or secret appears in the pin, the answers or the package data', () => {
  const data = ['pinned.json', 'answers.json', 'package.json', 'events.js'].map(read).join('')
  assert.doesNotMatch(
    data,
    /Bearer\s+\S{8,}|Basic\s+\S{8,}|"authorization"|lin_api_|lin_oauth_|lin_wh_/iu,
  )
})

void test('the Linear package is public with provenance, runs nothing on install and ships its data files', () => {
  const manifest = JSON.parse(read('package.json'))
  assert.notEqual(manifest.private, true)
  assert.deepEqual(manifest.publishConfig, { access: 'public', provenance: true })
  assert.equal(manifest.repository.directory, `packages/${manifest.name.split('/').pop()}`)
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  for (const file of ['pinned.json', 'answers.json', 'events.js', 'README.md']) {
    assert.ok(manifest.files.includes(file), file)
  }
})
