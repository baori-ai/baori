import assert from 'node:assert/strict'
import { mock, test } from 'node:test'

import { realClock } from '../src/data/clock.js'

void test('FR-23: the clock seam ticks and stops, and a later call can be cancelled', () => {
  mock.timers.enable({ apis: ['setInterval', 'setTimeout', 'Date'] })
  try {
    assert.equal(typeof realClock.now(), 'number')
    let ticks = 0
    const stop = realClock.every(100, () => (ticks += 1))
    mock.timers.tick(250)
    assert.equal(ticks, 2)
    stop()
    mock.timers.tick(500)
    assert.equal(ticks, 2)
    let later = 0
    realClock.after(10, () => (later += 1))
    const cancel = realClock.after(10, () => (later += 10))
    cancel()
    mock.timers.tick(20)
    assert.equal(later, 1)
  } finally {
    mock.timers.reset()
  }
})
