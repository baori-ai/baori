import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const doc = readFileSync(join(root, 'docs/design/mcp-tool-standard.md'), 'utf8')

/** The rule ids of the eight AF-D166 rules, in the order the standard lists them. */
const RULE_IDS = [
  'name-shape',
  'one-action',
  'described-shape',
  'four-hints',
  'stable-errors',
  'propose-only',
  'paged-lists',
  'pinned-revision',
] as const

const RENAMES: readonly (readonly [string, string])[] = [
  ['status', 'project_status'],
  ['release', 'release_propose'],
  ['rollback', 'release_rollback_propose'],
  ['fix_it', 'fix_propose'],
  ['fix_it_tries', 'fix_try_list'],
  ['run_log', 'run_log_list'],
]

// @obligation AC-6
void test('AC-6: the standard names each of the eight AF-D166 rules by its id in the rules table', () => {
  const table = doc.slice(doc.indexOf('## The eight rules'), doc.indexOf('### Action words'))
  const rows = table.split('\n').filter((line) => /^\| `[a-z-]+` +\|/.test(line))
  const ids = rows.map((line) => /^\| `([a-z-]+)`/.exec(line)?.[1])
  assert.deepEqual(ids, [...RULE_IDS])
  assert.match(doc, /\*\*`2025-06-18`\*\*/)
  assert.match(doc, /AF-D167/)
})

// @obligation AC-6
void test('AC-6: the rename table maps every old Baori tool to its new name, with tool_renamed for one release', () => {
  for (const [from, to] of RENAMES) {
    assert.match(doc, new RegExp(`^\\| \`${from}\` +\\| \`${to}\` +\\|`, 'm'), from)
  }
  assert.match(doc, /`tool_renamed`, whose next step names the new tool/)
  assert.match(doc, /## Paqad's half \(a request, not built here\)/)
})
