import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import {
  eventsUntil,
  isGone,
  pidsUnder,
  repo,
  startDev,
  stopLeftovers,
  type Dev,
  keyed,
  devHeaders,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

const LIMIT_MS = 60_000
const json = { 'content-type': 'application/json', ...devHeaders }

let dev: Dev
let view = ''
let spawnedAt = 0
let runId = ''
let approvalId = ''
let revision = 0
let finishedAt = 0
let seen: StreamEvent[] = []
let page = ''
let pageType = ''

const post = (path: string, body: object): Promise<Response> =>
  fetch(`${view}${path}`, { method: 'POST', headers: json, body: JSON.stringify(body) })

const read = async <T>(path: string): Promise<T> =>
  (await (await fetch(`${view}${path}`, keyed)).json()) as T

const asked = (events: readonly StreamEvent[]): boolean =>
  events.some((event) => event.name === 'approval.requested')

const answer = (decision: object): Promise<Response> =>
  post(`/api/approvals/${approvalId}`, {
    decision: 'approved',
    by: 'sara',
    via: 'view',
    ...decision,
  })

const eventsUrl = (): string => `${view}/api/runs/${runId}/events`

before(async () => {
  execFileSync('go', ['build', '-o', '/dev/null', './cmd/guard'], { cwd: join(repo, 'runtime') })
  spawnedAt = performance.now()
  dev = startDev({ npm: true, detached: true })
  await dev.serving()
  view = dev.value(/View: (\S+)\//)
  const response = await fetch(`${view}/`, keyed)
  page = await response.text()
  pageType = response.headers.get('content-type') ?? ''
  const { samples } = await read<{ samples: unknown[] }>('/api/agents/refund')
  const started = await post('/api/runs', { agent: 'refund', input: samples[0] })
  runId = ((await started.json()) as { runId: string }).runId
  await eventsUntil(eventsUrl(), asked)
  const { approvals } = await read<{
    approvals: { id: string; runId: string; revision: number }[]
  }>('/api/approvals')
  const pending = approvals.find((row) => row.runId === runId)
  assert.ok(pending !== undefined)
  approvalId = pending.id
  revision = pending.revision
})

/** Stops the dev group, which the stop test may already have ended: a group that is gone needs no signal. */
const stopGroup = (pid: number): void => {
  try {
    process.kill(-pid, 'SIGINT')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error
  }
}

after(async () => {
  if (dev.child.exitCode === null) stopGroup(dev.child.pid ?? 0)
  await dev.ended
  stopLeftovers()
})

void test('AC-7: the view page and its asset come from the guard, in the first moments of baori dev', async () => {
  assert.match(pageType, /text\/html/)
  const asset = /src="(\/assets\/[^"]+\.js)"/.exec(page)?.[1]
  assert.ok(asset !== undefined, page)
  const script = await fetch(`${view}${asset}`, keyed)
  assert.equal(script.status, 200)
  assert.match(script.headers.get('content-type') ?? '', /javascript/)
})

void test('AC-14: the page says self only and cannot be framed', async () => {
  const response = await fetch(`${view}/`, keyed)
  assert.match(response.headers.get('content-security-policy') ?? '', /frame-ancestors 'none'/)
  assert.equal(response.headers.get('x-frame-options'), 'DENY')
})

void test('AC-7: a tampered answer is refused and the run keeps holding', async () => {
  const raised = await answer({ revision, change: { amount: 9999 } })
  assert.equal(raised.status, 400)
  const stale = await answer({ revision: revision + 1, change: { amount: 120 } })
  assert.equal(stale.status, 409)
  const { approvals } = await read<{ approvals: { id: string }[] }>('/api/approvals')
  assert.ok(approvals.some((row) => row.id === approvalId))
})

void test('AC-7: an answer with a lowered amount finishes the run inside 60 seconds, on warm builds', async () => {
  const answered = await answer({ revision, change: { amount: 120 } })
  assert.equal(answered.status, 200)
  seen = await eventsUntil(eventsUrl(), finished)
  finishedAt = performance.now()
  const end = seen.at(-1)
  assert.equal(end?.type, 'RUN_FINISHED')
  assert.equal(end.outcome, 'completed')
  const name = seen.find((event) => event.name === 'approval.answered')
  assert.equal(name?.value?.by, 'sara')
  const refund = seen.find((event) => event.type === 'STEP_FINISHED' && event.stepName === 'refund')
  assert.equal((refund?.output as { amount: number }).amount, 120)
  assert.ok(finishedAt - spawnedAt < LIMIT_MS, `${String(finishedAt - spawnedAt)} ms`)
})

void test('AC-7: a late answer after the run finished is refused', async () => {
  const late = await answer({ revision, change: { amount: 100 } })
  assert.equal(late.status, 409)
})

void test('AC-7: the run is in the list with its duration, and every process stops on a stop', async () => {
  const { runs } = await read<{ runs: { id: string; state: string; durationMs: number }[] }>(
    '/api/runs',
  )
  const row = runs.find(({ id }) => id === runId)
  assert.equal(row?.state, 'completed')
  assert.ok(row.durationMs >= 0)
  const pids = pidsUnder(dev.child.pid ?? 0)
  assert.ok(pids.length > 0)
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  assert.ok(pids.every(isGone), String(pids))
})
