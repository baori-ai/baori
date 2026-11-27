import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import {
  bin,
  devHeaders,
  eventsUntil,
  keyed,
  repo,
  startDev,
  stopLeftovers,
} from './cli-harness.js'
import type { Dev } from './cli-harness.js'
import { repoProject, type Project } from './cli-projects.js'
import { finished, type StreamEvent } from './worker-harness.js'

let project: Project
let dev: Dev
let api = ''

const ticket = { id: 'T-1', query: 'late parcel', title: 'Printer on fire', body: 'We are on it.' }
const json = { 'content-type': 'application/json', ...devHeaders }
const manifest = 'app/support/agents/ticket/agent.yaml'
const unrecorded =
  'tracker/search-issues has no recorded answer for this call, so on fakes it cannot answer: ' +
  'the call was never recorded, was recorded with another input, or the tool changed since. ' +
  "Run baori connections:record tracker search-issues --input '<the input as JSON>' with the " +
  'key of connection tracker set, then play again from the start.'

const withoutKey = (): NodeJS.ProcessEnv => {
  const env = { ...process.env }
  delete env.TRACKER_TOKEN
  return env
}

const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)
const stepId = (event: StreamEvent | undefined): unknown =>
  (event?.value?.step as { id: string } | undefined)?.id
const asks = (count: number) => (seen: readonly StreamEvent[]) =>
  named(seen, 'approval.requested').length >= count || finished(seen)

async function play(input: object): Promise<string> {
  const body = JSON.stringify({ agent: 'ticket', input })
  const answer = await fetch(api, { method: 'POST', headers: json, body })
  assert.equal(answer.status, 202)
  return `${api}/${((await answer.json()) as { runId: string }).runId}/events`
}

async function answer(url: string, decision: 'approved' | 'declined'): Promise<void> {
  const approvals = `${api.replace(/\/runs$/u, '')}/approvals`
  const listed = (await (await fetch(approvals, keyed)).json()) as {
    approvals: { id: string; runId: string; revision: number }[]
  }
  const pending = listed.approvals.find((one) => url.includes(one.runId))
  assert.ok(pending, 'an approval waits for this run')
  const body = JSON.stringify({ decision, by: 'sara', revision: pending.revision })
  const answered = await fetch(`${approvals}/${pending.id}`, {
    method: 'POST',
    headers: json,
    body,
  })
  assert.equal(answered.status, 200)
}

const called = (seen: readonly StreamEvent[]): unknown[] =>
  named(seen, 'connector.called').map(({ value }) => [
    value?.tool,
    value?.access,
    value?.outcome,
    value?.source,
  ])

before(async () => {
  project = repoProject('connector-desk')
  assert.equal(existsSync(join(project.root, '.env')), false)
  dev = startDev({ cwd: project.root, env: withoutKey(), detached: true })
  await dev.serving()
  api = dev.value(/Run API: (\S+)/u)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  project.drop()
})

void test('AC-23: from a fresh copy with no key the agent plays to the end: pin, grant, approval on a write, recorded answer', async () => {
  const pin = JSON.parse(
    readFileSync(join(project.root, '.baori/pinned/tracker.json'), 'utf8'),
  ) as {
    tools: { tool: string; hash: string }[]
  }
  const hash = pin.tools.find(({ tool }) => tool === 'search-issues')?.hash
  assert.match(String(hash), /^sha256:[0-9a-f]{64}$/u)
  const plan = readFileSync(join(project.root, '.baori/plans/ticket.json'), 'utf8')
  assert.match(plan, /"connections":\s*\[[^\]]*"tracker:read"/u)
  const url = await play(ticket)
  const first = await eventsUntil(url, asks(1))
  assert.deepEqual(called(first), [
    ['tracker/search-issues', 'read', 'executed', 'recorded'],
    ['desk/get-ticket', 'read', 'executed', 'example'],
  ])
  assert.equal(named(first, 'connector.called')[0]?.value?.hash, hash)
  const result = first.find((event) => event.type === 'TOOL_CALL_RESULT')
  assert.deepEqual(JSON.parse(String(result?.content)), { issues: ['ISSUE-7'] })
  assert.equal(stepId(named(first, 'approval.requested')[0]), 'openIssue')
  assert.equal(named(first, 'write.sent').length, 0)
  await answer(url, 'approved')
  const second = await eventsUntil(url, asks(2))
  assert.deepEqual(named(second, 'write.sent').map(stepId), ['createIssue'])
  await answer(url, 'approved')
  const whole = await eventsUntil(url, finished)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.deepEqual(whole.at(-1)?.result, { ticket: 'T-1', done: true })
})

