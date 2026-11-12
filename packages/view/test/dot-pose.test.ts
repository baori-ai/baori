import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ease, landing, pointAlong, speed } from '../src/diagram/journey/dot/curves.js'
import { dotPoses, type DotTokens, type PoseInput } from '../src/diagram/journey/dot/pose.js'
import { reelPoses } from '../src/diagram/journey/dot/reel-poses.js'
import { dotLegs } from '../src/diagram/journey/dot/routes.js'
import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'

const TOKENS: DotTokens = {
  counter: 0.65,
  minOnScreen: 17,
  growStep: 0.04,
  growMax: 1.3,
  stretch: 0.3,
  twin: 0.8,
  inside: 0.75,
  breath: 0.05,
  breathing: 1800,
  slosh: 9,
  settle: 700,
  land: 260,
  ripple: 480,
  level: 240,
  pour: 420,
}

const REEL_TOKENS = { ...TOKENS, ring: { wait: 2, breathe: 2400, close: 240 } }

const line = {
  routes: [
    [
      { x: 0, y: 0 },
      { x: 100, y: 0 },
    ],
  ],
  travels: true,
  twinsBefore: false,
  twinsAfter: false,
}
const input = (fields: Partial<PoseInput>): PoseInput => ({
  leg: line,
  start: 1000,
  travel: 900,
  t: 1000,
  camera: 1,
  reduced: false,
  gathered: { before: 0, after: 0, of: 4 },
  inside: { before: false, after: false },
  pours: false,
  tokens: TOKENS,
  ...fields,
})
const pose = (fields: Partial<PoseInput>) => {
  const [first] = dotPoses(input(fields))
  assert.ok(first !== undefined)
  return first
}

void test('AC-4: the dot moves from the route start to its end, stretching only while it travels', () => {
  assert.equal(pose({ t: 1000 }).x, 0)
  const middle = pose({ t: 1450 })
  assert.equal(middle.x, 50)
  assert.ok(middle.stretchX > 1 && middle.stretchY < 1)
  assert.ok(middle.tilt > 0)
  const resting = pose({ t: 1900 + 400 })
  assert.equal(resting.x, 100)
  assert.deepEqual([resting.stretchX, resting.stretchY], [1, 1])
})

void test('AC-4: it squashes once and wobbles still after landing, then settles', () => {
  const squash = pose({ t: 1900 + 130 })
  assert.ok(squash.stretchX > 1 && squash.stretchY < 1)
  assert.notEqual(pose({ t: 1900 + 100 }).tilt, 0)
  assert.equal(pose({ t: 1900 + 800 }).tilt, 0)
})

void test('AC-4: a thin ripple shows only within its time after landing', () => {
  assert.equal(pose({ t: 1500 }).ripple.opacity, 0)
  assert.ok(pose({ t: 1900 + 100 }).ripple.opacity > 0)
  assert.ok(pose({ t: 1900 + 400 }).ripple.scale > pose({ t: 1900 + 100 }).ripple.scale)
  assert.equal(pose({ t: 1900 + 600 }).ripple.opacity, 0)
})

void test('AC-4: it breathes only while it rests', () => {
  assert.equal(pose({ t: 1900 + 100 }).scale, 1)
  const deepest = pose({ t: 1900 + 260 + 900 }).scale
  assert.ok(Math.abs(deepest - 1.05) < 1e-9)
})

void test('AC-5: the size follows the camera to the minus 0.65, never under the floor', () => {
  for (const camera of [0.5, 1, 1.5, 2.25]) {
    const want = Math.max(17 / (22 * camera), camera ** -0.65)
    assert.ok(Math.abs(pose({ camera, t: 1900 }).scale - want) < 1e-9, String(camera))
  }
  const floored = pose({ camera: 2, t: 1900, tokens: { ...TOKENS, counter: 3 } })
  assert.equal(floored.scale, 17 / 44)
})

void test('AC-5: twins and a dot inside a sub-agent are smaller, and stamps make it grow', () => {
  const twins = { ...line, twinsBefore: true, twinsAfter: true }
  assert.ok(Math.abs(pose({ leg: twins, t: 1900 }).scale - 0.8) < 1e-9)
  const inner = { before: true, after: true }
  const free = { ...TOKENS, minOnScreen: 0 }
  assert.ok(Math.abs(pose({ inside: inner, tokens: free, t: 1900 }).scale - 0.75) < 1e-9)
  const grown = pose({ t: 1900, gathered: { before: 2, after: 3, of: 4 } }).scale
  assert.ok(Math.abs(grown - 1.12) < 1e-9)
  const capped = pose({ t: 1900, gathered: { before: 20, after: 20, of: 20 } }).scale
  assert.ok(Math.abs(capped - 1.3) < 1e-9)
})

void test('AC-6: the level starts at a fifth and rises one step per stamp to full', () => {
  assert.equal(pose({ t: 1500 }).level, 0.2)
  const one = pose({ t: 1900 + 400, gathered: { before: 0, after: 1, of: 4 } }).level
  assert.ok(Math.abs(one - 0.4) < 1e-9)
  assert.equal(pose({ t: 1900 + 400, gathered: { before: 3, after: 4, of: 4 } }).level, 1)
})

