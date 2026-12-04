import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { NAMES, PROTOCOL_VERSION, TOOL_NAMES, TOOL_RENAMES, outputShapeOf } from '../src/index.ts'
import { methodsOf } from '../src/methods.ts'
import { callTool, toolsFor, tools } from '../src/tools.ts'
import { project, toolDeps } from './tools/tool-support.ts'

const renames: readonly (readonly [string, string])[] = [
  ['status', 'project_status'],
  ['release', 'release_propose'],
  ['rollback', 'release_rollback_propose'],
  ['fix_it', 'fix_propose'],
  ['fix_it_tries', 'fix_try_list'],
  ['run_log', 'run_log_list'],
]

// @obligation AC-90 AC-45
void test('AC-90 (PI-22) AC-45: each rename entry has the old name, the new name, a business-words title and its output schema', () => {
  assert.deepEqual(
    NAMES.renames.map((row) => [row.old, row.new]),
    renames,
  )
  for (const row of [...NAMES.renames, ...NAMES.tools]) {
    assert.match(row.title, /^[A-Z][a-z]+( [A-Za-z']+)+$/u, row.title)
    assert.doesNotMatch(row.title, /_/u, row.title)
    assert.equal(typeof outputShapeOf(row.output_schema).type, 'string', row.output_schema)
  }
  assert.equal(PROTOCOL_VERSION, '2025-06-18')
})

// @obligation AC-84
void test('AC-84 (PI-22): the server lists every new name and no old name', () => {
  const listed = tools.map((tool) => tool.name)
  assert.deepEqual(listed, [...TOOL_NAMES])
  for (const [from, to] of renames) {
    assert.ok(!listed.includes(from), from)
    assert.ok(listed.includes(to), to)
    assert.equal(TOOL_RENAMES[from], to)
  }
  assert.deepEqual(listed.slice(6), [
    'docs_search',
    'app_create',
    'case_save',
    'step_explain',
    'test_run',
    'view_open',
    'environment_list',
    'band_state_read',
    'connector_write',
    'try_cost_estimate',
    'session_receipt_save',
  ])
})

// @obligation AC-85
void test('AC-85 (PI-22): a call to each old name answers tool_renamed with a next step naming the new tool', async () => {
  const root = project()
  try {
    for (const [from, to] of renames) {
      const result = await callTool(toolDeps(root), from, {})
      assert.equal(result.isError, true)
      assert.equal(result.structuredContent.code, 'tool_renamed')
      assert.equal(result.structuredContent.next_step, `Call ${to} instead.`)
      assert.match(String(result.structuredContent.message), new RegExp(to, 'u'))
    }
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

/** A set-aside file written but not committed does not set Baori aside (AF-D144). */
// @obligation AC-1605
void test('AC-1605: with Baori set aside the tool list holds no Baori tool and a call is refused', async () => {
  const root = project(false)
  try {
    assert.equal((await toolsFor({ projectRoot: root })).length, tools.length)
    mkdirSync(join(root, '.baori'), { recursive: true })
    writeFileSync(join(root, '.baori/set-aside'), '')
    spawnSync('git', ['init', '-q'], { cwd: root })
    assert.equal((await toolsFor({ projectRoot: root })).length, tools.length)
    spawnSync('git', ['add', '.baori/set-aside'], { cwd: root })
    spawnSync(
      'git',
      ['-c', 'user.name=t', '-c', 'user.email=t@example.test', 'commit', '-q', '-m', 'leave'],
      { cwd: root },
    )
    assert.deepEqual(await toolsFor({ projectRoot: root }), [])
    const listing = await methodsOf(toolDeps(root)).get('tools/list')?.({})
    assert.deepEqual(listing, { tools: [] })
    await assert.rejects(callTool(toolDeps(root), 'project_status', {}), /no tool named/u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
