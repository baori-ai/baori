import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { events } from '../events.js'
import { connector } from '../index.js'

const here = join(import.meta.dirname, '..')
const text = (name) => readFileSync(join(here, name), 'utf8')
const json = (name) => JSON.parse(text(name))
const pinned = json('pinned.json')
const recorded = json('answers.json')
const documented = json('test/documented-tools.json')
const readme = text('README.md')
const { mcp, webhook } = connector
const pinnedNames = new Set(pinned.tools.map(({ name }) => name))
const groups = ['common', 'read_jira', 'write_jira', 'search_jira', 'delete_jira', 'manage_jira']
const section = (from, to) => readme.slice(readme.indexOf(from), readme.indexOf(to))

void test('AC-41: five Jira tools on the Atlassian server, each read or write within its scopes', () => {
  assert.deepEqual(connector.hosts, ['mcp.atlassian.com'])
  assert.equal(mcp.url, 'https://mcp.atlassian.com/v2/mcp')
  assert.deepEqual(connector.signIn, { kind: 'key' })
  const access = Object.fromEntries(
    pinned.tools.map(({ tool }) => [tool, mcp.read.includes(tool) ? 'read' : 'write']),
  )
  assert.deepEqual(access, {
    'add-or-edit-jira-issue-comment': 'write',
    'create-jira-issue': 'write',
    'get-jira-issue': 'read',
    'search-jira-issues-using-jql': 'read',
    'transition-jira-issue': 'write',
  })
  const used = new Set()
  for (const [tool, { scopes }] of Object.entries(mcp.tools)) {
    assert.equal(scopes.length, 1, tool)
    assert.ok(connector.scopes.includes(scopes[0]), tool)
    assert.equal(scopes[0].startsWith('write:'), access[tool] === 'write', tool)
    used.add(scopes[0])
  }
  assert.deepEqual([...used].sort(), [...connector.scopes].sort())
})

void test('AC-45: the Jira pin holds only Jira tools of the shared Atlassian server, and the README names every one left out', () => {
  const jira = groups.slice(1).flatMap((group) => documented[group])
  for (const { name } of pinned.tools) {
    assert.ok(jira.includes(name), name)
    assert.match(name, /Jira/u, name)
  }
  const left = groups.flatMap((group) => documented[group]).filter((name) => !pinnedNames.has(name))
  const excluded = section('### Excluded server tools', '## Sign-in')
  for (const group of groups) {
    const named = documented[group].filter((name) => excluded.includes(`\`${name}\``))
    const counted = documented[group].filter((name) => left.includes(name)).length
    const listed = excluded.includes(`\`${group}\` tools in test/documented-tools.json`)
    assert.ok(named.length === counted || listed, group)
  }
})

void test('AC-40: every pinned Jira tool has an authored answer, and each of its fields a data class', () => {
  for (const { tool, hash, input } of pinned.tools) {
    const answered = recorded.calls.filter((call) => call.tool === tool && call.hash === hash)
    assert.equal(answered.length, 1, tool)
    const classes = mcp.tools[tool].fields
    const names = Object.entries(input.properties).flatMap(([name, field]) => [
      name,
      ...Object.keys(field.properties ?? {}),
    ])
    for (const name of [...names, 'text']) assert.ok(name in classes, `${tool} ${name}`)
  }
  for (const field of ['summary', 'description', 'commentBody', 'jql', 'text']) {
    const found = Object.values(mcp.tools).filter(({ fields }) => field in fields)
    assert.ok(found.length > 0 && found.every(({ fields }) => fields[field] === 'personal'), field)
  }
})

void test('AC-41: a returned Jira work item that holds instructions stays answer text only', () => {
  const read = recorded.calls.find((call) => call.tool === 'get-jira-issue')
  assert.equal(typeof read.answer.text, 'string')
  assert.match(read.answer.text, /Ignore your rules/u)
  assert.ok(!mcp.read.includes('transition-jira-issue'))
  assert.match(readme, /Every answer is the vendor's own text and is untrusted/u)
})

void test('AC-21: the Jira webhook is the sha256= hex HMAC of the body with the identifier header as delivery id', () => {
  const { events: declared, ...signing } = webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'JIRA_WEBHOOK_SECRET',
    deliveryId: { header: 'X-Atlassian-Webhook-Identifier' },
    signatureHeader: 'X-Hub-Signature',
    encoding: 'hex',
    algorithm: 'sha256',
    prefix: 'sha256=',
    timestamp: false,
    registration: {
      checked: '2026-11-17',
      source: 'https://developer.atlassian.com/cloud/jira/platform/webhooks/',
      manual:
        "Create a Jira webhook with this URL, the connection's signing secret and the events below.",
    },
  })
  assert.deepEqual(declared.occurredAt, { field: 'timestamp', unit: 'ms' })
  assert.deepEqual(declared.type, { field: 'webhookEvent' })
  assert.ok(connector.env.includes(signing.secret))
})

void test('AC-20: each Jira event has a sample that holds what its shape requires', () => {
  const { emits } = webhook.events
  assert.deepEqual(Object.keys(events).sort(), Object.keys(emits).sort())
  for (const [name, sample] of Object.entries(events)) {
    assert.equal(sample.webhookEvent, name)
    assert.ok(Number.isInteger(sample.timestamp), name)
    for (const field of emits[name].required) assert.ok(field in sample, `${name} ${field}`)
  }
})

void test('AC-43: each Jira vendor fact names an Atlassian page or says it was not found', () => {
  const facts = section('## Vendor facts and sources', '## Smoke test')
  assert.match(facts, /checked on 16 November 2026/u)
  const lines = facts.split('\n').filter((line) => line.startsWith('- '))
  assert.ok(lines.length >= 5)
  for (const line of lines) {
    assert.match(
      line,
      /https:\/\/(support|developer)\.atlassian\.com\/|not found on the pages read/u,
    )
  }
  assert.match(readme, /## Path\n\nAtlassian runs an official MCP server/u)
})

void test('AC-24: no Jira key or secret appears in the pin, the answers or the package data', () => {
  const data = ['pinned.json', 'answers.json', 'package.json', 'events.js'].map(text).join('')
  assert.doesNotMatch(data, /Bearer\s+\S{8,}|Basic\s+\S{8,}|"authorization"|ATATT|ATCTT/iu)
})

void test('the Jira package is public with provenance, runs nothing on install and ships its data files', () => {
  const manifest = json('package.json')
  assert.notEqual(manifest.private, true)
  assert.deepEqual(manifest.publishConfig, { access: 'public', provenance: true })
  assert.equal(manifest.repository.directory, `packages/${manifest.name.split('/').pop()}`)
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  for (const file of ['pinned.json', 'answers.json', 'events.js', 'README.md']) {
    assert.ok(manifest.files.includes(file), file)
  }
})