void test('AC-6: a completed finish pours the dot away', () => {
  assert.equal(pose({ pours: true, t: 1900 + 500 }).opacity, 0)
  assert.equal(pose({ pours: true, t: 1900 + 100 }).opacity, 1)
  assert.ok(pose({ pours: true, t: 1900 + 210 }).scale < 1)
  assert.equal(pose({ pours: true, reduced: true, t: 1000 }).opacity, 0)
})

void test('AC-7: under reduced motion it rests at once, still, with its level set', () => {
  const still = pose({ reduced: true, t: 1000, gathered: { before: 0, after: 2, of: 4 } })
  assert.equal(still.x, 100)
  assert.deepEqual([still.stretchX, still.stretchY, still.tilt], [1, 1, 0])
  assert.equal(still.ripple.opacity, 0)
  assert.ok(Math.abs(still.scale - 1.08) < 1e-9)
  assert.ok(Math.abs(still.level - 0.6) < 1e-9)
})

void test('twins that join show as one dot once they land', () => {
  const join = {
    routes: [line.routes[0] ?? [], line.routes[0] ?? []],
    travels: true,
    twinsBefore: true,
    twinsAfter: false,
  }
  const landed = dotPoses(input({ leg: join, t: 1900 + 10 }))
  assert.deepEqual(
    landed.map(({ opacity }) => opacity),
    [1, 0],
  )
  const still = { ...line, travels: false }
  assert.equal(pose({ leg: still, t: 1000 }).x, 100)
})

void test('the curves ease slow in and slow out, and a route walks its segments', () => {
  assert.deepEqual([ease(0), ease(0.5), ease(1)], [0, 0.5, 1])
  assert.deepEqual([speed(0), speed(0.5), speed(1)], [0, 1, 0])
  assert.ok(Math.abs(landing(1) - 1) < 1e-9)
  const bend = [
    { x: 0, y: 0 },
    { x: 10, y: 0 },
    { x: 10, y: 10 },
  ]
  assert.deepEqual(pointAlong(bend, 0.75), { x: 10, y: 5, heading: Math.PI / 2 })
  assert.deepEqual(pointAlong([], 0.5), { x: 0, y: 0, heading: 0 })
  assert.deepEqual(pointAlong([{ x: 4, y: 2 }], 0.5), { x: 4, y: 2, heading: 0 })
  assert.deepEqual(pointAlong(bend, 2), { x: 10, y: 10, heading: Math.PI / 2 })
})

const story = buildStory(refundPlan(), refundEvents(), { pace: PACES.normal, reduced: false })
const graph = journeyGraph(planGraph(refundPlan(), new Set(['fraud'])))
const legs = dotLegs(graph, story.beats, { rest: 21, completed: true })
const atBeat = (index: number, after: number) => {
  const beat = story.beats[index]
  const t = (beat?.start ?? 0) + (beat?.travel ?? 0) + after
  return reelPoses({
    beats: story.beats,
    legs,
    t,
    camera: 1,
    reduced: false,
    completed: true,
    tokens: REEL_TOKENS,
  })
}

void test('AC-6: through the refund story the level rises with the stamps and is full at the end', () => {
  const levels = story.beats.slice(1, -1).map((_, index) => atBeat(index + 1, 400)[0]?.level ?? 0)
  assert.equal(levels[0], 0.2)
  assert.ok(levels.every((level, at) => at === 0 || level >= (levels[at - 1] ?? 0)))
  assert.equal(levels.at(-2), 1)
  assert.deepEqual(
    atBeat(story.beats.length - 2, 600).map(({ opacity }) => opacity),
    [0],
  )
  assert.deepEqual(
    reelPoses({
      beats: [],
      legs,
      t: 0,
      camera: 1,
      reduced: false,
      completed: true,
      tokens: REEL_TOKENS,
    }),
    [],
  )
})

const expired = buildStory(refundPlan(), eventsOf('events-expired.jsonl'), {
  pace: PACES.normal,
  reduced: false,
})
const stoppedLegs = dotLegs(graph, expired.beats, { rest: 21, completed: false })
const stoppedAt = (t: number, reduced: boolean) =>
  reelPoses({
    beats: expired.beats,
    legs: stoppedLegs,
    t,
    camera: 1,
    reduced,
    completed: false,
    tokens: REEL_TOKENS,
  })

void test('a stopped run leaves room in the dot, and its finish does not pour', () => {
  const stopped = stoppedAt(expired.beats.at(-1)?.start ?? 0, true)
  assert.ok((stopped[0]?.level ?? 1) < 1)
  assert.equal(stopped[0]?.opacity, 1)
})

void test('AC-35: on the credits the poured dot of a completed run stays gone, with no pose to paint', () => {
  const credits = story.beats.length - 1
  assert.equal(story.beats[credits]?.kind, 'credits')
  for (const after of [0, 100, 2000]) {
    assert.deepEqual(atBeat(credits, after), [])
  }
})

void test('AC-35: on the credits the dot of a stopped run rests still where it last rested', () => {
  assert.equal(expired.beats.at(-1)?.kind, 'credits')
  const rested = stoppedLegs
    .filter(({ travels }) => travels)
    .at(-1)
    ?.routes[0]?.at(-1)
  assert.ok(rested !== undefined)
  const start = expired.beats.at(-1)?.start ?? 0
  for (const after of [100, 2000]) {
    const poses = stoppedAt(start + after, false)
    assert.deepEqual(
      poses.map(({ x, y, opacity }) => [x, y, opacity]),
      [[rested.x, rested.y, 1]],
    )
  }
})
