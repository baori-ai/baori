import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { StreamDetail } from '../src/components/panel/detail/StreamDetail.js'
import type { Clock } from '../src/data/clock.js'
import { openStream, type StreamSource } from '../src/data/sse.js'
import { reduceAll } from '../src/state/reduce-run.js'
import type { StepState } from '../src/state/run-state.js'
import { ordered } from '../src/state/story/beats.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import {
  isLiveOnly,
  joinedText,
  newestWords,
  streamState,
  textHidden,
} from '../src/state/stream/text.js'
import { render } from './draw-support.js'
import { custom, made, refundEvents, refundPlan, stepRef } from './events-support.js'

const step = stepRef('draft', 'ai')
const live = (sequence: number, text: string, attempt = 1): Event => ({
  type: 'CUSTOM',
  timestamp: 2000 + sequence,
  runId: 'run_x',
  name: 'model.text',
  value: { step, attemptId: `draft/${String(attempt)}`, sequence, text },
})
const started = made(1, { type: 'RUN_STARTED', agent: 'refund', version: '1', mode: 'live' })
const stepStarted = made(2, { type: 'STEP_STARTED', step })
const attempt = (seq: number, number: number, outcome: string): Event =>
  custom(seq, 'model.attempt', { step, attempt: number, outcome })
const draftOf = (events: readonly Event[]): StepState | undefined => reduceAll(events).steps.draft

void test('FR-50: the view joins streamed pieces in sequence order and drops a repeat', () => {
  const draft = draftOf([started, stepStarted, live(2, ' you'), live(1, 'Thank'), live(2, ' you')])
  assert.ok(draft?.stream !== undefined)
  assert.equal(joinedText(draft.stream), 'Thank you')
  assert.equal(streamState(draft), 'writing')
})

void test('FR-56: streamed text waits for first words, writes, and is done when its attempt answered', () => {
  assert.equal(streamState(draftOf([started, stepStarted])), 'waiting')
  assert.equal(streamState(draftOf([started, stepStarted, live(1, 'Th')])), 'writing')
  assert.equal(
    streamState(draftOf([started, stepStarted, live(1, 'Th'), attempt(3, 1, 'answered')])),
    'done',
  )
  assert.equal(streamState(undefined), undefined)
  assert.equal(
    streamState(
      reduceAll([started, made(2, { type: 'STEP_STARTED', step: stepRef('x') })]).steps.x,
    ),
    undefined,
  )
  const finished = made(4, { type: 'STEP_FINISHED', step, status: 'done' })
  assert.equal(streamState(draftOf([started, stepStarted, finished])), undefined)
})

void test('AC-32: a broken stream leaves its partial text marked cut off, and the retry starts afresh', () => {
  const broken = [started, stepStarted, live(1, '{"reply":"Tha'), attempt(3, 1, 'timeout')]
  assert.equal(streamState(draftOf(broken)), 'cut')
  const markup = render(StreamDetail, { state: draftOf(broken) })
  assert.match(markup, /Cut off: this partial text is not the answer/)
  assert.match(markup, /data-partial="yes"/)
  const retried = draftOf([...broken, live(1, '{"re', 2)])
  assert.ok(retried?.stream !== undefined)
  assert.equal(retried.stream.attemptId, 'draft/2')
  assert.equal(joinedText(retried.stream), '{"re')
  const again = draftOf([...broken, live(1, 'New')])
  assert.equal(again?.stream?.ended, undefined, 'the same attempt id after it ended starts afresh')
  const failed = draftOf([
    started,
    stepStarted,
    live(1, 'x'),
    made(4, { type: 'STEP_FINISHED', step, status: 'failed' }),
  ])
  assert.equal(streamState(failed), 'cut')
  const other = draftOf([started, stepStarted, live(1, 'x'), attempt(3, 2, 'answered')])
  assert.equal(streamState(other), 'writing', 'another attempt ends nothing of this one')
  const bad = draftOf([
    started,
    stepStarted,
    custom(3, 'model.text', { step, attemptId: 'draft/1' }),
  ])
  assert.equal(bad?.stream, undefined)
})

void test('AC-33: a step whose data is not public writes with no words shown', () => {
  const personal = {
    type: 'object',
    properties: { reply: { type: 'string', dataClass: 'personal' } },
  }
  assert.equal(textHidden(personal), true)
  assert.equal(textHidden({ properties: { reply: { dataClass: 'public' } }, anyOf: [{}] }), false)
  assert.equal(textHidden(undefined), false)
  const running = draftOf([started, stepStarted])
  assert.equal(streamState(running, true), 'writing')
  const markup = render(StreamDetail, {
    state: draftOf([started, stepStarted, live(1, 'secret')]),
    hidden: true,
  })
  assert.ok(!markup.includes('secret'))
  assert.match(markup, />Writing</)
})

