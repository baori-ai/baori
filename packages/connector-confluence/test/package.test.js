import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const read = (file) => readFileSync(join(folder, file), 'utf8')
const parsed = (file) => JSON.parse(read(file))
const pin = parsed('pinned.json')
const listed = parsed('test/documented-tools.json')
const readme = read('README.md')
const between = (start, end) => readme.slice(readme.indexOf(start), readme.indexOf(end))
const confluenceGroups = ['read_confluence', 'write_confluence', 'search_confluence']
const everyGroup = ['common', ...confluenceGroups]

void test('AC-41: four Confluence tools on the Atlassian server, each read or write within one of its scopes', () => {
  const { mcp } = connector
  assert.deepEqual(connector.hosts, ['mcp.atlassian.com'])
  assert.equal(mcp.url, 'https://mcp.atlassian.com/v2/mcp')
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.deepEqual(connector.env, ['CONFLUENCE_API_KEY'])
  const writes = pin.tools.map(({ tool }) => tool).filter((tool) => !mcp.read.includes(tool))
  assert.deepEqual(writes.sort(), ['create-confluence-content', 'update-confluence-content'])
  assert.deepEqual([...mcp.read].sort(), ['get-confluence-content', 'search-confluence'])
  const bound = Object.entries(mcp.tools).map(([tool, { scopes }]) => {
    assert.equal(scopes.length, 1, tool)
    assert.ok(connector.scopes.includes(scopes[0]), tool)
    assert.equal(scopes[0].startsWith('write:'), writes.includes(tool), tool)
    return scopes[0]
  })
  assert.deepEqual([...new Set(bound)].sort(), [...connector.scopes].sort())
})

void test('AC-45: the Confluence pin holds only Primary Confluence tools, and the README names each one left out', () => {
  const confluence = confluenceGroups.flatMap((group) => listed[group])
  const pinned = pin.tools.map(({ name }) => name)
  for (const name of pinned)
    assert.ok(confluence.includes(name) && name.includes('Confluence'), name)
  const excluded = between('### Excluded server tools', '## Sign-in')
  for (const group of everyGroup) {
    const left = listed[group].filter((name) => !pinned.includes(name))
    const counted = excluded.includes(`\`${group}\` tools in test/documented-tools.json`)
    assert.ok(counted || left.every((name) => excluded.includes(`\`${name}\``)), group)
  }
  for (const deferred of ['listConfluenceSpaces', 'createConfluenceComment']) {
    assert.ok(!pinned.includes(deferred) && excluded.includes(`\`${deferred}\``), deferred)
  }
  assert.match(excluded, /other 24 `read_confluence`/u)
  assert.equal(listed.read_confluence.length, 26)
  assert.match(excluded, /other 37 `write_confluence`/u)
  assert.equal(listed.write_confluence.length, 40)
})

void test('AC-21: Confluence declares no webhook, since Cloud has no secret signed admin webhook', () => {
  assert.equal(connector.webhook, undefined)
  assert.ok(!parsed('package.json').files.includes('events.js'))
  assert.match(between('## Webhook', '## Vendor facts'), /Confluence Cloud has no admin webhook/u)
})

void test('AC-43: each Confluence vendor fact names an Atlassian page or says it was not found', () => {
  const facts = between('## Vendor facts and sources', '## Smoke test')
  assert.match(facts, /checked on 17 November 2026/u)
  const lines = facts.split('\n').filter((line) => line.startsWith('- '))
  assert.ok(lines.length >= 6)
  const source =
    /https:\/\/(support|developer|confluence)\.atlassian\.com\/|not found on the pages read/u
  for (const line of lines) assert.match(line, source)
})

void test('AC-24: no Confluence key appears in the pin, the answers or the package data', () => {
  for (const file of ['pinned.json', 'answers.json', 'package.json']) {
    assert.doesNotMatch(
      read(file),
      /Bearer\s+\S{8,}|Basic\s+\S{8,}|"authorization"|ATATT|ATCTT/iu,
      file,
    )
  }
})

void test('the Confluence package is public with provenance, runs nothing on install and ships its data files', () => {
  const manifest = parsed('package.json')
  assert.notEqual(manifest.private, true)
  assert.deepEqual(manifest.publishConfig, { access: 'public', provenance: true })
  assert.equal(manifest.repository.directory, `packages/${manifest.name.split('/').pop()}`)
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  for (const file of ['pinned.json', 'answers.json', 'README.md'])
    assert.ok(manifest.files.includes(file), file)
})
