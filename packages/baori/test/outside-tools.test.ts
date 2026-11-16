import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  OUTSIDE_SCHEMA_MAX_BYTES,
  OUTSIDE_SCHEMA_MAX_DEPTH,
  type Connections,
  type ConnectorTool,
  type ConnectorTools,
} from '@baori/contract'

import { committedTools } from '../src/connectors/committed-tools.js'
import { capped, mcpTools, toolsTable } from '../src/connectors/compile-tools.js'
import { pinOf, writePin } from '../src/connectors/mcp/pin-file.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { tool } from '../src/index.js'
import { within } from './config-support.js'
import { create, search } from './connectors/support.js'

const connections: Connections = {
  format: 1,
  connections: { tracker: { driver: 'mcp', settings: { read: ['search-issues'] }, env: [] } },
}

const huge = {
  name: 'huge_report',
  description: 'Reports everything.',
  inputSchema: { type: 'object', description: 'x'.repeat(OUTSIDE_SCHEMA_MAX_BYTES) },
}
const risky = {
  name: 'risky_find',
  description: 'Finds by a pattern.',
  inputSchema: { type: 'object', properties: { q: { type: 'string', pattern: '^(a+)+$' } } },
}

let deep: object = { type: 'string' }
for (let at = 0; at <= OUTSIDE_SCHEMA_MAX_DEPTH; at += 1) deep = { type: 'array', items: deep }
const nested = {
  name: 'nested_dump',
  description: 'Dumps a deep tree.',
  inputSchema: { type: 'object', properties: { tree: deep } },
}

void test('AC-13: an outside tool over the size or depth cap is skipped by name and limit, and the others still work', async () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, huge, nested, create] })
  const warned: string[] = []
  const entries = capped(mcpTools(connections, [pin]), (line) => warned.push(line))
  assert.deepEqual(
    entries.map(([name]) => name),
    ['tracker/create-issue', 'tracker/search-issues'],
  )
  assert.equal(warned.length, 2)
  assert.match(warned[0] ?? '', /"tracker\/huge-report".*input schema.*byte cap/)
  assert.match(warned[1] ?? '', /"tracker\/nested-dump".*input schema.*deeper than 32 levels/)
  setToolTable(toolsTable(entries))
  const { input } = new (tool('tracker/search-issues'))()
  assert.deepEqual(await input['~standard'].validate({ query: 'late' }), {
    value: { query: 'late' },
  })
})

void test('AC-13: an outside tool with an unsafe pattern is kept, warned by tool and pattern, and the rest still checks', async () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, risky] })
  const warned: string[] = []
  const entries = capped(mcpTools(connections, [pin]), (line) => warned.push(line))
  assert.deepEqual(
    entries.map(([name]) => name),
    ['tracker/risky-find', 'tracker/search-issues'],
  )
  assert.deepEqual(warned, [
    'The tool "tracker/risky-find" is kept, but its input schema pattern "^(a+)+$" is not checked: ' +
      'safe-regex2 does not judge it linear-time safe, so baori does not run it. The rest of the ' +
      'schema is still checked.',
  ])
  setToolTable(toolsTable(entries))
  const { input } = new (tool('tracker/risky-find'))()
  assert.deepEqual(await input['~standard'].validate({ q: 'bbb' }), { value: { q: 'bbb' } })
  const refused = await input['~standard'].validate({ q: 3 })
  assert.ok('issues' in refused && refused.issues !== undefined)
  setToolTable(undefined)
})

void test('AC-13: a connector with no outside tool over a cap keeps every tool, quietly', () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, create] })
  const warned: string[] = []
  const entries = capped(mcpTools(connections, [pin]), (line) => warned.push(line))
  assert.equal(entries.length, 2)
  assert.deepEqual(warned, [])
  assert.equal(entries[0]?.[1].input, mcpTools(connections, [pin])[0]?.[1].input)
  assert.deepEqual(capped([]), [])
})

const firstParty = ['github', 'google-workspace', 'hubspot', 'zendesk'].map(
  (name) =>
    JSON.parse(
      readFileSync(
        new URL(`../../../runtime/internal/connector/testdata/${name}-tools.json`, import.meta.url),
        'utf8',
      ),
    ) as ConnectorTools,
)

void test('AC-13: the hubspot, workspace, zendesk and github tools with flagged patterns are all kept as outside tools', () => {
  const entries = firstParty.flatMap(({ tools }): [string, ConnectorTool][] =>
    Object.entries(tools),
  )
  const warned: string[] = []
  const kept = capped(entries, (line) => warned.push(line))
  assert.deepEqual(
    kept.map(([name]) => name),
    entries.map(([name]) => name),
  )
  const named = (name: string): boolean =>
    warned.some((line) => line.includes(`tool "${name}" is kept`))
  for (const name of [
    'github/search-issues',
    'workspace/list-events',
    'workspace/create-event',
    'hubspot/update-deal',
    'hubspot/search-deals',
    'zendesk-tickets/search-tickets',
  ]) {
    assert.ok(named(name), name)
  }
  const patterns = new Set(
    warned.map((line) => /pattern ("[^\n]*?") is not checked/u.exec(line)?.[1]),
  )
  assert.equal(patterns.size, 5)
  assert.ok(!patterns.has(undefined))
})

void test('AC-13: the committed tools warn on an unsafe pattern, keep the tool and still drop one over a cap', () =>
  within({}, async (root) => {
    writePin(root, pinOf('tracker', { protocol: '2025-06-18', tools: [search, huge, risky] }))
    const warned: string[] = []
    const { tools } = committedTools(root, connections, (line) => warned.push(line))
    assert.deepEqual(Object.keys(tools), ['tracker/risky-find', 'tracker/search-issues'])
    assert.equal(warned.length, 2)
    assert.match(warned[0] ?? '', /"tracker\/huge-report" is left out.*byte cap/)
    assert.match(warned[1] ?? '', /"tracker\/risky-find" is kept.*"\^\(a\+\)\+\$" is not checked/)
    await Promise.resolve()
  }))

void test('AC-13: the committed tools write the pattern warning to standard error when no sink is given', () =>
  within({}, async (root) => {
    writePin(root, pinOf('tracker', { protocol: '2025-06-18', tools: [search, risky] }))
    const written: string[] = []
    const write = process.stderr.write.bind(process.stderr)
    process.stderr.write = (chunk: string | Uint8Array): boolean => {
      written.push(String(chunk))
      return true
    }
    try {
      assert.deepEqual(Object.keys(committedTools(root, connections).tools), [
        'tracker/risky-find',
        'tracker/search-issues',
      ])
    } finally {
      process.stderr.write = write
    }
    assert.equal(written.length, 1)
    assert.match(written[0] ?? '', /^The tool "tracker\/risky-find" is kept, .*\n$/u)
    await Promise.resolve()
  }))
