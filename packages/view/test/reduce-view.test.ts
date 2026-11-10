import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import {
  canPlay,
  defaultAgent,
  drawnPlan,
  fakesBadge,
  isEmptyState,
  nextSample,
  reduceView,
  type ViewAction,
} from '../src/state/reduce-view.js'
import { liveModels } from '../src/components/Header.js'
import { emptyRun } from '../src/state/run-state.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { made, refundEvents, refundPlan } from './events-support.js'

const plan = refundPlan()
const newer: Plan = { ...plan, title: 'Newer' }
const fold = (actions: readonly ViewAction[], from: ViewState = emptyView): ViewState =>
  actions.reduce(reduceView, from)
const refundLoaded: ViewAction = {
  type: 'plan',
  agent: 'refund',
  plan: { digest: 'd1', plan, samples: [{ id: 't' }] },
}
const loaded: readonly ViewAction[] = [
  {
    type: 'agents',
    agents: [{ agent: 'fraud-check' }, { agent: 'refund' }],
    mode: 'fakes',
    allowRemote: false,
  },
  { type: 'plan', agent: 'fraud-check', plan: { digest: 'f', samples: [] } },
  refundLoaded,
]
const redraw: ViewAction = {
  type: 'plan',
  agent: 'refund',
  plan: { digest: 'd2', plan: newer, samples: [] },
}
const held = () => refundEvents().slice(0, 35)
const select: ViewAction = { type: 'select', runId: 'run', plan, replay: false }
const heldState = (): ViewState =>
  fold([...loaded, select, ...held().map((event) => ({ type: 'event', event }) as const)])

void test('FR-34: the view opens on the agent with a sample, and a choice stands', () => {
  const state = fold(loaded)
  assert.equal(state.agent, 'refund')
  assert.deepEqual(state.plans.refund?.samples, [{ id: 't' }])
  const chosen = reduceView(state, { type: 'chooseAgent', agent: 'fraud-check' })
  assert.equal(chosen.agent, 'fraud-check')
  assert.deepEqual(chosen.plans['fraud-check']?.samples, [])
  assert.equal(reduceView(chosen, refundLoaded).agent, 'fraud-check')
})

void test('FR-34: with no sample anywhere it opens on the first agent, and with no agent on none', () => {
  const state = fold(loaded.slice(0, 2))
  assert.equal(defaultAgent(state), 'fraud-check')
  assert.equal(defaultAgent(emptyView), undefined)
  const none = reduceView(emptyView, {
    type: 'plan',
    agent: 'x',
    plan: { digest: 'd', samples: [] },
  })
  assert.equal(none.agent, undefined)
})

void test('AC-22: a new digest with no run selected redraws', () => {
  const state = fold([...loaded, redraw])
  assert.equal(drawnPlan(state)?.title, 'Newer')
  assert.equal(state.nextPlanReady, false)
})

void test('AC-22: a new digest with a live or held run selected keeps its plan and says the next run gets it', () => {
  const before = heldState()
  const after = reduceView(before, redraw)
  assert.equal(drawnPlan(after)?.title, plan.title)
  assert.equal(after.nextPlanReady, true)
  assert.deepEqual(after.run.approvals, before.run.approvals)
})

void test('AC-22: a new digest with a finished run selected redraws and leaves the run', () => {
  const events = refundEvents().map((event) => ({ type: 'event', event }) as const)
  const after = fold([...loaded, select, ...events, redraw])
  assert.equal(drawnPlan(after)?.title, 'Newer')
  assert.equal(after.runId, undefined)
})

void test('AC-22: a new digest for another agent or an equal digest changes nothing drawn', () => {
  const before = heldState()
  const other = reduceView(before, {
    type: 'plan',
    agent: 'fraud-check',
    plan: { digest: 'zz', samples: [] },
  })
  assert.equal(other.nextPlanReady, false)
  const same = reduceView(before, refundLoaded)
  assert.equal(same.nextPlanReady, false)
})

