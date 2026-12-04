// @obligation AC-902
// @obligation AC-903
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHmac } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  bin,
  devHeaders,
  eventsUntil,
  keyed,
  startDev,
  stopLeftovers,
  type Dev,
} from './cli-harness.js'

const launcher = fileURLToPath(new URL('./entries-dev-bin.mjs', import.meta.url))
const ticket = {
  id: 'T-1',
  subject: 'Refund for order A-1001',
  body: 'The jacket arrived torn.',
  orderId: 'A-1001',
  customerId: 'C-7',
}

const signingValue = 'fake-zendesk-signing-value-for-tests'

let dev: Dev
let view = ''
let key = ''

interface Row {
  readonly id: string
  readonly agent: string
  readonly state: string
  readonly actor?: { readonly kind: string; readonly name?: string }
}

const post = (
  path: string,
  body: unknown,
  headers: Record<string, string> = {},
): Promise<Response> =>
  fetch(`${view}${path}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...headers },
    body: JSON.stringify(body),
  })

const bearer = (value: string): Record<string, string> => ({ authorization: `Bearer ${value}` })

const runs = async (): Promise<readonly Row[]> =>
  ((await (await fetch(`${view}/api/runs`, keyed)).json()) as { runs: Row[] }).runs

const finished = (seen: readonly { type: string }[]): boolean =>
  seen.some((event) => event.type === 'RUN_FINISHED')
const asked = (seen: readonly { name?: string }[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')

before(async () => {
  dev = startDev({
    binary: launcher,
    detached: true,
    env: { ...process.env, ZENDESK_WEBHOOK_SECRET: signingValue },
  })
  await dev.serving()
  view = dev.value(/View: (\S+)/).replace(/\/$/, '')
})

after(() => {
  stopLeftovers()
})

void test('AC-37, AC-26: baori dev prints the View line, then the ways in, then the dev key', () => {
  const lines = dev.lines().filter((line) => !/^(guard|worker): /.test(line))
  const at = lines.findIndex((line) => line.startsWith('View: '))
  assert.equal(lines[at + 1], 'Ways in:')
  assert.match(String(lines[at + 2]), /kind +address +agent +module +auth +rate limit/)
  const table = lines.slice(at + 3, at + 8).join('\n')
  assert.match(table, /http +\/order-status +order-status +support +none, this machine only/)
  assert.match(
    table,
    /http +\/support\/refunds +refund +support +api-key support:\* +60\/min burst 120/,
  )
  assert.match(table, /webhook +\/webhooks\/zendesk +refund +support +signed by zendesk/)
  assert.match(table, /mcp +\/mcp +refund/)
  assert.match(table, /schedule +daily at 06:00 Europe\/Amsterdam +nightly-report/)
  assert.ok(lines.findIndex((line) => line.startsWith('Dev key: DEV_KEY is in use')) > at + 7)
})

void test('AC-2: a run without a key is refused with WWW-Authenticate and starts nothing', async () => {
  const answer = await post('/support/refunds', ticket)
  assert.equal(answer.status, 401)
  assert.equal(answer.headers.get('www-authenticate'), 'Bearer')
  assert.deepEqual(await runs(), [])
})

void test('AC-3: key:create, then the same call with the key runs to completion on fakes', async () => {
  const made = spawnSync(
    process.execPath,
    [bin, 'key:create', 'desk', '--can', 'refund:run,support:*'],
    {
      cwd: dev.root,
      encoding: 'utf8',
    },
  )
  assert.equal(made.status, 0, made.stderr)
  key = made.stdout.trim().split('\n').at(-1) ?? ''
  const answer = await post('/support/refunds', ticket, bearer(key))
  assert.equal(answer.status, 202)
  const { runId } = (await answer.json()) as { runId: string }
  const url = `${view}/api/runs/${runId}/events`
  await eventsUntil(url, asked)
  const pending = (
    (await (await fetch(`${view}/api/approvals`, keyed)).json()) as {
      approvals: { id: string; runId: string; revision: number }[]
    }
  ).approvals.find((one) => one.runId === runId)
  assert.ok(pending)
  const answered = await post(
    `/api/approvals/${pending.id}`,
    { decision: 'approved', by: 'sara', revision: pending.revision },
    devHeaders,
  )
  assert.equal(answered.status, 200)
  const events = await eventsUntil(url, finished)
  assert.equal(events.at(-1)?.outcome, 'completed')
  assert.deepEqual(events[0]?.actor, { kind: 'api-key', name: 'desk' })
  assert.ok(!JSON.stringify(events).includes(key))
})

const zendesk = (body: string, id: string, value = signingValue): Promise<Response> => {
  const stamp = new Date().toISOString().replace(/\.\d+Z$/, 'Z')
  const signature = createHmac('sha256', value)
    .update(stamp + body)
    .digest('base64')
  return fetch(`${view}/webhooks/zendesk`, {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      'x-zendesk-webhook-signature': signature,
      'x-zendesk-webhook-signature-timestamp': stamp,
      'x-zendesk-webhook-invocation-id': id,
    },
    body,
  })
}

const holdsSecret = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
    .filter((file) => readFileSync(file, 'utf8').includes(signingValue))

void test('AC-11, AC-19: a signed Zendesk delivery starts refund, the approval holds, a retry answers the same run, and the secret is nowhere', async () => {
  const body = JSON.stringify({ ...ticket, id: 'T-hook' })
  const forged = await zendesk(body, 'inv-fixture-1', 'fake-forged-value')
  assert.equal(forged.status, 401)
  const first = await zendesk(body, 'inv-fixture-1')
  assert.equal(first.status, 202)
  const accepted = (await first.json()) as { runId: string }
  const { runId } = accepted
  assert.deepEqual(accepted, {
    runId,
    follow: { status: `/api/runs/${runId}`, events: `/api/runs/${runId}/events` },
  })
  const events = await eventsUntil(`${view}/api/runs/${runId}/events`, asked)
  assert.deepEqual(events[0]?.actor, { kind: 'system', name: 'webhook:zendesk' })
  const retry = await zendesk(body, 'inv-fixture-1')
  assert.equal(retry.status, 202)
  assert.equal(retry.headers.get('idempotent-replayed'), 'true')
  assert.deepEqual(await retry.json(), accepted)
  const hooked = (await runs()).filter((row) => row.actor?.name === 'webhook:zendesk')
  assert.equal(hooked.length, 1)
  const answers = JSON.stringify(events) + (await forged.text()) + dev.lines().join('\n')
  assert.equal(answers.includes(signingValue), false)
  assert.deepEqual(holdsSecret(join(dev.root, '.baori')), [])
})

void test('AC-4: the MCP listing with that key shows exactly the agents routed mcp', async () => {
  const answer = await post('/mcp', { jsonrpc: '2.0', id: 1, method: 'tools/list' }, bearer(key))
  const { result } = (await answer.json()) as { result: { tools: { name: string }[] } }
  assert.deepEqual(
    result.tools.map((tool) => tool.name),
    ['refund'],
  )
})

void test('AC-5: fraud-check, which has no route, cannot be started from outside', async () => {
  const answer = await post(
    '/api/runs',
    { agent: 'fraud-check', input: { customerId: 'C-7', total: 1 } },
    devHeaders,
  )
  assert.equal(answer.status, 403)
  assert.match(((await answer.json()) as { error: string }).error, /has no http or mcp route/)
})

const offsetHours = (at: Date): number => {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: 'Europe/Amsterdam',
    timeZoneName: 'shortOffset',
  }).formatToParts(at)
  const name = parts.find((part) => part.type === 'timeZoneName')?.value ?? ''
  return Number(/GMT([+-]\d+)/.exec(name)?.[1] ?? 0)
}

/** The next 06:00 in Amsterdam, with the offset read at that 06:00, so a night that changes the clocks still lands. */
const nextSix = (): Date => {
  const now = new Date()
  for (let days = 0; ; days += 1) {
    const day = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + days, 6)
    const guess = new Date(day - offsetHours(new Date(day)) * 3_600_000)
    const six = new Date(day - offsetHours(guess) * 3_600_000)
    if (six > now) return six
  }
}

/** Yields between polls; a real-clock delay is refused in tests by RL-7fa3, and each poll is a request already. */
const pause = (): Promise<void> =>
  new Promise((resolve) => {
    setImmediate(resolve)
  })

void test('AC-6, AC-7, AC-903: the test clock at 06:00 starts one nightly report with the schedule as actor', async () => {
  const six = nextSix()
  const before = await post(
    '/api/clock',
    { now: new Date(six.getTime() - 60_000).toISOString() },
    devHeaders,
  )
  assert.equal(before.status, 200)
  assert.equal((await post('/api/clock', { now: six.toISOString() }, devHeaders)).status, 200)
  const stop = performance.now() + 30_000
  let reports: readonly Row[] = []
  while (reports.length === 0 && performance.now() < stop) {
    await pause()
    reports = (await runs()).filter((row) => row.agent === 'nightly-report')
  }
  assert.equal(reports.length, 1)
  assert.deepEqual(reports[0]?.actor, { kind: 'system', name: 'schedule:nightly-report' })
})

void test('AC-902: baori entries:list on the project with its signed webhook lists /webhooks/zendesk', () => {
  const listed = spawnSync(process.execPath, [bin, 'entries:list'], {
    cwd: dev.root,
    encoding: 'utf8',
  })
  assert.equal(listed.status, 0, listed.stderr)
  assert.match(listed.stdout, /webhook\s+\/webhooks\/zendesk/)
})
