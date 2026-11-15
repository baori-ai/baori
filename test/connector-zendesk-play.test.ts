import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { devHeaders, eventsUntil, keyed, startDev, stopLeftovers, type Dev } from './cli-harness.js'
import { repoProject, type Project } from './cli-projects.js'
import { finished, type StreamEvent } from './worker-harness.js'

let project: Project
let dev: Dev
let api = ''

const json = { 'content-type': 'application/json', ...devHeaders }

const withoutZendesk = (): NodeJS.ProcessEnv =>
  Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('ZENDESK_')))

const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)

const asked = (seen: readonly StreamEvent[]): boolean =>
  named(seen, 'approval.requested').length > 0 || finished(seen)

const called = (seen: readonly StreamEvent[]): unknown[] =>
  named(seen, 'connector.called').map(({ value }) => [value?.tool, value?.outcome, value?.source])

async function approve(url: string): Promise<void> {
  const approvals = `${api.replace(/\/runs$/u, '')}/approvals`
  const listed = (await (await fetch(approvals, keyed)).json()) as {
    approvals: { id: string; runId: string; revision: number }[]
  }
  const pending = listed.approvals.find((one) => url.includes(one.runId))
  assert.ok(pending, 'an approval waits for this run')
  const body = JSON.stringify({ decision: 'approved', by: 'sara', revision: pending.revision })
  const answered = await fetch(`${approvals}/${pending.id}`, {
    method: 'POST',
    headers: json,
    body,
  })
  assert.equal(answered.status, 200)
}

before(async () => {
  project = repoProject('connector-zendesk-play')
  dev = startDev({ cwd: project.root, env: withoutZendesk(), detached: true })
  await dev.serving()
  api = dev.value(/Run API: (\S+)/u)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  project.drop()
})

void test('AC-33: in Play with no key the fake add-comment runs behind its approval and answers only after approving', async () => {
  const body = JSON.stringify({ agent: 'comment', input: { ticket: 1, body: 'An example note.' } })
  const started = await fetch(api, { method: 'POST', headers: json, body })
  assert.equal(started.status, 202)
  const url = `${api}/${((await started.json()) as { runId: string }).runId}/events`
  const waiting = await eventsUntil(url, asked)
  assert.deepEqual(called(waiting), [['zendesk-tickets/get-ticket', 'executed', 'fake']])
  const [requested] = named(waiting, 'approval.requested')
  const shows = requested?.value?.shows as Record<string, unknown> | undefined
  assert.equal(shows?.['baori.ticket.comment.public'], 'internal note')
  assert.equal(named(waiting, 'write.sent').length, 0)
  await approve(url)
  const whole = await eventsUntil(url, finished)
  assert.deepEqual(called(whole).slice(1), [['zendesk-tickets/add-comment', 'executed', 'fake']])
  assert.equal(named(whole, 'write.sent').length, 1)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.deepEqual(whole.at(-1)?.result, { ticket: 1, done: true })
})