void test('AC-17: with live models the fakes badge gives way to the live statement', () => {
  const live = fold([
    { type: 'agents', agents: [], mode: 'fakes', allowRemote: false, models: 'live' },
  ])
  assert.equal(fakesBadge(live), false)
  assert.equal(liveModels(live), true)
  assert.equal(liveModels(fold(loaded)), false)
  assert.equal('models' in fold(loaded), false)
})

void test('FR-33: the fakes badge follows the run mode, else the mode the guard reports', () => {
  assert.equal(fakesBadge(fold(loaded)), true)
  const live = fold([{ type: 'agents', agents: [], mode: 'live', allowRemote: false }])
  assert.equal(fakesBadge(live), false)
  const liveRun = reduceView(fold(loaded), {
    type: 'event',
    event: made(1, { type: 'RUN_STARTED', agent: 'a', version: '1', mode: 'live', threadId: 't' }),
  })
  assert.equal(fakesBadge(liveRun), false)
})

void test('AC-23: Play is off while starting and while the selected run goes', () => {
  assert.equal(canPlay(fold(loaded)), true)
  assert.equal(canPlay(reduceView(fold(loaded), { type: 'starting', starting: true })), false)
  assert.equal(canPlay(heldState()), false)
})

void test('FR-48: Play stays on from a replay, moving or ended, since it only leaves it', () => {
  const replaying = fold([{ type: 'select', runId: 'r', replay: true }])
  assert.equal(canPlay(replaying), true)
  const moving = reduceView(replaying, {
    type: 'event',
    event: made(1, { type: 'RUN_STARTED', agent: 'a', version: '1', mode: 'fakes', threadId: 't' }),
  })
  assert.equal(canPlay(moving), true)
  assert.equal(canPlay(reduceView(moving, { type: 'starting', starting: true })), false)
})

void test('FR-53: the empty state is shown once loaded with no run and no sentence', () => {
  assert.equal(isEmptyState(emptyView), false)
  assert.equal(isEmptyState(fold(loaded)), true)
  assert.equal(isEmptyState(fold([...loaded, { type: 'notice', sentence: 'x' }])), false)
  assert.equal(isEmptyState(fold([...loaded, select])), false)
})

void test('FR-44: the panel opens and closes, and closing never touches the run', () => {
  const opened = reduceView(heldState(), { type: 'panel', path: 'largeRefund', focus: true })
  assert.equal(opened.panel, 'largeRefund')
  assert.equal(opened.panelFocus, true)
  assert.equal(reduceView(opened, { type: 'panel', path: 'x' }).panelFocus, false)
  const closed = reduceView(opened, { type: 'panel' })
  assert.equal(closed.panel, undefined)
  assert.equal(closed.run, opened.run)
})

void test('FR-49: explain toggles, and a sub-agent expands and folds in place', () => {
  assert.equal(reduceView(emptyView, { type: 'explain' }).explain, true)
  const open = reduceView(emptyView, { type: 'expand', path: 'fraud' })
  assert.deepEqual(open.expanded, ['fraud'])
  assert.deepEqual(reduceView(open, { type: 'expand', path: 'fraud' }).expanded, [])
})

void test('FR-41: a refusal shows and clears, and answering is tracked', () => {
  const refused = reduceView(emptyView, {
    type: 'answering',
    answering: false,
    refused: 'too high',
  })
  assert.equal(refused.answerRefused, 'too high')
  const again = reduceView(refused, { type: 'answering', answering: true })
  assert.equal(again.answerRefused, undefined)
  assert.equal(again.answering, true)
  const settle = reduceView(emptyView, {
    type: 'settling',
    settling: false,
    refused: 'already settled',
  })
  assert.equal(settle.settleRefused, 'already settled')
  const pressed = reduceView(settle, { type: 'settling', settling: true })
  assert.equal(pressed.settleRefused, undefined)
  assert.equal(pressed.settling, true)
})

