import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import type { Clock } from '../src/data/clock.js'
import { openStream, readStored, RETRY_MS, type StreamSource } from '../src/data/sse.js'

class FakeSource implements StreamSource {
  onmessage: StreamSource['onmessage'] = null
  onerror: StreamSource['onerror'] = null
  onopen: StreamSource['onopen'] = null
  closed = false
  readonly close = (): void => {
    this.closed = true
  }
  send(fields: object): void {
    this.onmessage?.({ data: JSON.stringify(fields) })
  }
}

const harness = () => {
  const sources: { url: string; source: FakeSource }[] = []
  const later: { ms: number; work: () => void; cancelled: boolean }[] = []
  const clock: Clock = {
    now: () => 0,
    every: () => () => undefined,
    after: (ms, work) => {
      const held = { ms, work, cancelled: false }
      later.push(held)
      return () => {
        held.cancelled = true
      }
    },
  }
  const make = (url: string): StreamSource => {
    const source = new FakeSource()
    sources.push({ url, source })
    return source
  }
  const at = (index: number): FakeSource => {
    const found = sources[index]
    if (found === undefined) throw new Error('no such source')
    return found.source
  }
  const heard: Event[] = []
  const said: string[] = []
  const listener = {
    onEvent: (event: Event) => heard.push(event),
    onGone: () => said.push('gone'),
    onBack: () => said.push('back'),
  }
  const place = { url: '/events', from: 0, clock, make }
  return { sources, later, heard, said, listener, place, at }
}

void test('FR-36: the stream closes itself on RUN_FINISHED and on RUN_ERROR', () => {
  for (const type of ['RUN_FINISHED', 'RUN_ERROR']) {
    const { at, heard, listener, place } = harness()
    openStream(place, listener)
    const source = at(0)
    source.send({ type: 'STEP_STARTED', seq: 1 })
    assert.equal(source.closed, false)
    source.send({ type, seq: 2 })
    assert.equal(source.closed, true)
    assert.equal(heard.length, 2)
  }
})

void test('AC-28: when the stream drops it says so once, and resumes from the last event seen', () => {
  const { at, sources, later, heard, said, listener, place } = harness()
  openStream(place, listener)
  const first = at(0)
  first.send({ type: 'STEP_STARTED', seq: 7 })
  first.onerror?.()
  assert.equal(first.closed, true)
  assert.deepEqual(said, ['gone'])
  assert.equal(later.at(0)?.ms, RETRY_MS)
  later.at(0)?.work()
  assert.equal(sources.at(1)?.url, '/events?from=8')
  at(1).onerror?.()
  assert.deepEqual(said, ['gone'])
  later.at(1)?.work()
  at(2).onopen?.()
  assert.deepEqual(said, ['gone', 'back'])
  at(2).send({ type: 'STEP_FINISHED', seq: 8 })
  assert.equal(heard.length, 2)
})

void test('FR-36: an open with nothing gone says nothing, and closing cancels a retry', () => {
  const { sources, later, said, listener, place } = harness()
  const close = openStream(place, listener)
  sources[0]?.source.onopen?.()
  assert.deepEqual(said, [])
  sources[0]?.source.onerror?.()
  close()
  assert.equal(later[0]?.cancelled, true)
})

void test('FR-37: an event with no seq keeps the place it had', () => {
  const { sources, later, listener, place } = harness()
  openStream({ ...place, from: 3 }, listener)
  sources[0]?.source.send({ type: 'STEP_STARTED' })
  sources[0]?.source.onerror?.()
  later[0]?.work()
  assert.equal(sources[1]?.url, '/events?from=4')
})

void test('AC-30: reading a stored run gives its events to the last one and closes', async () => {
  const { at, place } = harness()
  const read = readStored(place)
  const source = at(0)
  source.send({ type: 'RUN_STARTED', seq: 1 })
  source.send({ type: 'RUN_FINISHED', seq: 2 })
  assert.equal((await read).length, 2)
  assert.equal(source.closed, true)
})

void test('FR-53: a stored run that cannot be read is one plain sentence', async () => {
  const { sources, place } = harness()
  const read = readStored(place)
  sources[0]?.source.onerror?.()
  await assert.rejects(read, /could not be read/)
})

void test('FR-37: with no maker given it reads the stream with fetch and sends the dev key', () => {
  const asked: [string, string][] = []
  const held = globalThis.fetch
  globalThis.fetch = ((url: string, init: RequestInit) => {
    asked.push([url, (init.headers as Record<string, string>).authorization ?? ''])
    return new Promise<Response>(() => undefined)
  }) as typeof fetch
  try {
    const { clock } = { clock: harness().place.clock }
    openStream({ url: '/e', from: 2, clock }, harness().listener)()
    void readStored({ url: '/s', from: 0, clock })
    assert.deepEqual(asked, [
      ['/e?from=2', 'Bearer DEV_KEY'],
      ['/s?from=0', 'Bearer DEV_KEY'],
    ])
  } finally {
    globalThis.fetch = held
  }
})
