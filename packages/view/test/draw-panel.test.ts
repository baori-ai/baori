import assert from 'node:assert/strict'
import { test } from 'node:test'

import { AnsweredCard } from '../src/components/panel/card/AnsweredCard.js'
import { ApprovalCard } from '../src/components/panel/card/ApprovalCard.js'
import { boundWrite, findStep } from '../src/diagram/plan-steps.js'
import { Countdown } from '../src/components/panel/card/Countdown.js'
import { SidePanel } from '../src/components/panel/SidePanel.js'
import { StepDetail } from '../src/components/panel/detail/StepDetail.js'
import type { Clock } from '../src/data/clock.js'
import type { Actions } from '../src/hooks/use-actions.js'
import { reduceAll } from '../src/state/reduce-run.js'
import type { ApprovalState } from '../src/state/run-state.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { render } from './draw-support.js'
import {
  approvalOf,
  custom,
  made,
  refundEvents,
  refundPlan,
  stepOf,
  stepRef,
} from './events-support.js'

const noop = (): void => undefined
const clock: Clock = { now: () => 1000, every: () => noop, after: () => noop }
const resolved = (): Promise<void> => Promise.resolve()
const actions: Actions = {
  play: resolved,
  select: resolved,
  answer: resolved,
  freshRead: resolved,
  settle: resolved,
  budget: resolved,
}
const plan = refundPlan()
const held = reduceAll(refundEvents().slice(0, 35))
const done = reduceAll(refundEvents())

const panel = (state: ViewState, path: string) =>
  render(SidePanel, { state, path, plan, actions, clock, dispatch: noop })

const heldApproval = (): ApprovalState => {
  const found = approvalOf(held, 'largeRefund')
  assert.ok(found !== undefined)
  return found
}

const card = (extra: object = {}) =>
  render(ApprovalCard, {
    approval: heldApproval(),
    answering: false,
    takeFocus: false,
    clock,
    onAnswer: noop,
    onFreshRead: noop,
    ...extra,
  })

void test('AC-46: the panel shows branch, fallback, tries, reads marker, outcome unknown and an absent input', () => {
  const run = reduceAll([
    made(1, {
      type: 'STEP_STARTED',
      stepName: 's',
      step: { ...stepRef('s'), attempt: 2 },
      reads: ['a'],
      readsPartial: true,
    }),
    custom(2, 'fallback.used', { step: stepRef('s'), fallback: stepRef('s.other') }),
    custom(3, 'run.parked', { step: stepRef('s'), reason: 'unknown-write', sentence: 'no answer' }),
  ])
  const markup = render(StepDetail, { state: stepOf(run, 's') as never })
  assert.ok(markup.includes('Reads, which may be incomplete'))
  assert.ok(markup.includes('s.other'))
  assert.ok(markup.includes('Tries'))
  assert.ok(markup.includes('outcome unknown, reconciling'))
  assert.ok(markup.includes('The stream carried no input for this step.'))
})

void test('AC-46: an ai step shows its model and prompt file path from the plan', () => {
  const step = findStep(plan.steps, 'type')
  const markup = render(StepDetail, { step: step as never, state: stepOf(done, 'type') as never })
  assert.ok(markup.includes('cheap'))
  assert.ok(markup.includes('prompts/classify-ticket.md'))
  const bare = render(StepDetail, { step: { id: 'x', kind: 'ai' } as never })
  assert.ok(bare.includes('no model named'))
  assert.ok(bare.includes('no prompt file named'))
})

void test('FR-32: input, output and a failed sentence draw as text, and a step not run says so', () => {
  const order = stepOf(done, 'lookups.order')
  const markup = render(StepDetail, { state: order as never })
  assert.ok(markup.includes('1042'))
  assert.ok(markup.includes('Output'))
  assert.ok(render(StepDetail, {}).includes('not run'))
  const failed = reduceAll([
    made(1, {
      type: 'STEP_FINISHED',
      stepName: 's',
      step: stepRef('s'),
      status: 'failed',
      error: '<b>bad</b>',
    }),
  ])
  const said = render(StepDetail, { state: stepOf(failed, 's') as never })
  assert.ok(said.includes('&lt;b&gt;bad&lt;/b&gt;'))
})

void test('FR-39: the card shows what will change, proposed values, a change field and the deadline', () => {
  const state: ViewState = {
    ...emptyView,
    run: held,
    approvals: [{ id: 'apr_01JX3K1', runId: 'r', path: 'largeRefund', revision: 1 }],
  }
  const markup = panel(state, 'largeRefund')
  assert.ok(markup.includes('data-card="approval"'))
  assert.ok(markup.includes('Issue the refund'))
  assert.ok(markup.includes('Nadia Verhoeven'))
  assert.ok(markup.includes('id="change-amount"'))
  assert.ok(markup.includes('value="140"'))
  assert.ok(markup.includes('data-countdown="yes"'))
  assert.ok(markup.includes('when order total is over 100'))
  assert.ok(!markup.includes('<input name'))
})

