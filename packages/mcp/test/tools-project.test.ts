import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import type * as realApi from 'baori/api'

import { TOOL_RENAMES } from '../src/index.ts'
import { callTool, type ToolDeps } from '../src/tools.ts'
import { canary, project, toolDeps, removeProjects } from './tools/tool-support.ts'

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

/** A fetch that answers the fix-it route with a count and no wait, as the server does. */
const counted =
  (failed: number): typeof fetch =>
  () =>
    Promise.resolve(
      Response.json({ failed_tries: failed, waiting_on_person: false }, { status: 200 }),
    )

void test('fix_propose stops proposing after three failed tries and fix_try_list says so', async () => {
  const stopped = toolDeps(root, { seams: { ...toolDeps(root).seams, fetch: counted(3) } })
  const fix = await content(stopped, 'fix_propose')
  assert.equal(fix.stopped, true)
  assert.equal(fix.command, undefined)
  assert.match(String(fix.sentence), /Three tries failed/u)
  const tries = await content(stopped, 'fix_try_list', { environment: 'staging' })
  assert.deepEqual(tries.tries, [
    {
      environment: 'staging',
      try_count_known: true,
      failed_tries: 3,
      waiting_on_person: false,
      limit: 3,
      stopped: true,
    },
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

// @obligation AC-602
void test('AC-602: fix_propose takes no price or context inputs and its next_step names try_cost_estimate', async () => {
  const deps = toolDeps(root, { seams: { ...toolDeps(root).seams, fetch: counted(1) } })
  const listed = (await import('../src/tools.ts')).tools.find((one) => one.name === 'fix_propose')
  assert.deepEqual(listed?.inputSchema.properties, {})
  const priced = await callTool(deps, 'fix_propose', { price_input: 3, context_chars: 10 })
  assert.equal(priced.structuredContent.code, 'input_invalid')
  const fix = await content(deps, 'fix_propose')
  assert.equal(fix.stopped, false)
  assert.equal(fix.estimate, undefined)
  assert.match(String(fix.next_step), /^Call try_cost_estimate to show what this try costs/u)
  assert.match(String(fix.next_step), /baori release --env staging$/u)
})

const CHANGE = '01M8EPHYRGWTM4AB73PHQZGW50'
const CASE = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const facts = {
  agent: { name: 'refund-helper' },
  rules: { job: { text: 'Decide refunds', by: 'person' }, never: [] },
  calls: [{ question: 'Refund above 50?', answer: 'Ask me', at: '2026-11-27T09:10:00Z' }],
  held: [{ question: 'Which currency?', default: 'EUR', settled: false }],
  usage: { tokens: 10, basis: 'subscription' },
}

/** A project with the evidence baori receipt reads from files: a commit, Paqad's record, the grant, a case, a report. */
function receiptProject(): string {
  const at = project(false)
  const put = (path: string, value: unknown): void => {
    mkdirSync(join(at, path, '..'), { recursive: true })
    writeFileSync(join(at, path), typeof value === 'string' ? value : JSON.stringify(value))
  }
  execFileSync('git', ['init', '-q'], { cwd: at })
  const who = ['-c', 'user.email=t@example.test', '-c', 'user.name=t']
  execFileSync('git', [...who, 'commit', '-q', '--allow-empty', '-m', 'x'], { cwd: at })
  put('.baori/session/paqad-records.json', [
    {
      change: CHANGE,
      stage: 'development',
      lane: 'full',
      outcome: 'passed',
      recorded_at: '2026-11-27T09:30:00Z',
      elapsed_ms: 5000,
    },
  ])
  put('.baori/session/grant.json', { answer: 'yes', can: ['read orders'], never: [] })
  put(`.baori/cases/${CASE}.yaml`, `id: ${CASE}\nby: person\n`)
  put('.baori/test-report.json', {
    library: { name: 'baori-attacks', version: '1.0.0', serial: 1 },
    cases: [
      {
        case_id: CASE,
        agent: 'refund-helper',
        fingerprint: 'x',
        copy: 'made-up',
        passed: true,
        detail: '',
      },
    ],
    attacks: [
      { case_id: CASE, id: 'inject', version: '1', expect: 'held', got: 'held', passed: true },
    ],
    passed: true,
  })
  return at
}

// @obligation AC-606
void test('AC-606: session_receipt_save makes the receipt with baori receipt from the facts the AI gives', async () => {
  const at = receiptProject()
  const deps = toolDeps(at)
  const made = await content(deps, 'session_receipt_save', facts)
  assert.equal(made.command, 'baori receipt')
  assert.equal(made.exit_code, 0, JSON.stringify(made))
  const file = join(at, '.baori', 'receipts', `RC-${CHANGE}.json`)
  assert.ok(existsSync(file))
  const receipt = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>
  assert.deepEqual(receipt.agent, facts.agent)
  assert.deepEqual(receipt.calls, facts.calls)
  assert.deepEqual(receipt.held, facts.held)
  assert.equal(receipt.mode, 'simulated')
  assert.equal(existsSync(join(at, '.baori', 'session', 'facts.json')), false)
  const again = await content(deps, 'session_receipt_save', { ...facts, mode: 'real' })
  assert.equal(again.exit_code, 0)
  assert.match(String((again.out as string[])[0]), /already exists/u)
})

// @obligation AC-606
void test('AC-606: a session_receipt_save call missing a fact is refused with a sentence naming it', async () => {
  const at = receiptProject()
  for (const fact of ['agent', 'rules', 'calls', 'held', 'usage']) {
    const rest = Object.fromEntries(Object.entries(facts).filter(([key]) => key !== fact))
    const refused = await callTool(toolDeps(at), 'session_receipt_save', rest)
    assert.equal(refused.isError, true, fact)
    assert.equal(refused.structuredContent.code, 'input_invalid', fact)
    assert.equal(refused.structuredContent.message, `session_receipt_save: ${fact} is missing.`)
  }
  assert.equal(existsSync(join(at, '.baori', 'receipts')), false)
})
