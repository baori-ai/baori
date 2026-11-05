import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Plan } from '../packages/contract/src/index.js'
import { finished, startRig, type StreamEvent } from './worker-harness.js'

const root = fileURLToPath(new URL('./__fixtures__/sealed-shop/', import.meta.url))
const limits = { root, agent: 'limits' }

const asksWith =
  (fields: object) =>
  (plan: Plan): Plan =>
    ({
      ...plan,
      steps: plan.steps.map((step) => (step.id === 'asks' ? { ...step, ...fields } : step)),
    }) as Plan

const requested = (seen: readonly StreamEvent[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')

function reasonOn(events: readonly StreamEvent[]): string {
  const request = events.find((event) => event.name === 'approval.requested')
  const shows = request?.value?.shows as Record<string, unknown> | undefined
  return String(shows?.['baori.falseNotTrusted'])
}

void test('AC-45: a check edited so the real false meets an own true asks and names it', async () => {
  const edited = asksWith({
    condition: {
      reads: ['input.total'],
      check: { read: 'input.total', op: '>', value: 10 },
    },
  })
  const rig = await startRig(limits, edited)
  const runId = await rig.guard.start('limits', { total: 40, send: 40 })
  const events = await rig.guard.events(runId, requested)
  await rig.stop()
  assert.equal(
    reasonOn(events),
    'the worker answered false, but input.total is 40, so the guard reads input.total > 10 as true',
  )
})

void test('AC-45: an amount of 99999 on a total of 40 asks and names the line', async () => {
  const rig = await startRig(limits)
  const runId = await rig.guard.start('limits', { total: 40, send: 99999 })
  const events = await rig.guard.events(runId, requested)
  await rig.stop()
  assert.equal(
    reasonOn(events),
    "the write's amount is 99999, which crosses the line of input.total > 100",
  )
})

void test('AC-45: the same mapping under the line skips and sends', async () => {
  const rig = await startRig(limits)
  const runId = await rig.guard.start('limits', { total: 40, send: 40 })
  const events = await rig.guard.events(runId, finished)
  await rig.stop()
  assert.equal(events.at(-1)?.outcome, 'completed')
  assert.ok(events.some((event) => event.name === 'approval.skipped'))
})

void test('AC-45: within edited to 1s expires on the stream, stops with the reason, and a later answer gets 409', async () => {
  const rig = await startRig(limits, asksWith({ within: '1s' }))
  const runId = await rig.guard.start('limits', { total: 140, send: 140 })
  await rig.guard.events(runId, requested)
  const { approvals } = (await rig.guard.get('/api/approvals')) as {
    approvals: { id: string; expiresAt: string }[]
  }
  const [approval] = approvals
  assert.ok(approval)
  const events = await rig.guard.events(runId, finished)
  const expired = events.filter((event) => event.name === 'approval.expired')
  assert.equal(expired.length, 1)
  assert.equal(expired[0]?.value?.reason, 'no approval within 2 days')
  assert.equal(events.at(-1)?.outcome, 'stopped')
  const late = await rig.guard.post(`/api/approvals/${approval.id}`, {
    decision: 'approved',
    by: 'sara',
    revision: 1,
  })
  await rig.stop()
  assert.equal(late.status, 409)
  const deadline = new Date(approval.expiresAt).toISOString().replace(/\.\d+Z$/, 'Z')
  assert.deepEqual(late.json, {
    error: `approval ${approval.id}: the time to answer ran out at ${deadline}, and the run stopped`,
  })
})
