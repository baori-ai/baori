// @obligation AC-48
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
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

// @obligation AC-8
void test('AC-8: the submit row says the write is idempotent through Idempotency-Key, so a repeat sends once', () => {
  const row = doc.split('\n').find((line) => line.startsWith('| `submit` '))
  assert.ok(row !== undefined, 'the Action words table has no submit row')
  assert.match(row, /idempotent through `Idempotency-Key`/u)
  assert.match(row, /a repeat with the same key sends the record once/u)
  assert.match(row, /signs nothing/u)
  assert.match(row, /open world/u)
})

// @obligation AC-47
void test('AC-47: the pinned revision passage and the pinned-revision row say the server answers with its own revision', () => {
  const passage = doc.slice(
    doc.indexOf('## The pinned revision'),
    doc.indexOf('## The eight rules'),
  )
  assert.match(passage, /answers with its own pinned revision/u)
  assert.match(passage, /the client decides/u)
  assert.match(passage, /never switches/u)
  const row = doc.split('\n').find((line) => line.startsWith('| `pinned-revision` '))
  assert.ok(row !== undefined, 'the rules table has no pinned-revision row')
  assert.match(row, /answers with its own revision and the client decides/u)
  assert.match(row, /neither refuses nor echoes the requested one/u)
})

/** The change that shipped the MCP standard in the contract package: its branch tip and its merge base with main. */
const TIP = '83a983269bd2b0bcfc06f29434b4829eff72161f'
const BASE = 'd05a151eb59ace654bfacc83320062ba94b49791'

// @obligation AC-48
void test('AC-48: the change that shipped the MCP standard left nothing under runtime/ different from main', () => {
  const git = (args: readonly string[]): string =>
    execFileSync('git', args, { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })
  assert.equal(git(['merge-base', BASE, TIP]).trim(), BASE)
  assert.equal(git(['diff', '--name-only', BASE, TIP, '--', 'runtime']), '')
})
