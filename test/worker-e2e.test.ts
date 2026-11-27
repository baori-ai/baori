import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkEvent, explain } from '../packages/contract/src/index.js'
import {
  finished,
  requireFreshDist,
  startRig,
  type Rig,
  type StreamEvent,
} from './worker-harness.js'
import { expectSameShape, lineOf } from './worker-stream-shape.js'

const repo = fileURLToPath(new URL('..', import.meta.url))
const shop = { root: join(repo, 'examples', 'acme-shop', 'agents'), agent: 'refund' }
const ticket = {
  id: '4812',
  subject: 'Refund for order A-1001',
  body: 'The jacket arrived torn.',
  orderId: 'A-1001',
  customerId: 'C-7',
}

const example = (): StreamEvent[] =>
  readFileSync(join(repo, 'packages/contract/examples/refund/events.jsonl'), 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as StreamEvent)

let rig: Rig
let events: StreamEvent[] = []

function eventAt(lines: readonly StreamEvent[], index: number): StreamEvent {
  const found = lines[index]
  assert.ok(found)
  return found
}

const named = (name: string): StreamEvent[] => events.filter((event) => event.name === name)
const asked = (seen: readonly StreamEvent[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')

before(async () => {
  requireFreshDist()
  rig = await startRig(shop)
  const runId = await rig.guard.start('refund', ticket)
  await rig.guard.events(runId, asked)
  const { approvals } = (await rig.guard.get('/api/approvals')) as {
    approvals: { id: string; revision: number }[]
  }
  const [approval] = approvals
  assert.ok(approval)
  const answer = await rig.guard.post(`/api/approvals/${approval.id}`, {
    decision: 'approved',
    by: 'sara',
    revision: approval.revision,
    change: { amount: 120 },
  })
  assert.equal(answer.status, 200)
  events = await rig.guard.events(runId, finished)
})

after(() => rig.stop())

void test('AC-43: every event validates against events.json with seq rising by one', () => {
  assert.ok(events.length > 40)
  events.forEach((event, index) => {
    const checked = checkEvent(event)
    assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
    assert.equal(event.seq, index + 1)
  })
})

void test('AC-43: the run goes through classify, lookups and fraud to the pause at largeRefund', () => {
  const started = events
    .filter((event) => event.type === 'STEP_STARTED')
    .map((event) => event.stepName)
  for (const path of [
    'type',
    'lookups',
    'lookups.order',
    'lookups.customer',
    'fraud',
    'largeRefund',
  ]) {
    assert.ok(started.includes(path), path)
  }
  const finishedAt = events.find(
    (event) => event.type === 'STEP_FINISHED' && event.stepName === 'largeRefund',
  )
  assert.equal(finishedAt?.status, 'waiting')
})

void test('AC-43: fourEyes is skipped, with its own check and the line agreeing', () => {
  assert.equal(named('approval.skipped').length, 1)
  const skipped = lineOf(eventAt(named('approval.skipped'), 0))
  assert.equal(skipped.path, 'fourEyes')
})

void test('AC-43: the digest sent is the digest bound, with the amount changed to 120', () => {
  const [bound] = named('approval.bound')
  const [sent] = named('write.sent')
  assert.ok(bound?.value && sent?.value)
  assert.equal(sent.value.digest, bound.value.digest)
  const args = events.find(
    (event) => event.type === 'TOOL_CALL_ARGS' && event.toolCallId === 'refund#1',
  )
  assert.equal((JSON.parse(String(args?.delta)) as { amount: number }).amount, 120)
})

void test('AC-43: the run tells the channel and finishes with amount 120', () => {
  assert.ok(named('notify.sent').some((event) => lineOf(event).path === 'refundIssued'))
  const last = events.at(-1)
  assert.equal(last?.type, 'RUN_FINISHED')
  assert.equal(last.outcome, 'completed')
  assert.equal((last.result as { amount: number }).amount, 120)
})

void test('AC-43: exactly two cost.updated, on type and reply, with no money and no tokens', () => {
  const costs = named('cost.updated')
  assert.deepEqual(
    costs.map((event) => lineOf(event).path),
    ['type', 'reply'],
  )
  for (const event of costs) {
    const cost = (event.value?.cost ?? {}) as {
      money?: unknown
      tokensIn?: number
      tokensOut?: number
    }
    assert.equal(cost.money, undefined)
    assert.equal(cost.tokensIn ?? 0, 0)
    assert.equal(cost.tokensOut ?? 0, 0)
  }
})

void test('AC-44: the real stream has the example shape, but for the differences named', () => {
  expectSameShape(example(), events)
})

const withLine = (lines: StreamEvent[], change: (lines: StreamEvent[]) => void): StreamEvent[] => {
  const copy = [...lines]
  change(copy)
  return copy
}

const broken: readonly [string, (lines: StreamEvent[]) => void][] = [
  ['an event dropped', (lines) => lines.splice(40, 1)],
  [
    'two events outside lookups swapped',
    (lines) => {
      const at = lines.findIndex((event) => event.stepName === 'fourEyes')
      lines.splice(at - 1, 2, eventAt(lines, at), eventAt(lines, at - 1))
    },
  ],
  [
    'a status changed',
    (lines) => {
      const at = lines.findIndex((event) => event.status === 'skipped')
      lines.splice(at, 1, { ...eventAt(lines, at), status: 'done' })
    },
  ],
  [
    'an unknown event added',
    (lines) => lines.splice(10, 0, { type: 'CUSTOM', seq: 0, name: 'nope.nope' }),
  ],
  [
    'a tolerated event doubled',
    (lines) => {
      const at = lines.findIndex((event) => event.name === 'approval.bound')
      lines.splice(10, 0, eventAt(lines, at))
    },
  ],
]

for (const [name, change] of broken) {
  void test(`AC-44: the comparer fails on ${name}`, () => {
    assert.throws(() => {
      expectSameShape(example(), withLine(events, change))
    })
  })
}

void test('AC-44: the lookups children may run in either order, each keeping its own', () => {
  const child = (path: string): StreamEvent[] =>
    events.filter((event) => lineOf(event).path === path)
  const others = events.filter((event) => !lineOf(event).path.startsWith('lookups.'))
  const at = others.findIndex((event) => event.stepName === 'lookups')
  for (const [first, second] of [
    ['lookups.order', 'lookups.customer'],
    ['lookups.customer', 'lookups.order'],
  ] as const) {
    const moved = [
      ...others.slice(0, at + 1),
      ...child(first),
      ...child(second),
      ...others.slice(at + 1),
    ]
    expectSameShape(example(), moved)
  }
})

void test('AC-44: a child of lookups out of its own order fails', () => {
  const path = 'lookups.order'
  const firstAt = events.findIndex((event) => lineOf(event).path === path)
  const nextAt = events.findIndex((event, index) => index > firstAt && lineOf(event).path === path)
  const swapped = [...events]
  swapped.splice(firstAt, 1, eventAt(events, nextAt))
  swapped.splice(nextAt, 1, eventAt(events, firstAt))
  assert.throws(() => {
    expectSameShape(example(), swapped)
  })
})
