import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BudgetCard } from '../src/components/panel/card/budget/BudgetCard.js'
import { SidePanel } from '../src/components/panel/SidePanel.js'
import { createApi, LOCAL_DEVELOPER } from '../src/data/api.js'
import type { Clock } from '../src/data/clock.js'
import type { Actions } from '../src/hooks/use-actions.js'
import {
  fieldAmount,
  landedWords,
  parkOf,
  raiseProblem,
  reachedWords,
  waitingPark,
  type BudgetPark,
} from '../src/state/budget/park.js'
import { budget, budgetAnswers, raised } from '../src/state/budget/captions.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { render } from './draw-support.js'
import { custom, made, refundPlan, stepRef } from './events-support.js'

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
const step = stepRef('type', 'ai')
const euros = (amount: number) => ({ money: { amount, currency: 'EUR' } })
const parkedAt = (seq: number) =>
  custom(seq, 'run.parked', {
    step,
    reason: 'budget',
    sentence: 'the run has spent 2 EUR of its 2 EUR budget, so step type was not sent to a model',
    envelope: 'run',
    field: 'money',
    runTotal: euros(2),
    budget: euros(2),
    most: euros(10),
  })
const raisedAt = (seq: number) =>
  custom(seq, 'budget.raised', {
    step,
    by: 'sara',
    envelope: 'run',
    field: 'money',
    old: 2,
    new: 5,
  })
const stoppedAt = (seq: number) =>
  custom(seq, 'budget.stopped', { step, by: 'omar', reason: 'stopped at the budget by omar' })
const started = made(1, { type: 'RUN_STARTED', agent: 'refund', version: '1', mode: 'live' })
const stepStarted = made(2, { type: 'STEP_STARTED', step })

const park: BudgetPark = parkOf(
  (parkedAt(3) as unknown as { value: Record<string, unknown> }).value,
)
const card = (props: Partial<Parameters<typeof BudgetCard>[0]> = {}): string =>
  render(BudgetCard, { park, live: true, onRaise: noop, onFinish: noop, onStop: noop, ...props })

void test('AC-24: an empty, non-number or not-higher limit gives a plain message under the field', () => {
  assert.equal(raiseProblem('', park), 'Enter the new limit.')
  assert.equal(raiseProblem('lots', park), 'The new limit must be a number, such as 5.')
  assert.equal(raiseProblem('2', park), 'The new limit must be above the 2 EUR spent so far.')
  assert.equal(
    raiseProblem('11', park),
    'The new limit can be at most 10 EUR, the highest this agent allows.',
  )
  assert.equal(raiseProblem(' 5 ', park), undefined)
  const markup = card({ typed: '2', tried: true })
  assert.match(
    markup,
    /data-problem="yes"[^>]*>The new limit must be above the 2 EUR spent so far\./,
  )
  assert.match(markup, /aria-invalid="true"/)
  assert.match(markup, /aria-describedby="budget-raise-problem"/)
  assert.ok(!card({ typed: '2' }).includes('data-problem'), 'no message before a raise is tried')
})

