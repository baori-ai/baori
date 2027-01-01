import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event, Plan, Step } from '@baori/contract'

import { creditsCaption, designedIn, numberWord } from '../src/state/story/frame/frame-captions.js'
import { frameOf } from '../src/state/story/frame/frames.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { made, refundEvents, refundPlan, stepRef } from './events-support.js'
import { begin, custom, end, finished, planOf, started, without } from './story-support.js'

const normal = { pace: PACES.normal, reduced: false }
const kinds = (plan: Plan, events: readonly Event[]): readonly string[] =>
  buildStory(plan, events, normal).beats.map(({ kind }) => kind)

const bare = (): Plan => without(refundPlan(), 'manifest')

const failed = (seq: number): Event => made(seq, { type: 'RUN_ERROR', message: 'broke' })

void test('AC-16: a run with no end has the title first and no credits', () => {
  assert.deepEqual(kinds(refundPlan(), [started()]), ['title', 'enter'])
  const parked = [
    started(),
    begin(2, 'refund'),
    custom(3, 'run.parked', {
      step: stepRef('refund'),
      reason: 'unknown-write',
      sentence: 'no answer',
    }),
  ]
  const told = kinds(refundPlan(), parked)
  assert.equal(told[0], 'title')
  assert.ok(!told.includes('credits'))
  assert.deepEqual(kinds(refundPlan(), []), ['title'])
})

void test('AC-17: a completed, a stopped and a failed run all end on the credits', () => {
  const runs = [
    refundEvents(),
    [started(), begin(2, 'type', 'ai'), finished(3, { outcome: 'stopped', stoppedBy: 'type' })],
    [started(), begin(2, 'type', 'ai'), failed(3)],
  ]
  for (const events of runs) {
    const story = buildStory(refundPlan(), events, normal)
    assert.equal(story.beats[0]?.kind, 'title')
    assert.equal(story.beats.at(-1)?.kind, 'credits')
    assert.equal(story.beats.at(-1)?.chapter, 'Credits')
    assert.equal(story.beats.filter(({ kind }) => kind === 'credits').length, 1)
  }
})

void test('AC-18: a plan with no manifest keeps both frames and says nothing empty', () => {
  const story = buildStory(bare(), refundEvents(), normal)
  assert.equal(story.beats[0]?.caption, 'Refund.')
  assert.equal(story.beats[0].chapter, 'Title')
  assert.equal(story.beats.at(-1)?.kind, 'credits')
  assert.equal(story.beats.at(-1)?.caption, 'Built by Refund.')
  for (const { caption } of story.beats) {
    assert.doesNotMatch(caption, /undefined|\.\s*\.|the {2}team|^\s|\s$/)
  }
  const untitled = without(bare(), 'title')
  assert.equal(buildStory(untitled, [], normal).beats[0]?.caption, 'refund.')
  const empty = { ...refundPlan(), manifest: { job: ' ', owner: { team: '' } } }
  assert.equal(buildStory(empty, [], normal).beats[0]?.caption, 'Refund.')
})

const promised = (steps: Step[], owner?: { team?: string }): Plan => ({
  ...planOf(...steps),
  manifest: { job: 'Do it.', ...(owner === undefined ? {} : { owner }) },
})
const gate = (id: string): Step =>
  ({ id, kind: 'gate', condition: { reads: [], label: id } }) as unknown as Step

void test('AC-19: AC-30: AC-31: AC-70: the credits caption says only who built it, in the card’s own words', () => {
  assert.equal(creditsCaption(promised([gate('a')])), 'Built by Refund.')
  assert.equal(creditsCaption(promised([], { team: 'support' })), 'Built by the support team.')
  assert.equal(
    creditsCaption(promised([gate('a')], { team: 'support' })),
    'Built by the support team.',
  )
  assert.equal(creditsCaption(refundPlan()), 'Built by the support team.')
  for (const plan of [
    promised([]),
    promised([gate('a')], { team: 'support' }),
    bare(),
    refundPlan(),
  ]) {
    assert.doesNotMatch(creditsCaption(plan), /Built with Baori|Baori|check|fallback/)
  }
})

const tool = (id: string, extra: object = {}): Step =>
  ({ id, kind: 'tool', tool: id, access: 'write', ...extra }) as unknown as Step
const approval = (id: string): Step =>
  ({ id, kind: 'approval', approvers: ['lead'], via: { email: true } }) as unknown as Step
const inner = { plan: 1, agent: 'fraud', version: '1.0.0', title: 'Fraud check' }
const agent = (id: string): Step =>
  ({
    id,
    kind: 'agent',
    agent: 'fraud',
    plan: { ...inner, steps: [approval('deep'), gate('deeper'), tool('deepest')] },
  }) as unknown as Step

