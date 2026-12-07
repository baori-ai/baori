import assert from 'node:assert/strict'
import { test } from 'node:test'

import { EmptyState } from '../src/components/EmptyState.js'
import { Header } from '../src/components/Header.js'
import { Notices } from '../src/components/Notices.js'
import { RunClock } from '../src/components/RunClock.js'
import type { Clock } from '../src/data/clock.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { render } from './draw-support.js'
import { made, refundEvents, refundPlan } from './events-support.js'

const noop = (): void => undefined
const clock: Clock = { now: () => 5000, every: () => noop, after: () => noop }
const header = (state: ViewState) =>
  render(Header, {
    state,
    clock,
    showPlay: true,
    playing: true,
    onPlay: noop,
    onExplain: noop,
    plan: refundPlan(),
    technical: { on: false, toggle: noop },
  })

void test('AC-39: the fakes pill shows for a fakes guard and never for a run in live mode', () => {
  const fakes = header({ ...emptyView, mode: 'fakes' })
  assert.ok(fakes.includes('fakes only, no network, no keys'))
  const live = header({ ...emptyView, mode: 'fakes', run: { ...emptyView.run, mode: 'live' } })
  assert.ok(!live.includes('fakes only'))
})

void test('the header has a Technical switch that says whether it is on', () => {
  const drawn = header(emptyView)
  assert.match(drawn, /data-switch="technical"/)
  assert.match(
    drawn,
    /aria-pressed="false"[^>]*data-switch="technical"|data-switch="technical"[^>]*aria-pressed="false"/,
  )
})

void test('AC-37: a guard reporting allowRemote shows the sindoor line, and with it false none', () => {
  const remote = render(Notices, { state: { ...emptyView, allowRemote: true } })
  assert.ok(remote.includes('notice-danger'))
  assert.ok(remote.includes('Anyone who can reach this page can answer'))
  assert.ok(!render(Notices, { state: emptyView }).includes('Anyone'))
})

void test('FR-52: the agent name and step counter draw, and a play button only when asked', () => {
  const markup = header(emptyView)
  assert.ok(
    markup.includes('<h1 class="title" tabindex="-1" data-page-title="living-view">Refund</h1>'),
  )
  assert.ok(markup.includes('0 of 16 steps'), 'AC-50: one count, the numbered steps')
  const bare = render(Header, {
    state: emptyView,
    clock,
    showPlay: false,
    playing: true,
    onPlay: noop,
    onExplain: noop,
    technical: { on: true, toggle: noop },
  })
  assert.ok(!bare.includes('class="play"'))
  assert.ok(bare.includes('>Baori</h1>'))
  assert.ok(bare.includes('0 of 0 steps'))
})

void test('AC-60 FR-52: while a story is told the title bar is calm, one mode pill and no counters', () => {
  const calm = render(Header, {
    state: { ...emptyView, replay: true },
    clock,
    showPlay: false,
    playing: true,
    onPlay: noop,
    onExplain: noop,
    technical: { on: false, toggle: noop },
    story: true,
  })
  assert.ok(calm.includes('Replay · no tokens spent'))
  assert.ok(!calm.includes('data-counter="steps"'))
  assert.ok(calm.includes('class="quiet"'))
  assert.ok(calm.includes('data-switch="technical"'))
})

void test('FR-53: the empty state teaches the first run in one sentence and one button', () => {
  const markup = render(EmptyState, { onPlay: noop })
  assert.equal(markup.split('<p').length - 1, 1)
  assert.equal(markup.split('<button').length - 1, 1)
})

void test('FR-37: the stated run sentence, an unknown event and a gone guard or stream are one sentence each', () => {
  const failed = reduceAll([made(1, { type: 'RUN_ERROR', message: 'gone\nat stack' })])
  const markup = render(Notices, {
    state: {
      ...emptyView,
      run: { ...failed, unknown: ['new.thing'] },
      guardGone: true,
      streamGone: true,
      nextPlanReady: true,
      notice: 'hello',
      replay: true,
    },
  })
  assert.ok(markup.includes('failed: gone'))
  assert.ok(!markup.includes('at stack'))
  assert.ok(markup.includes('new.thing'))
  assert.ok(markup.includes('The guard is not answering'))
  assert.ok(markup.includes('The stream of this run dropped'))
  assert.ok(markup.includes('A new plan is ready for the next run'))
  assert.ok(markup.includes('Replay of a stored run'))
  assert.ok(markup.includes('hello'))
})

void test('FR-34: the clock draws from the run, passed a clock and read at the last event when stopped', () => {
  const run = reduceAll(refundEvents())
  assert.ok(render(RunClock, { run, ticking: false, clock }).includes('01:02'))
  const ticking = render(RunClock, {
    run: { ...run, finishedAt: undefined } as never,
    ticking: true,
    clock,
  })
  assert.ok(ticking.includes('data-clock="run"'))
})