void test('AC-34: streamed markup shows as plain text', () => {
  const markup = render(StreamDetail, {
    state: draftOf([started, stepStarted, live(1, '<script>alert(1)</script><b>bold</b>')]),
  })
  assert.ok(!markup.includes('<script>'))
  assert.ok(!markup.includes('<b>'))
  assert.match(markup, /&lt;script&gt;alert\(1\)&lt;\/script&gt;&lt;b&gt;bold&lt;\/b&gt;/)
})

void test('AC-36: only a change of state is announced politely, and nothing types itself out', async () => {
  const markup = render(StreamDetail, {
    state: draftOf([started, stepStarted, live(1, 'Thank you')]),
  })
  assert.match(markup, /<p class="stream-state" role="status" aria-live="polite">Writing<\/p>/)
  assert.match(markup, /<pre class="stream-text">Thank you<\/pre>/)
  assert.equal(markup.split('aria-live').length - 1, 1, 'the words are not in a live region')
  for (const file of ['panel.css', 'diagram.css']) {
    const css = await readFile(new URL(`../src/styles/${file}`, import.meta.url), 'utf8')
    for (const rule of css.matchAll(/\.(?:stream|node-stream)[^{]*\{[^}]*\}/g))
      assert.ok(!/animation|transition/.test(rule[0]), `${file} animates streamed text: ${rule[0]}`)
  }
  assert.equal(render(StreamDetail, { state: undefined }), '')
})

void test('FR-57: the live line on a step holds the newest words, short', () => {
  assert.equal(newestWords('a  short\nline'), 'a short line')
  const long = 'one two three four five six seven eight nine ten eleven twelve thirteen'
  const line = newestWords(long, 20)
  assert.ok(line.startsWith('…') && line.endsWith('thirteen') && line.length <= 21)
  assert.equal(newestWords('x'.repeat(30), 10), `…${'x'.repeat(10)}`)
})

void test('AC-35: a replay plays from recorded events only, its captions from the fixed templates', () => {
  const recorded = refundEvents()
  const plain = buildStory(refundPlan(), recorded, { pace: PACES.normal, reduced: false })
  assert.ok(!recorded.some(isLiveOnly), 'the recorded log holds no model.text')
  const withText = [...recorded.slice(0, 3), live(1, 'noise'), ...recorded.slice(3)]
  const told = buildStory(refundPlan(), withText, { pace: PACES.normal, reduced: false })
  assert.deepEqual(
    told.beats.map(({ caption }) => caption),
    plain.beats.map(({ caption }) => caption),
  )
  assert.ok(!told.beats.some(({ caption }) => caption.includes('noise')))
})

void test('FR-55: streamed text keeps its place after the event before it and moves no seq', () => {
  const sorted = ordered([
    started,
    live(1, 'a'),
    stepStarted,
    live(2, 'b'),
    made(3, { type: 'STEP_STARTED', step: stepRef('x') }),
  ])
  assert.deepEqual(
    sorted.map((event) => event.seq ?? 'live'),
    [1, 'live', 2, 'live', 3],
  )
  const run = reduceAll([started, stepStarted, live(1, 'a')])
  assert.equal(run.lastSeq, 2)
  assert.equal(
    reduceAll([made(3, { type: 'STEP_STARTED', step: stepRef('y') })], run).steps.y?.status,
    'running',
  )
})

void test('FR-55: the stream resumes from the last stored seq, not counting streamed text', () => {
  const opened: string[] = []
  const sources: StreamSource[] = []
  const noop = (): void => undefined
  let retry: (() => void) | undefined
  const clock: Clock = {
    now: () => 0,
    every: () => noop,
    after: (_ms, run) => {
      retry = run
      return noop
    },
  }
  const seen: Event[] = []
  openStream(
    {
      url: '/api/runs/r/events',
      from: 0,
      clock,
      make: (url) => {
        opened.push(url)
        const source: StreamSource = { onmessage: null, onerror: null, onopen: null, close: noop }
        sources.push(source)
        return source
      },
    },
    { onEvent: (event) => seen.push(event), onGone: noop, onBack: noop },
  )
  const first = sources[0]
  assert.ok(first !== undefined)
  first.onmessage?.({ data: JSON.stringify(stepStarted) })
  first.onmessage?.({ data: JSON.stringify(live(1, 'a')) })
  first.onmessage?.({ data: JSON.stringify(live(2, 'b')) })
  first.onerror?.()
  retry?.()
  assert.deepEqual(opened, ['/api/runs/r/events?from=0', '/api/runs/r/events?from=3'])
  assert.equal(seen.length, 3)
})
