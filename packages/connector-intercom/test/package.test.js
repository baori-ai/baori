import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { events } from '../events.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const read = (file) => readFileSync(join(folder, file), 'utf8')
const pin = JSON.parse(read('pinned.json'))
const answers = JSON.parse(read('answers.json'))
const readme = read('README.md')
const server = JSON.parse(read('test/server-tools.json'))
const { mcp } = connector

void test('AC-41: four tools, each read or write, each within the package scopes', () => {
  assert.deepEqual(connector.hosts, ['mcp.intercom.com'])
  assert.equal(mcp.url, 'https://mcp.intercom.com/mcp')
  assert.deepEqual(connector.signIn, { kind: 'key' })
  const marked = pin.tools.map(({ tool }) => [tool, mcp.read.includes(tool) ? 'read' : 'write'])
  assert.deepEqual(marked, [
    ['add-internal-note', 'write'],
    ['get-contact', 'read'],
    ['get-conversation', 'read'],
    ['search-conversations', 'read'],
  ])
  for (const [tool, { scopes }] of Object.entries(mcp.tools)) {
    assert.ok(scopes.length > 0, tool)
    assert.ok(
      scopes.every((scope) => connector.scopes.includes(scope)),
      tool,
    )
  }
  assert.deepEqual(mcp.tools['add-internal-note'].scopes, ['read_admins', 'write_conversations'])
  for (const tool of mcp.read) {
    assert.ok(!mcp.tools[tool].scopes.join(' ').includes('write'), tool)
  }
})

void test('AC-49: the pin is a subset of the server list as recorded, and the README names every excluded tool and why', () => {
  const listed = new Map(server.tools.map(({ name, hash }) => [name, hash]))
  for (const { name, hash } of pin.tools) assert.equal(listed.get(name), hash, name)
  const pinned = pin.tools.map(({ name }) => name)
  const excluded = [...listed.keys()].filter((name) => !pinned.includes(name))
  assert.equal(excluded.length, listed.size - 4)
  const section = readme.slice(
    readme.indexOf('### Excluded server tools'),
    readme.indexOf('## Sign-in'),
  )
  for (const name of excluded) assert.match(section, new RegExp(`\`${name}\`.*\\|.+\\|`, 'u'), name)
})

void test('AC-40: every pinned tool has a recorded answer, and every field is classed', () => {
  for (const { tool, hash, input } of pin.tools) {
    assert.ok(
      answers.calls.some((call) => call.tool === tool && call.hash === hash),
      tool,
    )
    const fields = Object.keys(mcp.tools[tool].fields)
    for (const field of Object.keys(input.properties)) assert.ok(fields.includes(field), field)
    assert.ok(fields.includes('text'), tool)
  }
  for (const field of ['source_author_email', 'source_author_name']) {
    assert.equal(mcp.tools['search-conversations'].fields[field], 'personal', field)
  }
})

void test('AC-21: the webhook names sha1 on hmac-sha256 and the README states why', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'hmac-sha256',
    secret: 'INTERCOM_CLIENT_SECRET',
    deliveryId: { field: 'id' },
    signatureHeader: 'X-Hub-Signature',
    encoding: 'hex',
    algorithm: 'sha1',
    prefix: 'sha1=',
    timestamp: false,
    events: connector.webhook.events,
    registration: {
      checked: '2026-11-17',
      source: 'https://developers.intercom.com/docs/webhooks/setting-up-webhooks',
      manual: 'Set this endpoint URL on the Intercom app and subscribe it to the topics below.',
    },
  })
  assert.ok(connector.env.includes('INTERCOM_CLIENT_SECRET'))
  assert.match(readme, /SHA-1 is accepted here only because Intercom offers nothing stronger/u)
  assert.match(readme, /D-01M7JCF762A2SV7QB83V4QW192/u)
})

void test('AC-20: each declared event has a sample its shape accepts, typed by topic and id', () => {
  const { emits, type, id, occurredAt } = connector.webhook.events
  assert.deepEqual(
    [type, id, occurredAt],
    [{ field: 'topic' }, { field: 'id' }, { field: 'created_at', unit: 's' }],
  )
  assert.deepEqual(Object.keys(events), Object.keys(emits))
  for (const [name, sample] of Object.entries(events)) {
    assert.equal(sample.topic, name)
    for (const field of emits[name].required) assert.ok(field in sample, `${name} ${field}`)
    assert.equal(typeof sample.data.item, 'object', name)
  }
  assert.equal(new Set(Object.values(events).map((sample) => sample.id)).size, 5)
})

void test('AC-43: each vendor fact names its source and the date, and the path is stated with why', () => {
  assert.match(readme, /## Vendor facts and sources, checked on 16 November 2026/u)
  const facts = readme.slice(readme.indexOf('## Vendor facts'), readme.indexOf('## Smoke test'))
  for (const line of facts.split('\n').filter((one) => one.startsWith('- '))) {
    assert.match(
      line,
      /https:\/\/(developers|mcp)\.intercom\.com\/|not found on the pages read/u,
      line,
    )
  }
  assert.match(readme, /## Path\n\nIntercom runs an official MCP server/u)
  assert.match(readme, /never registers a client dynamically/u)
})

void test('AC-24: no key or token appears in the pin, the recorded answers or the package data', () => {
  const text = `${read('pinned.json')}${read('answers.json')}${read('package.json')}`
  assert.doesNotMatch(text, /Bearer\s+\S{8,}|dG9r|"authorization"/iu)
})

void test('the package runs nothing on install and is published with provenance', () => {
  const manifest = JSON.parse(read('package.json'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.notEqual(manifest.private, true)
  assert.deepEqual(manifest.publishConfig, { access: 'public', provenance: true })
  assert.equal(manifest.repository.directory, `packages/${manifest.name.split('/').pop()}`)
  assert.deepEqual(manifest.files, [
    'index.js',
    'index.d.ts',
    'pinned.json',
    'answers.json',
    'events.js',
    'README.md',
  ])
})
