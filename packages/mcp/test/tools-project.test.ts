import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import type * as realApi from 'baori/api'

import { TOOL_RENAMES } from '../src/index.ts'
import { callTool, type ToolDeps } from '../src/tools.ts'
import { canary, countingFetch, project, toolDeps, removeProjects } from './tools/tool-support.ts'

const repo = join(import.meta.dirname, '../../..')
const src = join(import.meta.dirname, '../src')
const root = project()

/** A tracked file's text, or nothing when it is gone from the working tree. */
function readable(path: string): string {
  try {
    return readFileSync(path, 'utf8')
  } catch {
    return ''
  }
}
after(removeProjects)

const content = async (
  deps: ToolDeps,
  name: string,
  args: unknown = {},
): Promise<Readonly<Record<string, unknown>>> =>
  (await callTool(deps, name, args)).structuredContent

// @obligation AC-88
void test('AC-88 (PI-22): release_propose and release_rollback_propose never reach seams.release.signer', async () => {
  const reached: string[] = []
  const signer = (): never => {
    reached.push('signer')
    throw new Error('the signer must not be reached')
  }
  const deps = toolDeps(root)
  const guarded: ToolDeps = {
    ...deps,
    api: {
      ...deps.api,
      status: () => Promise.reject(new Error('not this')),
    },
    seams: {
      ...deps.seams,
      release: { signer } as unknown as realApi.CliSeams['release'] & object,
    },
  }
  for (const environment of ['staging', 'production']) {
    const release = await content(guarded, 'release_propose', { environment })
    assert.equal(release.needs_person, true)
    assert.match(String(release.command), new RegExp(`^baori release --env ${environment}$`, 'u'))
    const back = await content(guarded, 'release_rollback_propose', {
      environment,
      to: `sha256:${'b'.repeat(64)}`,
    })
    assert.match(String(back.command), /^baori rollback --env [a-z]+ --to sha256:b{64}$/u)
  }
  assert.deepEqual(reached, [])
})

// @obligation AC-88
void test('AC-88 (PI-22): no tool source imports the signer or calls baori/api release or rollback', () => {
  const files = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((file) =>
    file.endsWith('.ts'),
  )
  assert.ok(files.length > 10)
  for (const file of files) {
    const text = readFileSync(join(src, file), 'utf8')
    assert.doesNotMatch(text, /@baori\/signer|seams\/signer|\.signer\b/u, file)
    assert.doesNotMatch(text, /api\.(release|rollback)\(/u, file)
  }
})

// The pattern catches a tool name in a definition or a permission list, a host tool id, or a name in backticks in a page of docs.
// A line that says the old names answer `tool_renamed` explains the rename and is left out.
// @obligation AC-86
void test('AC-86 (PI-22): no old tool name appears outside tool-names.json and the tool_renamed map', () => {
  const old = Object.keys(TOOL_RENAMES).join('|')
  const asTool = new RegExp(
    `(name|tool)['"]?\\s*[:=]\\s*['"\`](${old})['"\`]|mcp__baori__(${old})\\b|\`(${old})\``,
    'u',
  )
  const prefixed = new RegExp(`mcp__baori__(${old})\\b`, 'u')
  const tracked = execFileSync('git', ['ls-files', '-co', '--exclude-standard'], {
    cwd: repo,
    encoding: 'utf8',
  })
    .split('\n')
    .filter(
      (file) => file !== '' && !file.endsWith('packages/contract/mcp-standard/tool-names.json'),
    )
  const surface = (file: string): boolean =>
    /^(packages\/mcp\/(src|bin)\/|packages\/mcp\/README\.md$|plugins\/)/u.test(file)
  const stale: string[] = []
  for (const file of tracked) {
    const text = readable(join(repo, file))
      .split('\n')
      .filter((line) => !line.includes('`tool_renamed`'))
      .join('\n')
    if ((surface(file) ? asTool : prefixed).test(text)) stale.push(file)
  }
  assert.deepEqual(stale, [])
})

void test('fix_propose stops proposing after three failed tries and fix_try_list says so', async () => {
  const stopped = toolDeps(root, { seams: { ...toolDeps(root).seams, fetch: countingFetch(3) } })
  const fix = await content(stopped, 'fix_propose')
  assert.equal(fix.stopped, true)
  assert.equal(fix.command, undefined)
  assert.match(String(fix.sentence), /Three tries failed/u)
  const tries = await content(stopped, 'fix_try_list', { environment: 'staging' })
  assert.deepEqual(tries.tries, [
    { environment: 'staging', failed_tries: 3, limit: 3, stopped: true },
  ])
  const unconnected = await content(toolDeps(project(false)), 'project_status')
  assert.equal(unconnected.connected, false)
})

void test('run_log_list pages the runs, marks outside text and answers signing_needed for production', async () => {
  const deps = toolDeps(root)
  const first = await content(deps, 'run_log_list', { limit: 2 })
  assert.equal((first.runs as unknown[]).length, 2)
  assert.match(JSON.stringify(first.runs), /"outside_text":true/u)
  const rest = await content(deps, 'run_log_list', { limit: 2, cursor: first.next_cursor })
  assert.equal((rest.runs as unknown[]).length, 1)
  const production = await callTool(deps, 'run_log_list', { environment: 'production' })
  assert.equal(production.isError, true)
  assert.equal(production.structuredContent.code, 'signing_needed')
  assert.match(String(production.structuredContent.next_step), /baori logs --env production/u)
})

void test('a tool that throws answers internal_error and never repeats a foreign message', async () => {
  const lines: string[] = []
  const deps = toolDeps(root)
  const broken: ToolDeps = {
    ...deps,
    log: (line) => lines.push(line),
    api: { ...deps.api, status: () => Promise.reject(new Error(canary)) },
  }
  const result = await callTool(broken, 'project_status', {})
  assert.equal(result.structuredContent.code, 'internal_error')
  assert.doesNotMatch(JSON.stringify(result), new RegExp(canary, 'u'))
  assert.deepEqual(lines, ['project_status failed: Error'])
})
