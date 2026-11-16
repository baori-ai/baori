import assert from 'node:assert/strict'
import { test } from 'node:test'

import { OUTSIDE_SCHEMA_MAX_BYTES, type Connections } from '@baori/contract'

import { capped, mcpTools, toolsTable } from '../src/connectors/compile-tools.js'
import { pinOf } from '../src/connectors/mcp/pin-file.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { tool } from '../src/index.js'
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

void test('AC-13: an outside tool over a cap is skipped by name and limit, and the others still work', async () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, huge, risky, create] })
  const warned: string[] = []
  const entries = capped(mcpTools(connections, [pin]), (line) => warned.push(line))
  assert.deepEqual(
    entries.map(([name]) => name),
    ['tracker/create-issue', 'tracker/search-issues'],
  )
  assert.equal(warned.length, 2)
  assert.match(warned[0] ?? '', /tracker\/huge-report.*input schema.*byte cap/)
  assert.match(warned[1] ?? '', /tracker\/risky-find.*not linear-time safe/)
  setToolTable(toolsTable(entries))
  const { input } = new (tool('tracker/search-issues'))()
  assert.deepEqual(await input['~standard'].validate({ query: 'late' }), {
    value: { query: 'late' },
  })
})

void test('AC-13: a connector with no outside tool over a cap keeps every tool, quietly', () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, create] })
  assert.equal(capped(mcpTools(connections, [pin])).length, 2)
  assert.deepEqual(capped([]), [])
})

void test('AC-13: a committed table with no warning sink still drops the tool over a cap', () => {
  const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, huge] })
  assert.deepEqual(
    capped(mcpTools(connections, [pin])).map(([name]) => name),
    ['tracker/search-issues'],
  )
})
