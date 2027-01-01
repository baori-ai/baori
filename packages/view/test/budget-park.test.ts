import { test } from 'node:test'
import assert from 'node:assert/strict'

import { createElement, Fragment } from 'react'

import { BudgetCard } from '../src/components/panel/card/budget/BudgetCard.js'
import { parkOf } from '../src/state/budget/park.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { render } from './draw-support.js'
import { custom, made, refundPlan, stepRef } from './events-support.js'

const step = { id: 'again', path: 'again', kind: 'ai' }

void test('AC-25: a run parked at its budget waits with the stated sentence, apart from a failed run', () => {
  const run = reduceAll([
    custom(1, 'run.parked', {
      step,
      reason: 'budget',
      sentence:
        'the run has spent 2 EUR of its 2 EUR budget, so step again was not sent to a model',
      envelope: 'run',
      field: 'money',
    }),
  ])
  assert.equal(run.status, 'waiting')
  assert.match(run.sentence ?? '', /spent 2 EUR of its 2 EUR budget/)
})

void test('AC-25: a raise confirms who raised which limit and the run goes on', () => {
  const run = reduceAll([
    custom(1, 'run.parked', { step, reason: 'budget', sentence: 'parked' }),
    custom(2, 'budget.raised', {
      step,
      by: 'sara',
      envelope: 'run',
      field: 'money',
      old: 2,
      new: 5,
    }),
  ])
  assert.equal(run.status, 'running')
  assert.equal(run.sentence, 'sara raised the run money limit from 2 to 5')
})

void test('AC-25: an unknown write still parks the run as before', () => {
  const run = reduceAll([
    custom(1, 'run.parked', { step, reason: 'unknown-write', sentence: 'no answer' }),
  ])
  assert.equal(run.status, 'parked')
})

void test('AC-25: a raise that names nobody still reads as a sentence about the run money limit', () => {
  const run = reduceAll([custom(1, 'budget.raised', { step, old: 1, new: 2 })])
  assert.equal(run.sentence, 'someone raised the run money limit from 1 to 2')
})

const noop = (): void => undefined
const euros = (amount: number) => ({ money: { amount, currency: 'EUR' } })
const park = (more: object = {}) => ({
  step: stepRef('type', 'ai'),
  reason: 'budget',
  sentence: 'the run has spent 2 EUR of its 2 EUR budget',
  envelope: 'run',
  field: 'money',
  runTotal: euros(2),
  budget: euros(2),
  most: euros(10),
  ...more,
})
const card = (more: object = {}, settling = false): string =>
  render(BudgetCard, {
    park: parkOf(park(more)),
    live: true,
    settling,
    onRaise: noop,
    onFinish: noop,
    onStop: noop,
  })
const button = (markup: string, word: string): string =>
  new RegExp(`<button[^>]*data-budget="${word}"[^>]*>`).exec(markup)?.[0] ?? ''

void test('AC-68: the card says the spend, the limit, the most and what the guard said the items left cost', () => {
  const known = { cost: euros(1.8), itemsFinished: 10, itemsLeft: 90 }
  const markup = card({ estimate: known })
  assert.match(markup, /2 EUR spent of its 2 EUR limit\./)
  assert.match(markup, /This agent allows at most 10 EUR\./)
  assert.match(
    markup,
    />About 1\.8 EUR more for the 90 items left, going by the 10 items finished\.</,
  )
  assert.match(
    card({ estimate: { cost: euros(7), itemsFinished: 1, itemsLeft: 1 } }),
    /About 7 EUR more for the 1 item left, going by the 1 item finished\./,
  )
  assert.match(
    card({ estimate: { cost: euros(1.2) } }),
    /The step that did not fit could cost up to 1\.2 EUR\./,
  )
})

void test('AC-68: an estimate nobody knows says why and shows no amount, and an older event says nothing', () => {
  const said = (why?: string): string =>
    /data-estimate="yes">([^<]*)</.exec(card({ estimate: 'unknown', estimateUnknown: why }))?.[1] ??
    ''
  assert.equal(
    said('no-total'),
    'What the rest costs is unknown: nobody has said how many items are left.',
  )
  assert.equal(
    said('nothing-finished'),
    'What the rest costs is unknown: no item has finished yet.',
  )
  assert.equal(
    said('no-cost'),
    'What the rest costs is unknown: the cost of the work so far is not known.',
  )
  assert.equal(said(), 'What the rest costs is unknown.')
  assert.equal(said('constructor'), 'What the rest costs is unknown.')
  assert.ok(
    card({ estimate: { cost: {}, itemsLeft: 9 } }).includes('What the rest costs is unknown.'),
  )
  assert.ok(!card().includes('data-estimate'))
})

const started = made(1, { type: 'RUN_STARTED', agent: 'refund', version: '1', mode: 'live' })
const parkedAt = (seq: number) => custom(seq, 'run.parked', park({ estimate: 'unknown' }))
const allowedAt = (seq: number) =>
  custom(seq, 'budget.finish_allowed', {
    step: stepRef('type', 'ai'),
    by: 'sara',
    envelope: 'run',
    field: 'money',
  })
const endedAt = (seq: number) =>
  custom(seq, 'budget.stopped', {
    step: stepRef('type', 'ai'),
    by: 'sara',
    reason: 'sara let step type finish at the budget, so the run stopped after it',
  })

