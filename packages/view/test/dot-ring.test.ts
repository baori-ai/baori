import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ringOf, ringPose } from '../src/diagram/journey/dot/ring.js'

const TOKENS = { wait: 2, breathe: 2400, close: 240 }

void test('AC-9: while a person decides the ring breathes around twice the dot', () => {
  const start = ringPose('deciding', { since: 0, reduced: false }, TOKENS)
  const deepest = ringPose('deciding', { since: 1200, reduced: false }, TOKENS)
  assert.deepEqual(start, { scale: 2, opacity: 0.7 })
  assert.ok(Math.abs(deepest.scale - 2.24) < 1e-9)
  assert.ok(Math.abs(deepest.opacity - 0.35) < 1e-9)
})

void test('AC-9: an approval closes the ring, and a lapse leaves it faint', () => {
  assert.deepEqual(ringPose('closing', { since: 240, reduced: false }, TOKENS), {
    scale: 1.2,
    opacity: 0,
  })
  assert.ok(ringPose('closing', { since: 120, reduced: false }, TOKENS).opacity > 0)
  assert.ok(
    Math.abs(ringPose('expired', { since: 600, reduced: false }, TOKENS).opacity - 0.4) < 1e-9,
  )
  assert.equal(ringPose('none', { since: 0, reduced: false }, TOKENS).opacity, 0)
})

void test('AC-9: under reduced motion the ring is still and half seen while waiting', () => {
  assert.deepEqual(ringPose('deciding', { since: 900, reduced: true }, TOKENS), {
    scale: 2,
    opacity: 0.6,
  })
  assert.deepEqual(ringPose('closing', { since: 0, reduced: true }, TOKENS), {
    scale: 1.2,
    opacity: 0,
  })
  assert.equal(ringPose('expired', { since: 0, reduced: true }, TOKENS).opacity, 0.4)
})

void test('each beat names its ring from its kind and its last stamp', () => {
  assert.equal(ringOf('decision', []), 'deciding')
  assert.equal(ringOf('expired', []), 'expired')
  assert.equal(ringOf('answer', [{ text: 'approved · Sara' }]), 'closing')
  assert.equal(ringOf('answer', [{ text: 'declined by Sara' }]), 'none')
  assert.equal(ringOf('step', []), 'none')
})
