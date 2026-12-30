import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import {
  eventsUntil,
  isGone,
  pidsUnder,
  printedCommand,
  startDev,
  stopLeftovers,
  runPrinted,
  type Dev,
  keyed,
  devHeaders,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

let dev: Dev
let api = ''
let runId = ''
let events: StreamEvent[] = []

const asked = (seen: readonly StreamEvent[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')
const eventsUrl = (id: string): string => `${api}/${id}/events`
const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)
const stepId = (event: StreamEvent | undefined): unknown =>
  (event?.value?.step as { id: string } | undefined)?.id
const prefix = /^(guard|worker): /
const fraudCheck = {
  method: 'POST',
  headers: { 'content-type': 'application/json', ...devHeaders },
  body: JSON.stringify({ agent: 'fraud-check', input: { customerId: 'C-7', total: 140 } }),
}

before(async () => {
  dev = startDev({ npm: true, detached: true })
  await dev.serving()
  api = dev.value(/Run API: (\S+)/)
  const answer = JSON.parse(runPrinted(printedCommand(dev, '/api/runs'))) as { runId: string }
  runId = answer.runId
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('AC-17: with guard and worker lines filtered, the view link heads the ready block', () => {
  const lines = dev.lines().filter((line) => !prefix.test(line))
  const at = lines.findIndex((line) => line.startsWith('View: '))
  assert.equal(lines[at], `View: ${api.replace(/\/api\/runs$/, '')}/`)
  assert.equal(lines[at - 1], '')
  assert.equal(lines[at + 1], 'Ways in:')
  assert.equal(lines.filter((line) => line.includes('arrives in the next step')).length, 0)
})

void test('AC-2: npm run dev boots through the bin link and prints the block in order', () => {
  const lines = dev.lines().filter((line) => !prefix.test(line))
  const first = lines.indexOf('Agents:')
  const order = [
    'Agents:',
    '  fraud-check (support)',
    '  nightly-report (support)',
    '  order-status (support)',
    '  refund (support)',
    'Dev key: DEV_KEY is in use.',
    'Edits to baori.config.ts, config/ or entries/ apply after baori build.',
    'Run API: ',
    'Start a run on fakes:',
    "  curl -sS -X POST '",
    'Watch its events: ',
    '  The <runId> comes from the answer',
    'Approvals: ',
    'Answer an approval: ',
    "  curl -sS -X POST '",
  ]
  order.forEach((start, at) => {
    assert.equal(lines[first + at]?.startsWith(start), true, `${start} at ${String(at)}`)
  })
  assert.ok(String(lines[first + 9]).includes('"agent":"refund"'))
  assert.ok(String(lines[first + 9]).includes('"orderId":"A-1001"'))
})

void test('AC-3: no guard or worker line falls inside the block', () => {
  const lines = dev.lines()
  const first = lines.indexOf('Agents:')
  const last = lines.findIndex((line) => line.startsWith('The living view page'))
  assert.ok(lines.slice(first, last + 1).every((line) => !prefix.test(line)))
  assert.ok(lines.some((line) => line.startsWith('guard: ')))
})

void test('AC-4: the printed addresses answer, and the event address only for a real run id', async () => {
  assert.equal((await fetch(dev.value(/Approvals: (\S+)/), keyed)).status, 200)
  assert.equal((await fetch(api, keyed)).status, 200)
  assert.equal((await fetch(eventsUrl('%3CrunId%3E'), keyed)).status, 404)
  const stream = await eventsUntil(eventsUrl(runId), (seen) => seen.length > 0)
  assert.ok(stream.length > 0)
  const refused = await fetch(api, fraudCheck)
  assert.equal(refused.status, 403)
  assert.match(((await refused.json()) as { error: string }).error, /has no http or mcp route/)
})

void test('AC-5: the printed curl pauses at largeRefund, and a filled-in answer resumes it', async () => {
  const paused = await eventsUntil(eventsUrl(runId), asked)
  assert.equal(stepId(named(paused, 'approval.requested')[0]), 'largeRefund')
  const listed = (await (await fetch(dev.value(/Approvals: (\S+)/), keyed)).json()) as {
    approvals: { id: string; runId: string; revision: number }[]
  }
  const pending = listed.approvals.find((approval) => approval.runId === runId)
  assert.ok(pending)
  const printed = printedCommand(dev, '/api/approvals/<approvalId>')
  assert.ok(printed.includes('"by":"<approver>"'), 'maya has no slot at largeRefund')
  const answer = printed
    .replace('<approvalId>', pending.id)
    .replace('"by":"<approver>"', '"by":"sara"')
    .replace('<revision>', String(pending.revision))
  const answered = JSON.parse(runPrinted(answer)) as { status: string }
  assert.equal(answered.status, 'approved')
  events = await eventsUntil(eventsUrl(runId), finished)
  assert.equal(events.at(-1)?.type, 'RUN_FINISHED')
})

void test('AC-6: the answered run ends final, with no second pause and on zero tokens and money', () => {
  assert.equal(events.at(-1)?.outcome, 'completed')
  assert.equal(events.filter((event) => event.type === 'RUN_ERROR').length, 0)
  assert.equal(named(events, 'approval.requested').length, 1)
  assert.deepEqual(named(events, 'approval.skipped').map(stepId), ['fourEyes'])
  const costs = named(events, 'cost.updated')
  assert.equal(costs.length, 2)
  for (const cost of costs) {
    const { stepCost, runTotal } = cost.value ?? {}
    assert.deepEqual(stepCost, {})
    assert.deepEqual(runTotal, {})
  }
  assert.deepEqual(named(events, 'write.sent').map(stepId), ['refund'])
  const args = events.filter(
    (event) => event.type === 'TOOL_CALL_ARGS' && String(event.toolCallId).startsWith('refund#'),
  )
  assert.equal(args.length, 1)
  assert.deepEqual(JSON.parse(String(args[0]?.delta)), { amount: 140, orderId: 'A-1001' })
})

void test('AC-11: a SIGINT to the group through npm exits 0 with no crash sentence and no pid left', async () => {
  const held = startDev({ npm: true, detached: true })
  await held.serving()
  const recorded = pidsUnder(held.child.pid ?? 0)
  assert.ok(recorded.length >= 3, String(recorded))
  process.kill(-(held.child.pid ?? 0), 'SIGINT')
  const ended = await held.ended
  const linuxShell =
    process.platform === 'linux' && ended.code === null && ended.signal === 'SIGINT'
  assert.ok((ended.code === 0 && ended.signal === null) || linuxShell, JSON.stringify(ended))
  assert.ok(recorded.every(isGone), String(recorded))
  assert.ok(!held.lines().some((line) => line.includes('stopped on its own')))
})

void test('AC-27: Acme Shop reaches the living view with the doctor table as information only', () => {
  const lines = dev.lines().filter((line) => !prefix.test(line))
  const head = lines.indexOf(
    'Connections, for information only: this runs on fakes, so a grey row stops nothing.',
  )
  const view = lines.findIndex((line) => line.startsWith('View: '))
  assert.ok(head >= 0 && head < view)
  const table = lines.slice(head + 1, view)
  assert.ok(String(table[0]).includes(' anthropic (anthropic, granted): '), table.join('\n'))
  assert.ok(
    table.some((line) => line.includes(' carrier (http, not granted): ')),
    table.join('\n'),
  )
  assert.ok(lines.includes('● green  shop (fakes, granted): ready'))
})
