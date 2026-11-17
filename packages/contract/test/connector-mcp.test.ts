import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkConnector, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const read = (name: string): Doc =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', name), 'utf8')) as Doc
const backed = (): Doc => read('connector-mcp.json')
const mcpOf = (block: Doc): Doc => block.mcp as Doc

void test('AC-61: an MCP-backed block with its server, pin, answers, read list and per-tool classes passes', () => {
  const checked = checkConnector(backed())
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(checked.value.mcp?.read, ['search-issues'])
})

void test('AC-61: an MCP-backed block needs no API description or fake, and declares no tools of its own', () => {
  const withTool = { ...backed(), tools: { x: { operation: 'x', access: 'read', fields: {} } } }
  assert.equal(checkConnector(withTool).ok, false)
  const plain = { ...backed() }
  delete plain.mcp
  assert.equal(checkConnector(plain).ok, false)
})

void test('AC-61: an mcp block with an http address, a missing pin file or an unknown class is refused', () => {
  for (const change of [
    { url: 'http://mcp.tracker.example/mcp' },
    { pinned: undefined },
    { tools: { 'search-issues': { fields: { query: 'secretive' } } } },
  ]) {
    const block = { ...backed(), mcp: { ...mcpOf(backed()), ...change } }
    assert.equal(
      checkConnector(JSON.parse(JSON.stringify(block))).ok,
      false,
      JSON.stringify(change),
    )
  }
})

void test('AC-61: every existing example block still validates unchanged', () => {
  for (const name of ['connector.json', 'connector-chat.json', 'connector-source.json']) {
    assert.equal(checkConnector(read(name)).ok, true, name)
  }
  const noDescription = { ...read('connector.json') }
  delete noDescription.description
  assert.equal(checkConnector(noDescription).ok, false)
})
