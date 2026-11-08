import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { dotMarks } from '../src/diagram/journey/dot/marks.js'
import { buildStory, type StoryBeat } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { recorded, refundEvents, refundPlan } from './events-support.js'

const storyOf = (events: Event[]) =>
  buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })

const recordedStory = (name: string) => storyOf(recorded(name))

type Story = ReturnType<typeof storyOf>

const find = (story: Story, kind: string, focus: string): StoryBeat => {
  const beat = story.beats.find((one) => one.kind === kind && one.focus === focus)
  assert.ok(beat !== undefined, `${kind} ${focus}`)
  return beat
}

const travelling = (beat: StoryBeat): number => beat.start + beat.travel / 2
const after = (beat: StoryBeat): number => beat.start + beat.travel + 10
const marksAt = (story: Story, t: number) => dotMarks(story.beats, t, story.completed)

void test('AC-2: the untrusted ring comes when the classify step lands and goes when the run stops', () => {
  const story = recordedStory('events-untrusted.jsonl')
  const classify = find(story, 'step', 'type')
  const answer = find(story, 'answer', 'largeRefund')
  assert.deepEqual(marksAt(story, travelling(classify)), { mark: 'none', untrusted: false })
  assert.deepEqual(marksAt(story, after(classify)), { mark: 'none', untrusted: true })
  assert.deepEqual(marksAt(story, answer.start - 1), { mark: 'none', untrusted: true })
  assert.deepEqual(marksAt(story, after(answer)), { mark: 'stopped', untrusted: false })
})

void test('AC-3: a failed write shows the badge from its landing through its fallback', () => {
  const story = recordedStory('events-fallback.jsonl')
  const write = find(story, 'write', 'refund')
  const fallback = find(story, 'fallback', 'refund')
  const reply = find(story, 'step', 'reply')
  assert.equal(marksAt(story, travelling(write)).mark, 'none')
  assert.equal(marksAt(story, after(write)).mark, 'failed')
  assert.equal(marksAt(story, fallback.start).mark, 'failed')
  assert.equal(marksAt(story, after(reply)).mark, 'none')
  assert.equal(story.completed, true)
})

void test('AC-4: a run stopped at a gate is stopped from the gate’s landing to the credits', () => {
  const story = recordedStory('events-fraud.jsonl')
  const gate = find(story, 'gate', 'unlessFraudOk')
  const finish = find(story, 'finish', 'end')
  const credits = find(story, 'credits', 'all')
  assert.equal(marksAt(story, travelling(gate)).mark, 'none')
  assert.equal(marksAt(story, after(gate)).mark, 'stopped')
  assert.equal(marksAt(story, after(finish)).mark, 'stopped')
  assert.equal(marksAt(story, credits.start + 100).mark, 'stopped')
  const surface = find(story, 'surface', 'fraud')
  assert.deepEqual(marksAt(story, after(surface)), { mark: 'none', untrusted: false })
})

void test('AC-4: the approved run is never stopped, failed or untrusted', () => {
  const story = storyOf(refundEvents())
  for (const beat of story.beats) {
    assert.deepEqual(marksAt(story, after(beat)), { mark: 'none', untrusted: false }, beat.focus)
  }
})

void test('a story still open has no finish, so it is never stopped', () => {
  const story = storyOf(refundEvents())
  const open = story.beats.filter(({ kind }) => kind !== 'finish' && kind !== 'credits')
  assert.equal(dotMarks(open, 1e9, false).mark, 'none')
  assert.deepEqual(dotMarks([], 0, false), { mark: 'none', untrusted: false })
})