void test('AC-24: both actions are buttons in the tab order, with the field labelled, and focus shows', async () => {
  const markup = card()
  assert.match(markup, /<label for="budget-raise">New run money limit<\/label>/)
  assert.match(
    markup,
    /<button type="button"[^>]*data-budget="raise"[^>]*>Raise the limit<\/button>/,
  )
  assert.match(markup, /<button type="button"[^>]*data-budget="stop"[^>]*>Stop the run<\/button>/)
  assert.ok(!markup.includes('tabindex="-1"'))
  const { readFile } = await import('node:fs/promises')
  const base = await readFile(new URL('../src/styles/base.css', import.meta.url), 'utf8')
  assert.match(
    base,
    /:focus-visible \{\n {2}outline: var\(--focus-width\) solid var\(--color-focus\)/,
  )
})

void test('AC-25: the card names the budget reached, the spend and the limit, then confirms what landed', () => {
  assert.equal(
    reachedWords(park),
    'The run money budget is reached: 2 EUR spent of its 2 EUR limit.',
  )
  assert.ok(card().includes(reachedWords(park)))
  const raised = reduceAll([started, stepStarted, parkedAt(3), raisedAt(4)]).budget
  assert.ok(raised?.answer !== undefined)
  assert.equal(
    landedWords(raised, raised.answer),
    'Sara raised the run money limit from 2 EUR to 5 EUR. The run goes on.',
  )
  const landed = card({ park: raised })
  assert.match(landed, /role="status" data-landed="raised"/)
  assert.ok(!landed.includes('data-budget="raise"'), 'no actions once answered')
  const stopped = reduceAll([started, stepStarted, parkedAt(3), stoppedAt(4)]).budget
  assert.ok(stopped?.answer !== undefined)
  assert.equal(landedWords(stopped, stopped.answer), 'Omar stopped the run at its run budget.')
  assert.match(card({ park: stopped }), /data-landed="stopped"/)
})

void test('AC-25: a refusal such as a run that moved on shows on the open card, and the actions wait', () => {
  const markup = card({ refused: 'the run already moved on', settling: true })
  assert.match(markup, /data-refused="yes">the run already moved on/)
  assert.equal(markup.split('disabled=""').length - 1, 3)
})

void test('AC-25: a replay shows the wait without actions; tokens are counted when the budget is tokens', () => {
  assert.match(card({ live: false }), /data-waiting="budget"/)
  assert.ok(!card({ live: false }).includes('data-budget'))
  assert.equal(fieldAmount({ tokensIn: 3, tokensOut: 4 }, 'tokens'), 7)
  assert.equal(fieldAmount({ tokens: 9 }, 'tokens'), 9)
  assert.equal(fieldAmount({}, 'tokens'), undefined)
  const tokens = parkOf({
    step,
    reason: 'budget',
    envelope: 'month',
    field: 'tokens',
    runTotal: { tokensIn: 10 },
  })
  assert.equal(reachedWords(tokens), 'The month tokens budget is reached: 10 tokens spent.')
  assert.equal(
    raiseProblem('10', tokens),
    'The new limit must be above the 10 tokens spent so far.',
  )
  assert.equal(waitingPark(undefined), undefined)
  assert.equal(waitingPark({ ...park, answer: { by: 'x', stopped: true } })?.answer, undefined)
})

void test('AC-25: the side panel shows the budget card on the parked step of its own run only', () => {
  const state: ViewState = {
    ...emptyView,
    runId: 'run_x',
    run: reduceAll([started, stepStarted, parkedAt(3)]),
  }
  const panel = (held: ViewState, path: string): string =>
    render(SidePanel, { state: held, path, plan: refundPlan(), actions, clock, dispatch: noop })
  assert.ok(panel(state, 'type').includes('data-card="budget"'))
  assert.ok(!panel(state, 'order').includes('data-card="budget"'))
  assert.ok(panel(state, 'type').includes('data-budget="raise"'))
  assert.ok(!panel({ ...state, replay: true }, 'type').includes('data-budget="raise"'))
})

void test('AC-25: a raise, a finish and a stop post the word to the run budget endpoint as the local developer', async () => {
  const posts: { url: string; body: unknown }[] = []
  const api = createApi((url, init) => {
    posts.push({ url, body: JSON.parse(init?.body as string) })
    return Promise.resolve(new Response('{}', { status: 200 }))
  })
  await api.budget('run 1', { raise: 5 })
  await api.budget('run 1', { finish: true })
  await api.budget('run 1', { stop: true })
  assert.deepEqual(posts, [
    { url: '/api/runs/run%201/budget', body: { raise: 5, by: LOCAL_DEVELOPER } },
    { url: '/api/runs/run%201/budget', body: { finish: true, by: LOCAL_DEVELOPER } },
    { url: '/api/runs/run%201/budget', body: { stop: true, by: LOCAL_DEVELOPER } },
  ])
})

void test('FR-29: a replay shows the budget wait as a beat with the recorded answer landing, named on the receipt', () => {
  const finished = made(6, { type: 'RUN_FINISHED', outcome: 'completed' })
  const story = buildStory(
    refundPlan(),
    [started, stepStarted, parkedAt(3), raisedAt(4), finished],
    {
      pace: PACES.normal,
      reduced: false,
    },
  )
  const kinds = story.beats.map(({ kind }) => kind)
  assert.ok(kinds.includes('budget') && kinds.includes('raised'))
  const wait = story.beats.find(({ kind }) => kind === 'budget')
  const landed = story.beats.find(({ kind }) => kind === 'raised')
  assert.ok(wait !== undefined && landed !== undefined)
  assert.equal(wait.chapter, 'Decide')
  assert.match(
    wait.caption,
    /^The run money budget is reached: 2 EUR spent of its 2 EUR limit\. The run waits/,
  )
  assert.equal(
    landed.caption,
    'Sara raised the run money limit from 2 EUR to 5 EUR. The run goes on.',
  )
  assert.deepEqual(
    landed.stamps.map(({ text }) => text),
    ['limit raised to 5 EUR · Sara'],
  )
  assert.ok(
    story.receipt.rows.some(
      ({ label, text }) => label === 'Budget' && text === 'limit raised to 5 EUR · Sara',
    ),
  )
  const stopped = buildStory(refundPlan(), [started, stepStarted, parkedAt(3), stoppedAt(4)], {
    pace: PACES.normal,
    reduced: false,
  })
  assert.deepEqual(
    stopped.beats.at(-1)?.stamps.map(({ text }) => text),
    ['stopped by Omar'],
  )
  const unknown = buildStory(refundPlan(), [started, custom(2, 'budget.stopped', { step })], {
    pace: PACES.normal,
    reduced: false,
  })
  assert.ok(!unknown.beats.some(({ kind }) => kind === 'raised'))
  const write = buildStory(
    refundPlan(),
    [started, custom(2, 'run.parked', { step, reason: 'unknown-write', sentence: 'no answer' })],
    {
      pace: PACES.normal,
      reduced: false,
    },
  )
  assert.ok(!write.beats.some(({ kind }) => kind === 'budget'))
})

void test('AC-25: an answer with no park, or a stop that names nobody, leaves the budget as it was', () => {
  assert.equal(reduceAll([started, raisedAt(2)]).budget, undefined)
  const held = reduceAll([started, parkedAt(2), custom(3, 'budget.stopped', { step })]).budget
  assert.equal(held?.answer, undefined)
  const bare = reduceAll([custom(1, 'run.parked', { reason: 'budget' })])
  assert.equal(bare.sentence, '')
  assert.deepEqual(bare.budget, {
    path: '',
    envelope: 'run',
    field: 'money',
    spent: 0,
    sentence: '',
  })
})

void test('FR-29: the budget captions read only the events of their own beats', () => {
  const events = [
    started,
    stepStarted,
    parkedAt(3),
    raisedAt(4),
    stoppedAt(5),
    custom(6, 'budget.stopped', { step }),
  ]
  const context = { plan: refundPlan(), events, run: reduceAll(events) }
  const beat = { kind: 'raised' as const, focus: 'type', from: 3, to: 6 }
  assert.deepEqual(
    budgetAnswers(context, beat).map(({ by, stopped }) => [by, stopped]),
    [
      ['sara', false],
      ['omar', true],
    ],
  )
  const others = [
    started,
    custom(2, 'run.parked', { step, reason: 'unknown-write', sentence: 'no answer' }),
  ]
  const none = { plan: refundPlan(), events: others, run: reduceAll(others) }
  assert.match(
    budget(none, { kind: 'budget', focus: 'type', from: 0, to: 2 }),
    /^The run money budget is reached: 0 spent\./,
  )
  assert.equal(raised(none, { kind: 'raised', focus: 'type', from: 0, to: 2 }), '')
})
