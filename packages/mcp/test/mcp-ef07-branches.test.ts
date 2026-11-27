import assert from 'node:assert/strict'
import { test } from 'node:test'

import { quoted } from '../src/handover.js'
import { runLogOf, type RunLogReader, type RunLogReply, type RunLogRun } from '../src/run-log.js'
import { callTool, sentenceOf, type ToolDeps } from '../src/tools.js'
import { deps, fixItFetch, project, type Seen } from './mcp-support.js'

const digest = `sha256:${'ab'.repeat(32)}`
const fresh = (): Seen => ({ releases: [], rollbacks: [] })

const bare: RunLogReply = {
  environment: 'staging',
  runs: [
    {
      run_id: 'r',
      environment: 'staging',
      started_at: '2026-11-26T09:00:00Z',
      steps: [
        {
          index: 0,
          step: 's',
          code: 'ok',
          trace_id: 'b'.repeat(32),
          recorded_at: '2026-11-26T09:00:01Z',
        },
      ],
    },
  ],
  contract_version: '1',
}

const run = (read: RunLogReader | undefined): RunLogRun => ({
  read,
  projectRoot: '/p',
  log: () => undefined,
  seams: {} as RunLogRun['seams'],
})

void test('EF-07 run_log defaults to staging and a limit of ten, with no answer and no cursor', async () => {
  const seen: unknown[] = []
  const read: RunLogReader = (options) => {
    seen.push(options)
    return Promise.resolve(bare)
  }
  const out = await runLogOf(run(read), {})
  assert.deepEqual(seen, [{ projectRoot: '/p', environment: 'staging', limit: 10 }])
  const body = (out as { body: Record<string, unknown> }).body
  assert.equal('nextCursor' in body, false)
  assert.equal(JSON.stringify(body).includes('"answer"'), false)
})

void test('EF-07 run_log passes a numeric limit, a run id and a named environment', async () => {
  const seen: unknown[] = []
  const read: RunLogReader = (options) => {
    seen.push(options)
    return Promise.resolve(bare)
  }
  await runLogOf(run(read), { environment: 'dev', limit: 3, run_id: 'abc' })
  assert.deepEqual(seen, [{ projectRoot: '/p', environment: 'dev', limit: 3, runId: 'abc' }])
  await runLogOf(run(read), { environment: 7, limit: '3', run_id: 4 })
  assert.deepEqual(seen[1], { projectRoot: '/p', environment: 'staging', limit: 10 })
})

void test('EF-07 run_log hands over the command for production and when there is no reader', async () => {
  let called = 0
  const read: RunLogReader = () => {
    called += 1
    return Promise.resolve(bare)
  }
  const prod = await runLogOf(run(read), { environment: 'production' })
  assert.equal(called, 0)
  assert.equal(
    (prod as unknown as { body: { command: string } }).body.command,
    'baori logs --env production',
  )
  const none = await runLogOf(run(undefined), {})
  assert.equal((none as unknown as { body: { needsPerson: boolean } }).body.needsPerson, true)
})

void test('EF-07 handover quoting leaves plain words and escapes quotes and spaces', () => {
  assert.equal(quoted('a/b-c.1'), 'a/b-c.1')
  assert.equal(quoted("it's; rm"), `'it'\\''s; rm'`)
})

void test('EF-07 rollback and release handovers quote what an AI gave', async () => {
  const d = deps(project(), fixItFetch(() => 0).fetch, fresh())
  const rb = await callTool(d, 'rollback', { to: digest })
  assert.match(
    rb.content[0]?.text ?? '',
    new RegExp(`baori rollback --env production --to ${digest}`, 'u'),
  )
  const rb2 = await callTool(d, 'rollback', { environment: 'staging' })
  assert.match(rb2.content[0]?.text ?? '', /baori rollback --env staging"/u)
  const rel = await callTool(d, 'release', { environment: 'production', image: true })
  assert.match(rel.content[0]?.text ?? '', /baori release --env production --image/u)
})

void test('EF-07 run_log tool without a reader answers with the command', async () => {
  const base = deps(project(), fixItFetch(() => 0).fetch, fresh())
  const api = Object.fromEntries(
    Object.entries(base.api).filter(([name]) => name !== 'readRunLog'),
  ) as ToolDeps['api']
  const result = await callTool({ ...base, api }, 'run_log', {})
  assert.match(result.content[0]?.text ?? '', /baori logs --env staging/u)
})

void test('EF-07 an unspoken error is not repeated and a Baori refusal is', () => {
  assert.equal(sentenceOf(new Error('secret')), 'Something went wrong. Nothing was released.')
  const e = new Error('Plain refusal.')
  e.name = 'RoadError'
  assert.equal(sentenceOf(e), 'Plain refusal.')
  e.message = ''
  assert.equal(sentenceOf(e), 'Something went wrong. Nothing was released.')
})

void test('EF-07 status and tries answer for an unconnected project and a default environment', async () => {
  const d = deps(project(false), fixItFetch(() => 0).fetch, fresh())
  const status = await callTool(d, 'status', {})
  assert.match(status.content[0]?.text ?? '', /"connected":false/u)
  const tries = await callTool(
    deps(project(), fixItFetch(() => 1).fetch, fresh()),
    'fix_it_tries',
    {},
  )
  assert.match(tries.content[0]?.text ?? '', /"failedTries":1/u)
})

void test('EF-07 release answers with and without a server answer, a code, an image and an environment', async () => {
  const base = deps(project(), fixItFetch(() => 0).fetch, fresh())
  const seen: unknown[] = []
  let next: Awaited<ReturnType<ToolDeps['api']['release']>> = { exitCode: 1 }
  const api = {
    ...base.api,
    release: (options: unknown) => {
      seen.push(options)
      return Promise.resolve(next)
    },
  } as ToolDeps['api']
  const none = await callTool({ ...base, api }, 'release', { environment: 'dev' })
  assert.equal(none.isError, true)
  assert.equal(none.content[0]?.text, '{"exitCode":1}')
  next = { exitCode: 0, answer: { status: 200, sentence: 'Done.' } }
  const bare = await callTool({ ...base, api }, 'release', { environment: 'dev', image: true })
  assert.equal(bare.content[0]?.text, '{"exitCode":0,"answer":{"status":200,"sentence":"Done."}}')
  await callTool({ ...base, api }, 'release', {})
  assert.equal(seen.length, 3)
})