void test('AC-20: designedIn counts each feature in words, from one to six, then digits', () => {
  assert.deepEqual(designedIn(refundPlan()), [
    'a fraud check',
    'two approvals',
    'two checks',
    'a guarded refund',
    'two fallbacks',
  ])
  assert.deepEqual(designedIn(planOf(approval('a'), gate('b'), tool('issueRefund'))), [
    'an approval',
    'one check',
    'a guarded issue refund',
  ])
  const fallback = tool('pay', { orUse: tool('payLater') })
  assert.deepEqual(designedIn(planOf(agent('fraud'), fallback, tool('note'))), [
    'a fraud check',
    'two guarded writes',
    'a fallback',
  ])
  const group = { id: 'both', kind: 'parallel', steps: [approval('x'), approval('y')] }
  assert.deepEqual(designedIn(planOf(group as unknown as Step, fallback, fallback)), [
    'two approvals',
    'two guarded writes',
    'two fallbacks',
  ])
  const seven = Array.from({ length: 7 }, (_, at) => gate(`g${String(at)}`))
  assert.deepEqual(designedIn(planOf(...seven)), ['7 checks'])
  assert.deepEqual([1, 2, 3, 4, 5, 6, 7, 12].map(numberWord), [
    'one',
    'two',
    'three',
    'four',
    'five',
    'six',
    '7',
    '12',
  ])
  assert.deepEqual(designedIn(planOf()), [])
})

void test('AC-21: in real time the frames keep their story time and the finish keeps its own parts', () => {
  const real = buildStory(refundPlan(), refundEvents(), { ...normal, real: true })
  const title = real.beats[0]
  const credits = real.beats.at(-1)
  const finish = real.beats.at(-2)
  assert.deepEqual(title && [title.start, title.travel, title.duration], [0, 0, 6500])
  assert.deepEqual(credits && [credits.travel, credits.duration], [0, 7500])
  assert.equal(finish?.kind, 'finish')
  assert.equal(finish.duration, 900 + 6000)
  assert.equal(real.beats[1]?.start, 6500)
})

void test('AC-22: under reduced motion the frames keep 6500 and 7500 ms with no travel', () => {
  for (const real of [false, true]) {
    const still = buildStory(refundPlan(), refundEvents(), { ...normal, reduced: true, real })
    const frames = still.beats.filter(({ kind }) => kind === 'title' || kind === 'credits')
    assert.deepEqual(
      frames.map(({ travel, duration }) => [travel, duration]),
      [
        [0, 6500],
        [0, 7500],
      ],
    )
  }
})

void test('AC-23: a live story appends the credits when the run ends and keeps every earlier beat', () => {
  const events = refundEvents()
  const ended = events.findIndex(({ type }) => type === 'RUN_FINISHED')
  const options = { ...normal, real: true }
  const shape = ({ kind, focus, from, to, chapter, caption }: (typeof before)[number]) =>
    [kind, focus, from, to, chapter, caption] as const
  const before = buildStory(refundPlan(), events.slice(0, ended), options).beats
  const after = buildStory(refundPlan(), events.slice(0, ended + 1), options).beats
  assert.ok(!before.some(({ kind }) => kind === 'credits'))
  assert.equal(after.at(-1)?.kind, 'credits')
  assert.deepEqual(after.slice(0, before.length).map(shape), before.map(shape))
  const erred = [...events.slice(0, ended), failed(ended + 1)]
  const failedStory = buildStory(refundPlan(), erred, options).beats
  assert.equal(failedStory.at(-1)?.kind, 'credits')
  assert.deepEqual(
    failedStory.slice(0, before.length).map(({ kind, focus, from }) => [kind, focus, from]),
    before.map(({ kind, focus, from }) => [kind, focus, from]),
  )
})

void test('AC-29: AC-30: the cards read the promise from the plan and leave out what is missing', () => {
  assert.deepEqual(frameOf(refundPlan()), {
    title: 'Refund',
    job: 'Decide whether a ticket is a refund request, check it, and issue the refund with a reply.',
    team: 'support',
    owner: 'Sara',
    success: [
      'A clear refund request for a delivered order is refunded and answered without a person.',
      'A refund over 100 EUR waits for the support lead.',
      'A refund over 1000 EUR waits for two people.',
    ],
    never: [
      'Refund an order that is not marked delivered.',
      'Send customer data to any address not listed here.',
    ],
    risk: 'medium',
    riskDrivers: ['moves money', 'reads personal data'],
    designed: designedIn(refundPlan()),
  })
  assert.deepEqual(frameOf(without(refundPlan(), 'manifest', 'risk')), {
    title: 'Refund',
    job: undefined,
    team: undefined,
    owner: undefined,
    success: [],
    never: [],
    risk: undefined,
    riskDrivers: [],
    designed: designedIn(refundPlan()),
  })
})

void test('the story hands the cards the frame of its plan', () => {
  const story = buildStory(refundPlan(), [started(), end(2, 'type')], normal)
  assert.deepEqual(story.frame, frameOf(refundPlan()))
})
