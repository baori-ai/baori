import assert from 'node:assert/strict'
import { test } from 'node:test'

import { type BandInput, readBand, renderBand } from '../src/band/band.js'
import { paqadLines } from '../src/band/paqad/estimate-line.js'
import type { PaqadLive, PaqadRead } from '../src/band/paqad/types.js'
import { NOW, paqadProject, put, session } from './__fixtures__/paqad/tree.js'

const minute = 60_000
const start = new Date('2026-11-30T12:00:00.000Z')
const at = (minutes: number): Date => new Date(start.getTime() + minutes * minute)
const range = { lowMs: 10 * minute, highMs: 25 * minute }
const live = (over: Partial<PaqadLive>): PaqadRead<PaqadLive> => ({
  status: 'ok',
  value: {
    changeId: null,
    startedAt: start,
    estimate: range,
    paused: null,
    lastStage: null,
    ...over,
  },
})
const lines = (read: PaqadRead<PaqadLive>, now: Date, zone = 'UTC'): readonly string[] =>
  paqadLines(read, now, zone).filter((line) => !line.startsWith('Paqad status'))

// @obligation AC-12
void test('elapsed below, inside and above the range', () => {
  assert.deepEqual(lines(live({}), at(5)), ['Elapsed 5 min, estimate 10 min to 25 min'])
  assert.deepEqual(lines(live({}), at(12)), ['Elapsed 12 min, estimate 10 min to 25 min'])
  assert.deepEqual(lines(live({}), at(25)), ['Elapsed 25 min, estimate 10 min to 25 min'])
  assert.deepEqual(lines(live({}), at(31)), [
    'Elapsed 31 min, past the estimate of 10 min to 25 min',
  ])
})

// @obligation AC-12
void test('a duration reads under 1 min, minutes, or hours and minutes', () => {
  assert.deepEqual(lines(live({ estimate: null }), at(0)), ['Elapsed under 1 min'])
  assert.deepEqual(lines(live({ estimate: null }), at(-3)), ['Elapsed under 1 min'])
  assert.deepEqual(lines(live({ estimate: null }), at(70)), ['Elapsed 1 h 10 min'])
  assert.deepEqual(lines(live({ estimate: null }), at(120)), ['Elapsed 2 h 0 min'])
})

// @obligation AC-13
void test('elapsed only with no estimate, range only with no start', () => {
  assert.deepEqual(lines(live({ estimate: null }), at(12)), ['Elapsed 12 min'])
  assert.deepEqual(lines(live({ startedAt: null }), at(12)), ['Estimate 10 min to 25 min'])
  assert.deepEqual(lines(live({ startedAt: null, estimate: null }), at(12)), [])
})

// @obligation AC-14
void test('paused shows the resume time', () => {
  const read = live({ paused: { resumesAt: new Date('2026-11-30T13:05:00.000Z') } })
  assert.deepEqual(lines(read, at(12), 'Europe/Amsterdam'), [
    'Paused, resumes at 14:05',
    'Elapsed 12 min, estimate 10 min to 25 min',
  ])
  const tomorrow = live({ paused: { resumesAt: new Date('2026-12-01T08:00:00.000Z') } })
  assert.equal(lines(tomorrow, at(12), 'Europe/Amsterdam')[0], 'Paused, resumes at 1 Dec 09:00')
})

// @obligation AC-15
void test('paused never invents a time and a past time is not waiting', () => {
  assert.equal(
    lines(live({ paused: { resumesAt: null } }), at(12))[0],
    'Paused, resume time not known',
  )
  const past = live({ paused: { resumesAt: new Date('2026-11-30T08:00:00.000Z') } })
  assert.equal(lines(past, at(12), 'Europe/Amsterdam')[0], 'Paused, resume was due at 09:00')
  assert.equal(lines(past, at(12), 'Not/AZone')[0], 'Paused, resume was due at 08:00')
})

const input = (root: string): BandInput => ({
  root,
  now: NOW,
  bootId: 'b',
  isAlive: () => true,
  branch: 'main',
  zone: 'UTC',
})
const state = (waiting: unknown[]): string =>
  JSON.stringify({
    schema_version: '1.0.0',
    doc_type: 'baori.state',
    source: 'baori',
    as_of: '2026-11-30T09:00:00Z',
    project: { name: 'shop' },
    alive: [
      {
        process: 'build',
        pid: 1,
        boot_id: 'b',
        written_at: '2026-11-30T09:00:20Z',
        expires_at: '2026-11-30T09:05:00Z',
      },
    ],
    chapter: 'build',
    waiting,
  })

// @obligation AC-16
void test('no pause gives no Paused line', async () => {
  const { root, done } = await paqadProject()
  await put(root, '.baori/state.json', state([]))
  await session(root, 's', { hud: { paused: [], usage_stop: undefined } })
  const working = renderBand(await readBand(input(root)))
  assert.ok(working.includes('Working'))
  assert.equal(
    working.some((line) => line.startsWith('Paused')),
    false,
  )
  const waiting = [
    { kind: 'decision', id: 'd1', text: 'Pick a plan', since: '2026-11-30T08:00:00Z' },
  ]
  await put(root, '.baori/state.json', state(waiting))
  await session(root, 's', { hud: { paused: [{ workflow: 'w', lane: null }] } })
  const first = renderBand(await readBand(input(root)))
  assert.ok(first.includes('Waiting on you: Pick a plan'))
  assert.equal(
    first.some((line) => line.startsWith('Paused')),
    false,
  )
  await done()
})

// @obligation AC-14
void test('a paused session shows Paused in place of Working with its resume time', async () => {
  const { root, done } = await paqadProject()
  await put(root, '.baori/state.json', state([]))
  const stop = {
    error: 'rate_limit',
    change: 'c',
    stage: 'development',
    stopped_at: '2026-11-30T08:55:00.000Z',
    resets_at: '2026-11-30T14:05:00.000Z',
    auto_resume: true,
  }
  await session(root, 's', {
    hud: { usage_stop: stop, workflow: { name: 'w', started_at: '2026-11-30T08:48:30.000Z' } },
  })
  const view = renderBand(await readBand(input(root)))
  assert.ok(view.includes('Paused, resumes at 14:05'))
  assert.ok(view.some((line) => line.startsWith('Elapsed 12 min')))
  assert.equal(view.includes('Working'), false)
  await done()
})

void test('an unknown estimate and an unknown Build part with no start read as one unknown line', () => {
  const read = live({ startedAt: null, estimate: null, estimateUnknown: true, stageUnknown: true })
  assert.deepEqual(paqadLines(read, at(12), 'UTC'), ['Paqad status unknown'])
})
