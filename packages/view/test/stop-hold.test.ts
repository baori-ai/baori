import assert from 'node:assert/strict'
import { test } from 'node:test'

import { controlTable, type Controls } from '@baori/contract'

import { openStream, type StreamSource } from '../src/data/sse.js'
import { StopHold } from '../src/data/hold/stop-hold.js'
import {
  capacityLines,
  lastKnownLines,
  NOT_LOWERED,
  NOT_RESTORED,
  readsOnlyControls,
} from '../src/state/controls/capacity.js'
import { bannerOf } from '../src/state/controls/controls.js'

const read = (state: Controls['state'], capacity?: Controls['capacity']): Controls => ({
  state,
  table: controlTable,
  ...(capacity === undefined ? {} : { capacity }),
})

const stop = { action: 'emergencyStop', revision: 1 } as const

void test('AC-91: a stream closes when the hold begins and goes on from its last event when it ends', () => {
  const hold = new StopHold()
  const opened: { url: string; source: StreamSource; closed: boolean }[] = []
  const make = (url: string): StreamSource => {
    const one = { url, closed: false } as (typeof opened)[number]
    one.source = {
      onmessage: null,
      onerror: null,
      onopen: null,
      close: () => {
        one.closed = true
      },
    }
    opened.push(one)
    return one.source
  }
  const clock = { now: () => 0, every: () => () => undefined, after: () => () => undefined }
  const listener = { onEvent: () => undefined, onGone: () => undefined, onBack: () => undefined }
  const close = openStream({ url: '/events', from: 0, clock, make, hold }, listener)
  opened[0]?.source.onmessage?.({ data: JSON.stringify({ type: 'CUSTOM', seq: 6 }) })
  hold.set(true)
  hold.set(true)
  assert.deepEqual([opened.length, opened[0]?.closed], [1, true])
  hold.set(false)
  assert.deepEqual([opened.length, opened[1]?.url], [2, '/events?from=7'])
  close()
  hold.set(true)
  hold.set(false)
  assert.deepEqual([opened.length, opened[1]?.closed], [2, true])

  hold.set(true)
  const late = openStream({ url: '/late', from: 0, clock, make, hold }, listener)
  assert.equal(opened.length, 2)
  hold.set(false)
  assert.equal(opened.length, 3)
  late()
})

void test('AC-91: the capacity and the last known state have their own words', () => {
  assert.deepEqual(capacityLines(read(stop)), [])
  assert.deepEqual(capacityLines(read(stop, 'lowered')), [])
  assert.deepEqual(capacityLines(read(stop, 'notLowered')), [NOT_LOWERED])
  assert.equal(bannerOf(read(stop, 'restoreFailed')).lines[1], NOT_RESTORED)
  assert.deepEqual(lastKnownLines(undefined), [])
  assert.deepEqual(lastKnownLines(read({ action: 'none', revision: 0 })), [
    'Last known: every agent was running normally.',
  ])
  assert.deepEqual(lastKnownLines(read({ ...stop, at: '2026-12-30T12:00:00Z' })), [
    'Last known: Emergency stop, applied at 2026-12-30T12:00:00Z.',
  ])
  assert.deepEqual(lastKnownLines(read({ action: 'stop', revision: 1 })), ['Last known: Stop.'])
  const unnamed = { ...read(stop), table: { ...controlTable, rows: [] } }
  assert.deepEqual(lastKnownLines(unnamed), ['Last known: emergencyStop.'])
  assert.equal(readsOnlyControls(read(stop, 'lowered')), true)
  assert.equal(readsOnlyControls(read(stop)), false)
  assert.equal(readsOnlyControls(undefined), false)
})
