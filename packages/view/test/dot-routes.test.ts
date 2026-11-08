import assert from 'node:assert/strict'
import { test } from 'node:test'

import { dotLegs, type Leg } from '../src/diagram/journey/dot/routes.js'
import { trimmed } from '../src/diagram/journey/dot/places.js'
import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'

const graph = journeyGraph(planGraph(refundPlan(), new Set(['fraud'])))
const beatsOf = (name: string) =>
  buildStory(refundPlan(), name === 'main' ? refundEvents() : eventsOf(name), {
    pace: PACES.normal,
    reduced: false,
  }).beats
const beats = beatsOf('main')
const legs = dotLegs(graph, beats, { rest: 21, completed: true })
const legOf = (kind: string, focus: string): Leg => {
  const at = beats.findIndex((beat) => beat.kind === kind && beat.focus === focus)
  const leg = legs[at]
  assert.ok(leg !== undefined, `${kind} ${focus}`)
  return leg
}
const node = (id: string) => {
  const found = graph.nodes.find((each) => each.id === id)
  assert.ok(found !== undefined, id)
  return found
}
const endOf = (leg: Leg, at = 0) => leg.routes[at]?.at(-1)
const startOf = (leg: Leg, at = 0) => leg.routes[at]?.[0]

void test('AC-3: the dot falls into the entry from 220 px above its middle', () => {
  const entry = node('entry')
  const leg = legOf('enter', 'entry')
  const middle = { x: entry.x + entry.width / 2, y: entry.y + entry.height / 2 }
  assert.deepEqual(leg.routes, [[{ x: middle.x, y: middle.y - 220 }, middle]])
})

void test('AC-3: a step beat starts where the dot rested and stops on the line before the step', () => {
  const type = node('type')
  const leg = legOf('step', 'type')
  assert.deepEqual(startOf(leg), endOf(legOf('enter', 'entry')))
  assert.deepEqual(endOf(leg), { x: type.x - 21, y: type.y + type.height / 2 })
  assert.deepEqual(startOf(legOf('gate', 'unlessType')), endOf(leg))
})

void test('AC-3: the parallel beat splits into twins and the next beat joins them on the line out', () => {
  const split = legOf('parallel', 'lookups')
  assert.equal(split.routes.length, 2)
  assert.equal(split.twinsAfter, true)
  const order = node('lookups.order')
  const customer = node('lookups.customer')
  assert.ok((endOf(split, 0)?.y ?? 0) < (endOf(split, 1)?.y ?? 0))
  assert.ok((endOf(split, 0)?.x ?? 0) <= order.x && (endOf(split, 1)?.x ?? 0) <= customer.x)
  const join = legOf('dive', 'fraud')
  assert.equal(join.twinsBefore, true)
  assert.equal(join.twinsAfter, false)
  assert.deepEqual(endOf(join, 0), endOf(join, 1))
})

void test('AC-3: the dot dives into the sub-agent, moves inside it and surfaces at its outlet', () => {
  const frame = node('fraud')
  assert.ok((endOf(legOf('dive', 'fraud'))?.x ?? 0) < frame.x)
  const history = node('fraud.history')
  assert.deepEqual(startOf(legOf('inner', 'fraud.history')), endOf(legOf('dive', 'fraud')))
  assert.ok((endOf(legOf('inner', 'fraud.history'))?.x ?? 0) < history.x)
  assert.deepEqual(endOf(legOf('surface', 'fraud')), {
    x: frame.x + frame.width,
    y: frame.y + frame.height / 2,
  })
})

void test('AC-3: a completed finish ends in the middle of the output, and an answer stays put', () => {
  const output = node('output')
  assert.deepEqual(endOf(legOf('finish', 'end')), {
    x: output.x + output.width / 2,
    y: output.y + output.height / 2,
  })
  const answer = legOf('answer', 'largeRefund')
  assert.equal(answer.travels, false)
  assert.deepEqual(answer.routes, [[endOf(legOf('decision', 'largeRefund'))]])
})

void test('AC-3: a stopped finish keeps the dot where it last rested', () => {
  const expired = beatsOf('events-expired.jsonl')
  const stopped = dotLegs(graph, expired, { rest: 21, completed: false })
  const finish = stopped.at(-2)
  assert.equal(finish?.travels, false)
  assert.deepEqual(finish.routes, [stopped.at(-4)?.routes[0]?.slice(-1)])
})

void test('AC-35: the title has no dot, the poured dot stays gone on the credits, a stopped one stays put', () => {
  const none = { routes: [], travels: false, twinsBefore: false, twinsAfter: false }
  assert.equal(beats[0]?.kind, 'title')
  assert.deepEqual(legs[0], none)
  assert.equal(beats.at(-2)?.kind, 'finish')
  assert.equal(legs.at(-2)?.travels, true)
  assert.equal(beats.at(-1)?.kind, 'credits')
  assert.deepEqual(legs.at(-1), none)
  const expired = beatsOf('events-expired.jsonl')
  const stopped = dotLegs(graph, expired, { rest: 21, completed: false })
  const credits = stopped.at(-1)
  assert.equal(expired.at(-1)?.kind, 'credits')
  assert.equal(credits?.travels, false)
  const rested = stopped
    .filter(({ travels }) => travels)
    .at(-1)
    ?.routes[0]?.at(-1)
  assert.ok(rested !== undefined)
  assert.deepEqual(credits.routes, [[rested]])
})

void test('a beat before the entry, or on a step with no node, keeps the dot still', () => {
  const lost = dotLegs(graph, [{ kind: 'step', focus: 'nowhere' }], { rest: 21, completed: true })
  assert.deepEqual(lost, [{ routes: [], travels: false, twinsBefore: false, twinsAfter: false }])
  const after = dotLegs(
    graph,
    [beats[1] ?? { kind: 'enter', focus: 'entry' }, { kind: 'step', focus: 'nowhere' }],
    {
      rest: 21,
      completed: true,
    },
  )
  assert.equal(after[1]?.travels, false)
})

void test('a route is cut back across its segments, and a short one stops at its start', () => {
  const route = [
    { x: 0, y: 0 },
    { x: 10, y: 0 },
    { x: 10, y: 0 },
    { x: 20, y: 0 },
  ]
  assert.deepEqual(trimmed(route, 15), [
    { x: 0, y: 0 },
    { x: 5, y: 0 },
  ])
  assert.deepEqual(trimmed(route, 40), [
    { x: 0, y: 0 },
    { x: 0, y: 0 },
  ])
  assert.deepEqual(trimmed([{ x: 3, y: 4 }], 5), [{ x: 3, y: 4 }])
})

void test('a drawing with no entry or output still gives legs, from the origin and without the pour', () => {
  const bare = {
    ...graph,
    nodes: graph.nodes.filter(({ id }) => id !== 'entry' && id !== 'output'),
  }
  const bareLegs = dotLegs(bare, beats, { rest: 21, completed: true })
  assert.deepEqual(bareLegs[1]?.routes, [
    [
      { x: 0, y: -220 },
      { x: 0, y: 0 },
    ],
  ])
  assert.equal(bareLegs.at(-2)?.travels, false)
  assert.deepEqual(bareLegs.at(-1)?.routes, [])
})

void test("a branch with no line of its own takes its group's line, and an inner step takes none", () => {
  const branch = legOf('parallel', 'lookups').routes[0] ?? []
  const into = graph.edges.find(({ to }) => to === 'lookups')?.points.at(-1)
  assert.ok(branch.some(({ x, y }) => x === into?.x && y === into.y))
  assert.equal(legOf('inner', 'fraud.history').routes[0]?.length, 2)
})
