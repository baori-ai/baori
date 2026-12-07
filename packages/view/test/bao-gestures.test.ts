import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  gestureAt,
  gestureOf,
  type BaoTokens,
  type Gesture,
  type GestureMoment,
} from '../src/diagram/journey/bao/gestures.js'
import { baoAt } from '../src/diagram/journey/bao/place.js'
import { dotLegs } from '../src/diagram/journey/dot/routes.js'
import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { refundEvents, refundPlan } from './events-support.js'

const BAO: BaoTokens = {
  trot: 300,
  settle: 320,
  stretch: 700,
  hop: 600,
  wag: 900,
  eyes: 540,
  z: 1300,
}
const TRAVEL = 900
const DURATION = 3650

const at = (gesture: Gesture, since: number, reduced = false): ReturnType<typeof gestureAt> => {
  const moment: GestureMoment = {
    gesture,
    since,
    travel: reduced ? 0 : TRAVEL,
    duration: reduced ? DURATION - TRAVEL : DURATION,
    reduced,
    tokens: BAO,
  }
  return gestureAt(moment)
}

/** Story time once Bao has landed at the step, from the beat's start. */
const landed = (after: number): number => TRAVEL + after

void test('AC-64: each step kind gets its one fixed gesture, never a random one', () => {
  const kinds = [
    [{ kind: 'wait', completed: true }, 'nap'],
    [{ kind: 'decision', completed: true }, 'watch'],
    [{ kind: 'skipped', completed: true }, 'glance'],
    [{ kind: 'parallel', completed: true }, 'both'],
    [{ kind: 'finish', completed: true }, 'celebrate'],
    [{ kind: 'finish', completed: false }, 'rest'],
    [{ kind: 'step', step: 'ai', completed: true }, 'think'],
    [{ kind: 'step', step: 'tool', completed: true }, 'rest'],
    [{ kind: 'gate', step: 'gate', completed: true }, 'rest'],
  ] as const
  for (const [beat, gesture] of kinds) {
    assert.equal(gestureOf(beat), gesture, beat.kind)
    assert.equal(gestureOf(beat), gestureOf({ ...beat }), 'the same every time')
  }
})

void test('AC-64: a wait curls up and naps with its z, then stretches awake when the clock rings', () => {
  const walking = at('nap', TRAVEL / 2)
  assert.equal(walking.eyes, 'open')
  assert.equal(walking.z, 0)
  const asleep = at('nap', landed(1000))
  assert.equal(asleep.eyes, 'nap')
  assert.ok(asleep.squashY < 1 && asleep.squashX > 1, 'curled up')
  assert.ok(asleep.z > 0 && asleep.zRise > 0, 'the z floats up')
  const ring = DURATION - BAO.stretch
  const stretching = at('nap', ring + BAO.stretch / 4)
  assert.equal(stretching.eyes, 'wide')
  assert.ok(stretching.squashY > 1, 'stretches tall')
  assert.equal(stretching.z, 0)
  assert.equal(at('nap', ring + (BAO.stretch * 3) / 4).eyes, 'happy')
})

void test('AC-64: a person deciding: Bao sits and watches the person’s ring', () => {
  const sitting = at('watch', landed(BAO.settle))
  assert.ok(sitting.squashY < 1, 'sits down')
  assert.ok(sitting.lookY < 0, 'looks up at the ring')
  assert.equal(sitting.eyes, 'open')
})

void test('AC-64: not needed: Bao trots past and glances at it', () => {
  assert.equal(at('glance', 0).lookX, 0)
  const past = at('glance', TRAVEL / 2)
  assert.ok(past.lookX < 0, 'glances at the step')
  assert.ok(past.lift > 0, 'trotting')
  assert.equal(at('glance', TRAVEL).lookX, 0)
})

void test('AC-64: an AI step closes the logo’s brackets in and spins the eyes, then opens them again', () => {
  assert.equal(at('think', TRAVEL / 2).brackets, 0)
  const thinking = at('think', landed(BAO.settle))
  const later = at('think', landed(BAO.settle + 100))
  assert.ok(thinking.brackets > 0.99, 'closed in')
  assert.equal(thinking.eyes, 'spin')
  assert.notEqual(thinking.orbit, later.orbit)
  const done = at('think', DURATION)
  assert.equal(done.eyes, 'open')
  assert.ok(done.brackets < 0.01, 'open again')
})

