import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkTools, explain, schemaIds, schemas, toolsFormat } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const compiled = (): { format: number; tools: Record<string, Doc> } =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', 'tools.json'), 'utf8')) as {
    format: number
    tools: Record<string, Doc>
  }

const withTool = (name: string, change: Doc): Doc => {
  const doc = compiled()
  return { ...doc, tools: { ...doc.tools, [name]: { ...doc.tools[name], ...change } } }
}

void test('AC-56: the example tools file passes checkTools at the current format', () => {
  const result = checkTools(compiled())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(compiled().format, toolsFormat)
  assert.equal(schemaIds.tools, (schemas.tools as { $id: string }).$id)
})

void test('AC-56: a tools file of another format or with an unknown field is refused', () => {
  assert.equal(checkTools({ ...compiled(), format: 2 }).ok, false)
  assert.equal(checkTools({ ...compiled(), pins: {} }).ok, false)
})

void test('AC-56: a tool with a field shaped like a secret is refused, so no value has a place', () => {
  for (const field of ['token', 'key', 'authorization', 'headers']) {
    const broken = withTool('tracker/search-issues', { [field]: 'fake-key' })
    assert.equal(checkTools(broken).ok, false, field)
  }
})

void test('AC-56: a tool is named connection slash tool and nothing else', () => {
  const tool = compiled().tools['desk/get-ticket']
  for (const name of ['get-ticket', 'desk/get/ticket', 'Desk/get-ticket', 'desk/../keys']) {
    assert.equal(checkTools({ format: 1, tools: { [name]: tool } }).ok, false, name)
  }
})

void test('AC-56: an unknown source, access, method or hash shape is refused', () => {
  const changes: Doc[] = [
    { source: 'stdio' },
    { access: 'admin' },
    { method: 'CONNECT' },
    { path: 'tickets' },
    { hash: 'sha256:short' },
    { name: 'get/ticket' },
  ]
  for (const change of changes) {
    assert.equal(checkTools(withTool('desk/get-ticket', change)).ok, false, JSON.stringify(change))
  }
})

void test('AC-56: every source and both kinds of access appear in the example', () => {
  const tools = Object.values(compiled().tools)
  assert.deepEqual([...new Set(tools.map((tool) => tool.source))].sort(), [
    'mcp',
    'openapi',
    'package',
  ])
  assert.deepEqual([...new Set(tools.map((tool) => tool.access))].sort(), ['read', 'write'])
})

void test('AC-41: a tool may carry a request block, and a request block with an unknown key is refused', () => {
  const request = {
    in: { charge: 'path', expand: 'query' },
    body: 'flat',
    encoding: 'form',
    idempotency: { header: 'Idempotency-Key' },
    failed: { field: 'ok', equals: false, reason: 'error' },
  }
  const ok = checkTools(withTool('desk/get-ticket', { request }))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  const refused = checkTools(withTool('desk/get-ticket', { request: { refused: 'a header' } }))
  assert.ok(refused.ok)
  for (const bad of [
    { key: 'x' },
    { body: 'multipart' },
    { idempotency: {} },
    { in: { a: 'header' } },
    { failed: { field: 'ok', equals: { nested: true } } },
  ]) {
    assert.equal(
      checkTools(withTool('desk/get-ticket', { request: bad })).ok,
      false,
      JSON.stringify(bad),
    )
  }
})