void test('FR-40: Approve waits for the revision to be read, and the one name field asks for the approvers name', () => {
  assert.ok(card().includes('disabled'))
  const ready = card({ pending: { id: 'a', runId: 'r', path: 'p', revision: 3 } })
  assert.ok(!ready.includes('disabled'))
  assert.deepEqual(
    [...ready.matchAll(/<input[^>]* id="([^"]+)"/g)].map(([, id]) => id),
    ['change-amount', 'answer-comment', 'answer-by'],
  )
})

void test('AC-24: the guard own sentence shows under the field with a fresh read offered', () => {
  const markup = card({
    refused: 'a change must keep a number between zero and what was proposed',
    pending: { id: 'a', runId: 'r', path: 'p', revision: 3 },
  })
  assert.ok(markup.includes('data-refused="yes"'))
  assert.ok(markup.includes('a change must keep a number'))
  assert.ok(markup.includes('Read the values again'))
})

void test('AC-6: a countdown reads open before the deadline and past it at it, from the clock passed in', () => {
  const approval = { ...heldApproval(), expiresAt: 2000 }
  assert.ok(render(Countdown, { approval, clock }).includes('left'))
  assert.ok(
    render(Countdown, { approval: { ...approval, expiresAt: 1000 }, clock }).includes(
      'past its deadline',
    ),
  )
  const none: ApprovalState = {
    path: 'p',
    status: 'pending',
    approvers: [],
    count: 1,
    shows: {},
    proposed: {},
    canChange: [],
    bound: false,
    notes: [],
  }
  assert.equal(render(Countdown, { approval: none, clock }), '')
})

void test('AC-2: after the answer proposed and approved show side by side, the name as wording only', () => {
  const markup = panel({ ...emptyView, run: done }, 'largeRefund')
  assert.ok(markup.includes('data-card="answered"'))
  assert.ok(markup.includes('data-proposed="amount"'))
  assert.ok(markup.includes('>140<'))
  assert.ok(markup.includes('>120<'))
  assert.ok(markup.includes('Named in the answer, not verified'))
  assert.ok(markup.includes('Partial refund'))
})

void test('FR-48: a replay has a read-only card with no answer controls', () => {
  const markup = panel({ ...emptyView, run: held, replay: true }, 'largeRefund')
  assert.ok(markup.includes('Waiting for an answer'))
  assert.ok(!markup.includes('class="approve"'))
})

void test('AC-25: an expired approval shows the event sentence and Approve is disabled', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { approvalId: 'a', step: stepRef('s', 'approval') }),
    custom(2, 'approval.expired', { approvalId: 'a', reason: 'no approval within 2 days' }),
  ])
  const markup = panel({ ...emptyView, run }, 's')
  assert.ok(markup.includes('Past its deadline'))
  assert.ok(markup.includes('no approval within 2 days'))
  assert.match(markup, /class="approve" disabled/)
})

void test('FR-32: the output panel shows the output or says there is none yet, and a path with no plan draws', () => {
  assert.ok(
    panel({ ...emptyView, run: done }, 'output').includes('re_8Qz') ||
      panel({ ...emptyView, run: done }, 'output').includes('refunded'),
  )
  assert.ok(panel(emptyView, 'output').includes('no output yet'))
  const bare = render(SidePanel, { state: emptyView, path: 'nope', actions, clock, dispatch: noop })
  assert.ok(bare.includes('nope'))
})

void test('FR-45: an approved card beside a run that then failed does not read as a success', () => {
  const approval = {
    path: 'largeRefund',
    status: 'approved',
    approvers: [],
    count: 1,
    shows: {},
    proposed: {},
    canChange: [],
    bound: false,
    notes: [],
  } as const
  const failed = render(AnsweredCard, { approval, runEnded: 'already done once for order A-1001' })
  assert.ok(!failed.includes('card-title-done'))
  assert.match(failed, /did not finish after this answer: already done once for order A-1001/)
  assert.ok(render(AnsweredCard, { approval }).includes('card-title-done'))
})

void test('AC-55: the held card names the write the plan binds, with its lock and tool', () => {
  const state = {
    ...emptyView,
    run: held,
    approvals: [{ id: 'apr_01JX3K1', runId: 'r', path: 'largeRefund', revision: 1 }],
  }
  const markup = panel(state, 'largeRefund')
  assert.match(markup, /data-bound-write="issue-refund"/)
  assert.match(markup, /Issue the refund/)
  assert.match(markup, /bound-lock/)
})

void test('AC-55: with no plan the event binds gives its title only, and with neither nothing is named', () => {
  const titled = { path: 'refund', title: 'Issue it' }
  assert.deepEqual(boundWrite(undefined, undefined, titled), { title: 'Issue it' })
  assert.equal(boundWrite(undefined, undefined, { path: 'refund' }), undefined)
  assert.equal(boundWrite(plan, findStep(plan.steps, 'type'), undefined), undefined)
  assert.equal(boundWrite(plan, undefined, { path: 'nowhere' }), undefined)
})

void test('AC-55: the event binds finds the plan step, and a bound step that is no tool has no tool name', () => {
  assert.deepEqual(boundWrite(plan, undefined, { path: 'refund' }), {
    title: 'Issue the refund, 2 tries, or queue a manual refund',
    tool: 'issue-refund',
  })
  assert.deepEqual(boundWrite(plan, undefined, { path: 'wait' }), { title: 'Wait 10 minutes' })
})