const stoppedAt = (seq: number) =>
  custom(seq, 'budget.stopped', { step: stepRef('type', 'ai'), by: 'omar', reason: 'stopped' })
const shown = (budget: ReturnType<typeof reduceAll>['budget']): string =>
  budget === undefined
    ? ''
    : render(BudgetCard, { park: budget, live: true, onRaise: noop, onFinish: noop, onStop: noop })

void test('AC-31: a stop that waits for the word on a sent write says so until the run has stopped', () => {
  const waiting = [
    started,
    parkedAt(2),
    stoppedAt(3),
    custom(4, 'run.parked', { step, reason: 'unknown-write', sentence: 'no answer came back' }),
  ]
  const ended = [...waiting, made(5, { type: 'RUN_FINISHED', outcome: 'stopped' })]
  const words =
    'Omar asked to stop the run at its run budget. It stops once a person says what became of the write that was sent.'
  const cardOf = (events: Parameters<typeof reduceAll>[0]): string =>
    shown(reduceAll(events).budget)
  assert.equal(reduceAll(waiting).status, 'parked')
  assert.ok(cardOf(waiting).includes(`data-landed="stopping">${words}<`), cardOf(waiting))
  assert.match(cardOf(ended), /data-landed="stopped">Omar stopped the run at its run budget\.</)
  for (const events of [waiting, ended]) {
    const { beats } = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
    const answer = beats.find(({ kind }) => kind === 'raised')
    assert.equal(answer?.caption, words)
    assert.deepEqual(
      answer.stamps.map(({ text }) => text),
      ['stop asked by Omar'],
    )
  }
  const other = custom(4, 'run.parked', { step, reason: 'version-unavailable', sentence: 'gone' })
  assert.match(cardOf([started, parkedAt(2), stoppedAt(3), other]), /data-landed="stopped"/)
})

void test('AC-68: the story beat, the receipt and the card say who let the step finish', () => {
  const events = [
    started,
    parkedAt(2),
    allowedAt(3),
    endedAt(4),
    made(5, { type: 'RUN_FINISHED', outcome: 'stopped' }),
  ]
  const story = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
  const said = story.beats.filter(({ kind }) => kind === 'raised').map(({ caption }) => caption)
  assert.match(said.join(' '), /Sara let this step finish\. The run ends after it\./)
  assert.match(said.join(' '), /Sara let only that step finish, so the run stopped after it\./)
  assert.match(
    story.beats.map(({ caption }) => caption).join(' '),
    /What the rest costs is unknown\./,
  )
  const row = story.receipt.rows.find(({ label }) => label === 'Budget')
  assert.equal(row?.text, 'one step let finish · Sara; stopped after that step')
  const allowed = reduceAll([started, parkedAt(2), allowedAt(3)])
  assert.equal(allowed.status, 'running')
  assert.match(shown(allowed.budget), /role="status" data-landed="finishing">Sara let this step/)
  assert.match(shown(reduceAll(events).budget), /data-landed="stopped">Sara let only that step/)
})

void test('AC-68: a finish that names nobody is no answer, and the run still goes on', () => {
  const run = reduceAll([started, parkedAt(2), custom(3, 'budget.finish_allowed', { step })])
  assert.equal(run.budget?.answer, undefined)
  assert.equal(run.sentence, 'someone let the parked step finish, and the run ends after it')
})

void test('AC-69: the three answers stand in order, each tied to what it does, and all wait while one settles', () => {
  const markup = card()
  const order = [...markup.matchAll(/data-budget="(\w+)"/g)].map(([, word = '']) => word)
  assert.deepEqual(order, ['raise', 'finish', 'stop'])
  for (const word of order) {
    const said = /aria-describedby="([^"]+)"/u.exec(button(markup, word))?.[1] ?? 'none'
    assert.ok(markup.includes(`<p id="${said}"`), word)
    assert.ok(button(card({}, true), word).includes('disabled=""'))
  }
  assert.match(markup, />Finish this step, then stop<\/button>/)
  assert.match(markup, /Only this step runs, up to 10 EUR in all\. Then the run ends/)
  assert.match(card({ most: undefined }), /Only this step runs\. Then the run ends/)
})

void test('AC-69: two cards on one page tie each button to its own words', () => {
  const one = {
    park: parkOf(park()),
    live: true,
    onRaise: noop,
    onFinish: noop,
    onStop: noop,
  }
  const both = () =>
    createElement(Fragment, null, createElement(BudgetCard, one), createElement(BudgetCard, one))
  const markup = render(both, {})
  const ids = [...markup.matchAll(/<p id="([^"]+)"/gu)].map(([, id]) => id)
  const said = [...markup.matchAll(/aria-describedby="([^"]+)"/gu)].map(([, id]) => id)
  assert.equal(new Set(ids).size, 6)
  assert.deepEqual(said, ids)
})

void test('AC-69: with the most spent, Finish is disabled and says why, and the other answers stay', () => {
  const markup = card({ runTotal: euros(10) })
  assert.ok(button(markup, 'finish').includes('disabled=""'))
  assert.match(
    markup,
    /data-finish-problem="yes"> Nothing is left for this step: 10 EUR is spent, and this agent allows at most 10 EUR\./,
  )
  assert.ok(!button(markup, 'raise').includes('disabled'))
  assert.ok(!button(markup, 'stop').includes('disabled'))
})
