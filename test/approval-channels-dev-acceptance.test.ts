import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import {
  devHeaders,
  eventsUntil,
  keyed,
  printedCommand,
  startDev,
  stopLeftovers,
  throughShell,
  type Dev,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

let dev: Dev
let api = ''
let guard = ''
let runId = ''

const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)
const asked = (seen: readonly StreamEvent[]): boolean =>
  named(seen, 'approval.requested').length > 0

before(async () => {
  dev = startDev()
  await dev.serving()
  api = dev.value(/Run API: (\S+)/)
  guard = api.replace(/\/api\/runs$/, '')
  const answer = JSON.parse(throughShell(printedCommand(dev, '/api/runs'))) as { runId: string }
  runId = answer.runId
})

after(async () => {
  dev.child.kill('SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('AC-36: on fakes a Slack press answers the large refund, and the run events say from Slack and by whom', async () => {
  await eventsUntil(`${api}/${runId}/events`, asked)
  const listed = (await (await fetch(`${guard}/api/approvals`, keyed)).json()) as {
    approvals: { id: string; runId: string; revision: number }[]
  }
  const pending = listed.approvals.find((approval) => approval.runId === runId)
  assert.ok(pending !== undefined, JSON.stringify(listed))
  const pressed = await fetch(`${guard}/api/channels/slack/press`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devHeaders },
    body: JSON.stringify({
      approvalId: pending.id,
      revision: pending.revision,
      user: 'U01SUPPORT1',
      action: 'approve',
    }),
  })
  assert.equal(pressed.status, 200, await pressed.text())
  const events = await eventsUntil(`${api}/${runId}/events`, finished)
  const answered = named(events, 'approval.answered')
  assert.equal(answered.length, 1, JSON.stringify(events.map((event) => event.name ?? event.type)))
  const value = answered[0]?.value
  assert.deepEqual([value?.via, value?.by], ['slack', 'sara'])
  const cards = named(events, 'notify.sent').filter((event) => event.value?.channel === 'slack')
  assert.ok(
    cards.some((event) => event.value?.card === 'posted'),
    JSON.stringify(cards),
  )
})