void test('FR-37: guard, stream, notices, rows, ticks and deselect are plain state', () => {
  const state = fold([
    { type: 'guard', gone: true },
    { type: 'stream', gone: true },
    { type: 'notice', sentence: 'hello' },
    { type: 'rows', runs: [], approvals: [], parked: [] },
  ])
  assert.equal(state.guardGone, true)
  assert.equal(state.streamGone, true)
  assert.equal(state.notice, 'hello')
  assert.equal(reduceView(state, { type: 'notice' }).notice, undefined)
  const left = reduceView(fold([select]), { type: 'deselect' })
  assert.equal(left.runId, undefined)
  assert.equal(left.replay, false)
})

void test('FR-36: selecting the run already selected keeps its state, so its one stream stays right', () => {
  const finished = fold([select])
  assert.equal(reduceView(finished, select), finished)
  const before = heldState()
  assert.equal(reduceView(before, select).run, before.run)
})

void test('choosing the run watched live once it has finished opens it again as a replay', () => {
  const again = reduceView(heldState(), { ...select, replay: true })
  assert.equal(again.runId, 'run')
  assert.equal(again.replay, true)
  assert.deepEqual(again.run, emptyRun)
  const replaying = reduceView(again, { ...select, replay: true })
  assert.equal(replaying, again)
})

void test('FR-44: selecting the rail entry of a held or parked run reopens its card with focus', () => {
  const again = reduceView(heldState(), select)
  assert.equal(again.panel, 'largeRefund')
  assert.equal(again.panelFocus, true)
  const parked = { runId: 'run', step: 'refund', tool: 't', operationId: 'o', unknown: 'u' }
  const state = fold([select, { type: 'rows', runs: [], approvals: [], parked: [parked] }])
  assert.equal(reduceView(state, select).panel, 'refund')
})

void test('AC-34: explain mode changes no run state, so Play and the hold work the same', () => {
  const before = heldState()
  const after = reduceView(before, { type: 'explain' })
  assert.equal(after.run, before.run)
  assert.equal(canPlay(after), canPlay(before))
})

void test('FR-34: Play steps through the samples by the runs this agent has, then comes round', () => {
  const samples = [{ id: 'first' }, { id: 'second' }]
  const agents = [{ agent: 'a', digest: 'd1' }]
  const plan = { digest: 'd1', samples, plan: refundPlan() } as never
  const at = (count: number) =>
    fold([
      { type: 'agents', agents, mode: 'fakes', allowRemote: false },
      { type: 'plan', agent: 'a', plan },
      {
        type: 'rows',
        runs: Array.from({ length: count }, (_, id) => ({ id: String(id), agent: 'a' })) as never,
        approvals: [],
        parked: [],
      },
    ])
  assert.deepEqual(nextSample(at(0), samples), { id: 'first' })
  assert.deepEqual(nextSample(at(1), samples), { id: 'second' })
  assert.deepEqual(nextSample(at(2), samples), { id: 'first' })
  assert.equal(nextSample(emptyView, []), undefined)
})

void test("FR-34: runs of another agent do not use up this one's samples", () => {
  const plan = {
    digest: 'd1',
    samples: [{ id: 'first' }, { id: 'second' }],
    plan: refundPlan(),
  } as never
  const state = fold([
    { type: 'agents', agents: [{ agent: 'a', digest: 'd1' }], mode: 'fakes', allowRemote: false },
    { type: 'plan', agent: 'a', plan },
    { type: 'rows', runs: [{ id: 'x', agent: 'b' }] as never, approvals: [], parked: [] },
  ])
  assert.deepEqual(nextSample(state, [{ id: 'first' }, { id: 'second' }]), { id: 'first' })
})

void test('FR-63: a declined run takes its sample, so the next Play moves on to the next one', () => {
  const declined = { id: 'x', agent: 'a', state: 'stopped', declined: true }
  const state = fold([
    { type: 'agents', agents: [{ agent: 'a', digest: 'd1' }], mode: 'fakes', allowRemote: false },
    { type: 'plan', agent: 'a', plan: { digest: 'd1', samples: [], plan: refundPlan() } },
    { type: 'rows', runs: [declined] as never, approvals: [], parked: [] },
  ])
  assert.deepEqual(nextSample(state, [{ id: 'first' }, { id: 'second' }]), { id: 'second' })
})
