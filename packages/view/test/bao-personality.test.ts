import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import { cheerLook } from '../src/diagram/journey/bao/cheers.js'
import type { BaoTokens } from '../src/diagram/journey/bao/gestures.js'
import { STILL } from '../src/diagram/journey/bao/looks.js'
import { baoAt } from '../src/diagram/journey/bao/place.js'
import { travelPose } from '../src/diagram/journey/bao/travel.js'
import { personalityBeats } from '../src/diagram/journey/bao/walks.js'
import { dotLegs } from '../src/diagram/journey/dot/routes.js'
import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { rowsLayout } from '../src/diagram/journey/rows.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { planParts } from '../src/state/parts/plan-parts.js'
import { cheerSites } from '../src/state/story/personality/cheer-sites.js'
import {
  BIG_QUIRKS,
  CHEERS,
  personalityFrom,
  personalityOf,
  personalityWords,
  plainPersonality,
  seeded,
  seedOf,
  TRAVELS,
  type Personality,
  type PersonalityBeat,
} from '../src/state/story/personality/personality.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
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
const SEEDS = Array.from({ length: 3000 }, (_, at) => at + 1)

/** A long run's shape: walks along a row, walks to the next row, beats that do not walk, small successes. */
const SHAPE: readonly PersonalityBeat[] = Array.from({ length: 40 }, (_, at) => ({
  walk: at % 9 === 4 ? 'next-row' : at % 5 === 0 ? 'none' : 'near',
  cheers: at % 3 === 1,
}))

void test('AC-65: the personality is a pure seeded function in src/state/story that never imports the drawing', () => {
  const folder = new URL('../src/state/story/personality/', import.meta.url)
  for (const file of readdirSync(folder)) {
    const source = readFileSync(new URL(file, folder), 'utf8')
    assert.doesNotMatch(source, /from '.*diagram/, file)
    assert.doesNotMatch(source, /Math\.random|Date\.now|performance/, file)
  }
  assert.deepEqual(personalityOf('run_done', SHAPE), personalityOf('run_done', SHAPE))
  assert.deepEqual(personalityOf('run_done', SHAPE), personalityFrom(seedOf('run_done'), SHAPE))
  assert.notEqual(seedOf('run_done'), seedOf('run_dome'))
  const one = seeded(7)
  const again = seeded(7)
  const numbers = Array.from({ length: 50 }, () => one())
  assert.deepEqual(
    numbers,
    Array.from({ length: 50 }, () => again()),
  )
  assert.ok(numbers.every((value) => value >= 0 && value < 1))
})

void test('AC-65: a quirk only spends the walk’s own time and ends where the plain trot ends', () => {
  for (const travel of TRAVELS) {
    for (let p = 0; p <= 1.0001; p += 0.01) {
      const pose = travelPose(travel, p, 1)
      if (travel === 'trot') {
        assert.equal(pose, undefined)
        continue
      }
      assert.ok(pose !== undefined)
      assert.ok(pose.along >= 0 && pose.along <= 1, `${travel} at ${String(p)}`)
      assert.ok(pose.beyond >= 0)
    }
    const end = travelPose(travel, 1, -1)
    if (end === undefined) continue
    assert.equal(end.along, 1, travel)
    assert.ok(end.beyond < 1e-9, travel)
    assert.deepEqual(travelPose(travel, 2, 1), travelPose(travel, 1, 1), 'never past the walk')
  }
})

const quirksOf = ({ travels }: Personality): readonly string[] =>
  travels.filter((travel) => travel !== 'trot')

void test('AC-66: the same seed draws the same; each quirk once, the big three only to the next row, two trots in three', () => {
  let walks = 0
  let trots = 0
  for (const seed of SEEDS) {
    const drawn = personalityFrom(seed, SHAPE)
    assert.deepEqual(drawn, personalityFrom(seed, SHAPE), 'replays identically')
    const quirks = quirksOf(drawn)
    assert.equal(new Set(quirks).size, quirks.length, `seed ${String(seed)}: a quirk twice`)
    drawn.travels.forEach((travel, at) => {
      const walk = SHAPE[at]?.walk
      if (walk === 'none') assert.equal(travel, 'trot')
      if (BIG_QUIRKS.includes(travel)) assert.equal(walk, 'next-row', `seed ${String(seed)}`)
    })
    const shortRun = personalityFrom(seed, SHAPE.slice(0, 14))
    walks += SHAPE.slice(0, 14).filter(({ walk }) => walk !== 'none').length
    trots += shortRun.travels.filter(
      (travel, at) => travel === 'trot' && SHAPE[at]?.walk !== 'none',
    ).length
  }
  const share = trots / walks
  assert.ok(share > 0.6 && share < 0.8, `about two trips in three trot: ${String(share)}`)
  assert.ok(
    SEEDS.some((seed) => personalityFrom(seed, SHAPE).travels.includes('tumble')),
    'the tumble is drawn',
  )
})

void test('AC-66: cheers are dealt like a shuffled deck, each before any repeats and never twice in a row', () => {
  for (const seed of SEEDS) {
    const cheers = personalityFrom(seed, SHAPE).cheers.filter((cheer) => cheer !== undefined)
    assert.equal(cheers.length, SHAPE.filter(({ cheers: on }) => on).length)
    assert.equal(new Set(cheers.slice(0, CHEERS.length)).size, CHEERS.length, 'a full deck first')
    cheers.forEach((cheer, at) => {
      assert.notEqual(cheer, cheers[at - 1], `seed ${String(seed)}: twice in a row`)
    })
  }
  const plain = plainPersonality(SHAPE)
  assert.ok(plain.travels.every((travel) => travel === 'trot'))
  assert.deepEqual(
    plain.cheers.filter((cheer) => cheer !== undefined),
    SHAPE.filter(({ cheers }) => cheers).map(() => 'wag'),
  )
  assert.match(personalityWords(plain), /^trot( trot)* \/ - wag/)
})

const plan = refundPlan()
const story = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: false })
const graph = rowsLayout(journeyGraph(planGraph(plan, new Set(['fraud']))), planParts(plan))
const legs = dotLegs(graph, story.beats, { rest: 21, completed: true })
const kinds = new Map(graph.nodes.map((node) => [node.path, node.step?.kind]))
const steps = story.beats.map(({ focus }) => kinds.get(focus))
const beats = personalityBeats({ graph, beats: story.beats, legs, steps, completed: true })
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
const baoWith = (personality: Personality, t: number, reduced = false) =>
  baoAt({
    beats: story.beats,
    legs,
    steps,
    t,
    camera: 1,
    reduced,
    completed: true,
    tokens: DOT,
    bao: BAO,
    personality,
  })

