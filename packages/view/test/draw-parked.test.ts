import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ParkedCard } from '../src/components/panel/card/parked/ParkedCard.js'
import { SidePanel } from '../src/components/panel/SidePanel.js'
import type { Clock } from '../src/data/clock.js'
import { createApi, LOCAL_DEVELOPER } from '../src/data/api.js'
import type { Actions } from '../src/hooks/use-actions.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { render } from './draw-support.js'
import { refundPlan } from './events-support.js'

const noop = (): void => undefined
const clock: Clock = { now: () => 0, every: () => noop, after: () => noop }
const resolved = (): Promise<void> => Promise.resolve()
const actions: Actions = {
  play: resolved,
  select: resolved,
  answer: resolved,
  freshRead: resolved,
  settle: resolved,
  budget: resolved,
}
const parked = {
  runId: 'run',
  step: 'refund',
  tool: 'issue-refund',
  operationId: 'op1',
  unknown: 'whether issue-refund took effect: it was sent and no answer came back',
}
const held: ViewState = { ...emptyView, runId: 'run', parked: [parked] }

void test('AC-32: each button states its effect, and the screen says the write is never sent again', () => {
  const markup = render(ParkedCard, { parked, onSettle: noop })
  assert.ok(markup.includes('The run goes on from the next step.'))
  assert.ok(markup.includes('The run fails with no fallback, and nothing is sent again.'))
  assert.ok(markup.includes('The guard never sends this write again'))
  assert.ok(markup.includes(parked.unknown))
})

void test('AC-32: the panel shows the parked card for its own run and step only', () => {
  const panel = (state: ViewState, path: string): string =>
    render(SidePanel, { state, path, plan: refundPlan(), actions, clock, dispatch: noop })
  assert.ok(panel(held, 'refund').includes('data-card="parked"'))
  assert.ok(!panel(held, 'reply').includes('data-card="parked"'))
  assert.ok(!panel({ ...held, replay: true }, 'refund').includes('data-card="parked"'))
})

void test('AC-32: a refused or repeated settlement shows the guard sentence', () => {
  const markup = render(ParkedCard, {
    parked,
    refused: 'the operation already has its answer',
    onSettle: noop,
  })
  assert.ok(markup.includes('data-refused="yes"'))
  assert.ok(markup.includes('already has its answer'))
})

void test('FR-47: both buttons are off while a settlement is in flight, and live again after', () => {
  const buttons = (settling: boolean): number =>
    render(ParkedCard, { parked, settling, onSettle: noop }).split('disabled=""').length - 1
  assert.equal(buttons(true), 2)
  assert.equal(buttons(false), 0)
})

void test('AC-32: one press sends one settlement with its operation id and the fixed name', async () => {
  const sent: string[] = []
  const api = createApi((url, init) => {
    sent.push(`${url} ${init?.body as string}`)
    return Promise.resolve(new Response('{"status":"done"}'))
  })
  await api.settle('run', { operationId: 'op1', happened: true })
  assert.deepEqual(sent, [
    `/api/parked/run ${JSON.stringify({ operationId: 'op1', happened: true, by: LOCAL_DEVELOPER })}`,
  ])
})