void test('AC-64: done is the one big celebration: a high hop, a full spin and a wag', () => {
  assert.equal(at('celebrate', TRAVEL / 2).eyes, 'open')
  const top = at('celebrate', landed(BAO.hop / 2))
  assert.equal(top.eyes, 'happy')
  assert.ok(top.lift > 25, `a high hop ${String(top.lift)}`)
  assert.ok(top.spin > 0 && top.spin < 360, 'spinning')
  const spins = [0.1, 0.3, 0.5, 0.7, 0.9].map(
    (share) => at('celebrate', landed(BAO.hop * share)).spin,
  )
  assert.ok(
    spins.every((spin, index) => index === 0 || spin > (spins[index - 1] ?? 0)),
    'one full turn',
  )
  const wags = [0.2, 0.3, 0.4, 0.5, 0.6].map(
    (share) => at('celebrate', landed(BAO.hop + BAO.wag * share)).tilt,
  )
  assert.ok(wags.some((tilt) => tilt > 1) && wags.some((tilt) => tilt < -1), 'wags both ways')
  assert.equal(at('celebrate', landed(BAO.hop + BAO.wag + 10)).tilt, 0)
})

void test('AC-64: at both at once Bao watches one branch, then the other', () => {
  assert.equal(at('both', TRAVEL / 2).lookY, 0)
  assert.ok(at('both', landed(100)).lookY < 0)
  assert.ok(at('both', DURATION - 100).lookY > 0)
})

void test('AC-64: travel is a plain trot, and a plain rest stays still once landed', () => {
  const steps = [0.1, 0.25, 0.5, 0.75].map((share) => at('rest', TRAVEL * share).lift)
  assert.ok(steps.some((lift) => lift > 1))
  assert.ok(steps.every((lift) => lift >= 0 && lift <= 3))
  assert.deepEqual(at('rest', landed(500)), at('rest', landed(1500)))
  assert.equal(at('rest', landed(500)).lift, 0)
})

void test('AC-64: under reduced motion Bao holds each gesture’s still pose and does not move', () => {
  const still = (gesture: Gesture): void => {
    const first = at(gesture, 0, true)
    for (const since of [100, 700, 1500, 2700]) {
      assert.deepEqual(at(gesture, since, true), first, `${gesture} at ${String(since)}`)
    }
    assert.equal(first.lift, 0)
    assert.equal(first.spin, 0)
    assert.equal(first.tilt, 0)
    assert.equal(first.zRise, 0)
  }
  for (const gesture of ['nap', 'watch', 'glance', 'think', 'celebrate', 'rest'] as const) {
    still(gesture)
  }
  assert.equal(at('nap', 0, true).eyes, 'nap')
  assert.equal(at('think', 0, true).brackets, 1)
  assert.equal(at('think', 0, true).eyes, 'open')
  assert.equal(at('celebrate', 0, true).eyes, 'happy')
  assert.ok(at('glance', 0, true).lookX < 0)
  assert.ok(at('watch', 0, true).squashY < 1)
  assert.ok(at('both', 0, true).lookY < 0)
})

const story = buildStory(refundPlan(), refundEvents(), { pace: PACES.normal, reduced: false })
const graph = journeyGraph(planGraph(refundPlan(), new Set(['fraud'])))
const legs = dotLegs(graph, story.beats, { rest: 21, completed: true })
const kinds = new Map(graph.nodes.map((node) => [node.path, node.step?.kind]))
const steps = story.beats.map(({ focus }) => kinds.get(focus))
const DOT = {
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
  ring: { wait: 2, breathe: 2400, close: 240 },
}
const baoOf = (index: number, after: number, reduced = false) => {
  const beat = story.beats[index]
  const t = (beat?.start ?? 0) + (beat?.travel ?? 0) + after
  return baoAt({
    beats: story.beats,
    legs,
    steps,
    t,
    camera: 1,
    reduced,
    completed: true,
    tokens: DOT,
    bao: BAO,
    personality: { travels: [], cheers: [] },
  })
}
const indexOf = (kind: string): number => story.beats.findIndex((beat) => beat.kind === kind)

void test('AC-64: one Bao on the refund story: between the branches at both at once, celebrating at the end', () => {
  const both = baoOf(indexOf('parallel'), 100)
  const routes = legs[indexOf('parallel')]?.routes ?? []
  assert.equal(routes.length, 2)
  const ends = routes.map((route) => route.at(-1)?.y ?? 0)
  assert.ok(both !== undefined)
  assert.ok(both.y > Math.min(...ends) && both.y < Math.max(...ends), 'stands between the branches')
  assert.ok(both.lookY < 0, 'watches the first branch')
  const finish = indexOf('finish')
  const party = baoOf(finish, BAO.hop / 2)
  assert.ok(party !== undefined, 'never pours away')
  assert.equal(party.opacity, 1)
  assert.equal(party.eyes, 'happy')
  assert.ok(party.spin > 0)
  assert.equal(baoOf(story.beats.length - 1, 100), undefined, 'gone on the credits')
  const ai = steps.findIndex((kind) => kind === 'ai')
  assert.equal(baoOf(ai, BAO.settle)?.eyes, 'spin')
  assert.equal(baoOf(ai, BAO.settle, true)?.eyes, 'open')
  assert.equal(baoOf(0, 0), undefined, 'not on the title')
})