void test('AC-66: on the refund story walks are drawn along a row and to the next one, and cheers only where Bao rests', () => {
  assert.ok(beats.some(({ walk }) => walk === 'next-row'))
  assert.ok(beats.some(({ walk }) => walk === 'near'))
  story.beats.forEach((beat, at) => {
    if (['title', 'enter', 'skipped', 'finish', 'credits', 'answer'].includes(beat.kind)) {
      assert.equal(beats[at]?.walk, 'none', beat.kind)
    }
    if (steps[at] === 'ai' || beat.kind === 'wait')
      assert.equal(beats[at]?.cheers, false, beat.focus)
  })
  assert.ok(beats.some(({ cheers }) => cheers))
  const failing = [
    { kind: 'step', focus: 'a' },
    { kind: 'fallback', focus: 'a' },
    { kind: 'write', focus: 'b' },
    { kind: 'finish', focus: 'end' },
  ]
  assert.deepEqual(cheerSites(failing, true), [false, false, true, false])
  assert.deepEqual(cheerSites(failing, false), [false, false, false, false])
})

void test('AC-67: personality adds no story time: every beat lands where and when it did, with no close-up left', () => {
  const plain = plainPersonality(beats)
  const total = totalOf(story.beats)
  let quirky = 0
  for (const seed of SEEDS.slice(0, 300)) {
    const drawn = personalityFrom(seed, beats)
    assert.equal(totalOf(story.beats), total)
    story.beats.forEach((beat, at) => {
      for (const after of [0, BAO.settle, beat.duration - beat.travel - 1]) {
        const t = beat.start + beat.travel + after
        const mine = baoWith(drawn, t)
        const theirs = baoWith(plain, t)
        assert.equal(mine?.x, theirs?.x, `beat ${String(at)}`)
        assert.equal(mine?.y, theirs?.y, `beat ${String(at)}`)
        assert.equal(mine?.closeUp ?? 0, 0)
      }
      if (drawn.travels[at] !== 'trot') {
        quirky += 1
        const mid = baoWith(drawn, beat.start + beat.travel / 2)
        assert.ok(mid !== undefined)
      }
    })
  }
  assert.ok(quirky > 0, 'quirks were drawn on the refund story')
  for (const beat of story.beats) {
    const mid = beat.start + beat.travel / 2
    assert.deepEqual(baoWith({ travels: [], cheers: [] }, mid), baoWith(plain, mid))
    assert.equal(baoWith(plain, mid)?.closeUp ?? 0, 0)
  }
})

void test('AC-67: a cheer fits inside the rest of a small success and Bao is still around it', () => {
  for (const cheer of CHEERS) {
    assert.deepEqual(cheerLook(cheer, 0, BAO), STILL)
    assert.deepEqual(cheerLook(cheer, BAO.settle + BAO.wag, BAO), STILL)
    for (let k = 0.05; k < 1; k += 0.1) {
      assert.equal(cheerLook(cheer, BAO.settle + k * BAO.wag, BAO).eyes, 'happy', cheer)
    }
  }
  story.beats.forEach((beat, at) => {
    if (beats[at]?.cheers === true) assert.ok(beat.duration - beat.travel >= BAO.settle + BAO.wag)
  })
})

void test('AC-67: the big three move the camera in gently and back out within the walk; under reduced motion Bao is still', () => {
  for (const travel of BIG_QUIRKS) {
    assert.equal(travelPose(travel, 0, 1)?.closeUp, 0)
    assert.equal(travelPose(travel, 0.5, 1)?.closeUp, 1)
    assert.equal(travelPose(travel, 1, 1)?.closeUp, 0)
  }
  assert.equal(travelPose('hops', 0.5, 1)?.closeUp, 0)
  const index = beats.findIndex(({ walk }) => walk === 'next-row')
  const beat = story.beats[index]
  assert.ok(beat !== undefined)
  const tumble: Personality = {
    travels: story.beats.map((_, at) => (at === index ? 'tumble' : 'trot')),
    cheers: [],
  }
  const mid = beat.start + beat.travel / 2
  assert.ok((baoWith(tumble, mid)?.closeUp ?? 0) > 0)
  assert.equal(baoWith(tumble, mid, true)?.closeUp, 0)
})
