import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { conformanceProblems, RULES, type Snapshot } from '../src/index.js'
import type { ListedTool } from '../src/standard/conformance.js'
import { project, toolDeps, removeProjects } from './tools/tool-support.js'
import { recordSnapshot } from './conformance/record.js'

const repo = join(import.meta.dirname, '../../..')
let root = ''
let snapshot: Snapshot

before(async () => {
  root = project()
  snapshot = await recordSnapshot(toolDeps(root))
})
after(removeProjects)

const rulesOf = (changed: Snapshot): string[] => conformanceProblems(changed).map((one) => one.rule)

function withTool(change: (tool: ListedTool) => ListedTool): Snapshot {
  return { ...snapshot, tools: snapshot.tools.map((tool, at) => (at === 0 ? change(tool) : tool)) }
}

// @obligation AC-83
void test('AC-83 (PI-22): the recorded snapshot of the Baori MCP server has no conformance problem', () => {
  assert.equal(snapshot.tools.length, 16)
  assert.deepEqual(conformanceProblems(snapshot), [])
})

// @obligation AC-83
void test('AC-83 (PI-22): the check fails on a name not thing_action lower case and on a product prefix', () => {
  assert.ok(
    rulesOf(withTool((tool) => ({ ...tool, name: 'Project_Status' }))).includes('name-shape'),
  )
  assert.ok(rulesOf(withTool((tool) => ({ ...tool, name: 'status' }))).includes('name-shape'))
  assert.ok(
    rulesOf(withTool((tool) => ({ ...tool, name: 'baori_project_status' }))).includes('name-shape'),
  )
  assert.ok(rulesOf(withTool((tool) => ({ ...tool, name: 'project_go' }))).includes('one-action'))
})

// @obligation AC-83
void test('AC-83 (PI-22): the check fails on a missing title, description, inputSchema or outputSchema', () => {
  for (const key of ['title', 'description', 'inputSchema', 'outputSchema'] as const) {
    const changed = withTool((tool) => {
      const rest = { ...tool }
      Reflect.deleteProperty(rest, key)
      return rest
    })
    assert.ok(rulesOf(changed).includes('described-shape'), key)
  }
})

// @obligation AC-83
void test('AC-83 (PI-22): the check fails on any absent hint and on an inputSchema that is not strict', () => {
  for (const hint of ['readOnlyHint', 'destructiveHint', 'idempotentHint', 'openWorldHint']) {
    const changed = withTool((tool) => {
      const hints = { ...tool.annotations }
      Reflect.deleteProperty(hints, hint)
      return { ...tool, annotations: hints }
    })
    assert.ok(rulesOf(changed).includes('four-hints'), hint)
  }
  const loose = withTool((tool) => ({
    ...tool,
    inputSchema: { ...tool.inputSchema, additionalProperties: true },
  }))
  assert.ok(rulesOf(loose).includes('described-shape'))
})

// @obligation AC-83
void test('AC-83 (PI-22): the check fails on structuredContent off its outputSchema and an error without next_step', () => {
  const misfit = snapshot.results.map((one) =>
    one.tool === 'project_status' ? { ...one, structuredContent: { connected: 'yes' } } : one,
  )
  assert.ok(rulesOf({ ...snapshot, results: misfit }).includes('described-shape'))
  const bare = snapshot.results.map((one) =>
    one.isError === true
      ? { ...one, structuredContent: { code: 'tool_renamed', message: 'x' } }
      : one,
  )
  assert.ok(rulesOf({ ...snapshot, results: bare }).includes('stable-errors'))
})

// @obligation AC-83
void test('AC-83 (PI-22): the check fails on an unpaged list and on another revision', () => {
  assert.ok(rulesOf({ ...snapshot, toolsPaged: false }).includes('paged-lists'))
  const unpaged = { ...snapshot, badCursor: { ...snapshot.badCursor, docs_search: undefined } }
  assert.ok(rulesOf(unpaged).includes('paged-lists'))
  assert.ok(rulesOf({ ...snapshot, revision: '2024-11-05' }).includes('pinned-revision'))
  assert.ok(rulesOf({ ...snapshot, otherRevision: {} }).includes('pinned-revision'))
})

// @obligation AC-87
void test('AC-87 (PI-22): every write tool returns a proposal with a next step and never a signature', () => {
  const writes = snapshot.results.filter(
    (one) => one.tool.endsWith('_propose') && one.isError !== true,
  )
  assert.equal(writes.length, 3)
  for (const one of writes) {
    assert.equal(typeof one.structuredContent?.next_step, 'string')
    assert.doesNotMatch(JSON.stringify(one.structuredContent), /signature|envelope|BEGIN/u)
  }
  const signed = snapshot.results.map((one) =>
    one.tool === 'release_propose' && one.isError !== true
      ? { ...one, structuredContent: { ...one.structuredContent, signature: 'x' } }
      : one,
  )
  assert.ok(rulesOf({ ...snapshot, results: signed }).includes('propose-only'))
})

// @obligation AC-87
void test('AC-87 (PI-22): release_propose and release_rollback_propose are destructive and not read only', () => {
  for (const name of ['release_propose', 'release_rollback_propose']) {
    const tool = snapshot.tools.find((one) => one.name === name)
    assert.deepEqual(
      [tool?.annotations?.destructiveHint, tool?.annotations?.readOnlyHint],
      [true, false],
      name,
    )
  }
  const soft = snapshot.tools.map((tool) =>
    tool.name === 'release_propose'
      ? { ...tool, annotations: { ...tool.annotations, destructiveHint: false } }
      : tool,
  )
  assert.ok(rulesOf({ ...snapshot, tools: soft }).includes('four-hints'))
})

// @obligation AC-6
void test('AC-6 (PI-02): rules.json has one entry for each of the eight rule ids in the standard table', () => {
  const doc = readFileSync(join(repo, 'docs/design/mcp-tool-standard.md'), 'utf8')
  const table = doc.slice(doc.indexOf('## The eight rules'), doc.indexOf('### Action words'))
  const ids = table
    .split('\n')
    .map((line) => /^\| `([a-z-]+)` +\|/u.exec(line)?.[1])
    .filter((id) => id !== undefined)
  assert.equal(ids.length, 8)
  assert.deepEqual(
    RULES.rules.map((rule) => rule.id),
    ids,
  )
  assert.match(doc, /^\| Old name +\| New name +\| Kind +\|$/mu)
  for (const code of Object.keys(RULES.errors))
    assert.match(doc, new RegExp(`^\\| \`${code}\` +\\|`, 'mu'), code)
})