void test('AC-21, AC-22: the unmarked mcp tool is a write, and it and the openapi write each wait for their approval and go on approve', async () => {
  const url = await play(ticket)
  const waiting = await eventsUntil(url, asks(1))
  assert.equal(named(waiting, 'write.sent').length, 0)
  await answer(url, 'approved')
  const again = await eventsUntil(url, asks(2))
  assert.equal(stepId(named(again, 'approval.requested')[1]), 'sendReply')
  assert.deepEqual(named(again, 'write.sent').map(stepId), ['createIssue'])
  await answer(url, 'approved')
  const whole = await eventsUntil(url, finished)
  assert.deepEqual(named(whole, 'write.sent').map(stepId), ['createIssue', 'createReply'])
  assert.deepEqual(called(whole).slice(2), [
    ['tracker/create-issue', 'write', 'executed', 'recorded'],
    ['desk/create-reply', 'write', 'executed', 'example'],
  ])
})

void test('AC-22: a declined approval refuses the write on either connection', async () => {
  const early = await play(ticket)
  await eventsUntil(early, asks(1))
  await answer(early, 'declined')
  const stopped = await eventsUntil(early, finished)
  assert.equal(named(stopped, 'write.sent').length, 0)
  assert.notEqual(stopped.at(-1)?.outcome, 'completed')
  const late = await play(ticket)
  await eventsUntil(late, asks(1))
  await answer(late, 'approved')
  await eventsUntil(late, asks(2))
  await answer(late, 'declined')
  const ended = await eventsUntil(late, finished)
  assert.deepEqual(named(ended, 'write.sent').map(stepId), ['createIssue'])
  assert.notEqual(ended.at(-1)?.outcome, 'completed')
})

void test('AC-24, AC-34: an MCP call nobody recorded stops the run with the sentence that names the record command and leaves its event as failed', async () => {
  const url = await play({ ...ticket, query: 'broken box' })
  const seen = await eventsUntil(url, finished)
  const failed = seen.find((event) => event.type === 'STEP_FINISHED' && event.status === 'failed')
  assert.equal(failed?.error, unrecorded)
  assert.deepEqual(called(seen), [['tracker/search-issues', 'read', 'failed', undefined]])
  assert.notEqual(seen.at(-1)?.outcome, 'completed')
})

function buildOf(change: (text: string) => string): { status: number | null; text: string } {
  const copy = repoProject('connector-desk')
  try {
    const file = join(copy.root, manifest)
    writeFileSync(file, change(readFileSync(file, 'utf8')))
    const ran = spawnSync(process.execPath, [bin, 'build'], {
      cwd: copy.root,
      env: withoutKey(),
      encoding: 'utf8',
    })
    return { status: ran.status, text: `${ran.stdout}${ran.stderr}` }
  } finally {
    copy.drop()
  }
}

void test('AC-19: the build stops for a connector tool with no grant line, or granted read and used as a write', () => {
  const ungranted = buildOf((text) => text.replace('  desk/get-ticket: read\n', ''))
  assert.equal(ungranted.status, 1)
  assert.match(ungranted.text, /ticket/u)
  assert.match(ungranted.text, /desk\/get-ticket/u)
  const narrowed = buildOf((text) =>
    text.replace(
      '  desk/create-reply:\n    access: write\n    approval: sendReply\n',
      '  desk/create-reply: read\n',
    ),
  )
  assert.equal(narrowed.status, 1)
  assert.match(narrowed.text, /desk\/create-reply/u)
})

void test('AC-10: with a committed pin and no key the build passes and says in one line that the server was not checked', () => {
  const built = buildOf((text) => text)
  assert.equal(built.status, 0, built.text)
  const lines = built.text.split('\n').filter((line) => line.includes('was not checked'))
  assert.deepEqual(lines, [
    'tracker: built from .baori/pinned/tracker.json. Its server was not checked, because ' +
      'TRACKER_TOKEN is not set.',
  ])
})

void test('AC-51: acme-shop names no connector tool and no connector driver but the Slack approval channel, so its agents play as before', () => {
  const shop = join(repo, 'examples/acme-shop/agents')
  const config = readFileSync(join(shop, 'config/connections.ts'), 'utf8')
  assert.doesNotMatch(config, /driver: '(mcp|openapi|stripe)'/u)
  assert.deepEqual(config.match(/driver: 'slack'/gu), ["driver: 'slack'"])
  const refund = readFileSync(join(shop, 'app/support/agents/refund/agent.yaml'), 'utf8')
  assert.doesNotMatch(refund, /^ {2}[a-z-]+\/[a-z-]+:/mu)
  assert.match(refund, /^ {2}issue-refund:\n {4}access: write\n/mu)
  assert.equal(existsSync(join(shop, '.baori/pinned')), false)
})
