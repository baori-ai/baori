import assert from 'node:assert/strict'
import { test } from 'node:test'

import { fromOf, startedAt, timeShown } from '../src/state/search/run-times.js'
import { inZone } from './support/zone-support.js'

void test('AC-21: a start reads in the zone of the viewer, with the zone named, hours from 00 to 23', () => {
  inZone('Europe/Amsterdam', () => {
    assert.equal(startedAt('2026-12-30T09:34:11.648744Z'), '2026-12-30 10:34 CET')
    assert.equal(startedAt('2026-07-01T09:05:00Z'), '2026-07-01 11:05 CEST')
    assert.equal(startedAt('2026-12-30T10:34:11+01:00'), '2026-12-30 10:34 CET')
    assert.equal(startedAt('2026-12-30T23:30:00Z'), '2026-12-31 00:30 CET')
    assert.equal(startedAt('2026-12-30T22:59:59Z'), '2026-12-30 23:59 CET')
  })
  inZone('America/New_York', () => {
    assert.equal(startedAt('2026-12-30T02:15:00Z'), '2026-12-29 21:15 GMT-5')
  })
})

void test('AC-21: the two 02:30 times of the night the clocks go back read apart', () => {
  inZone('Europe/Amsterdam', () => {
    assert.equal(startedAt('2026-10-25T00:30:00Z'), '2026-10-25 02:30 CEST')
    assert.equal(startedAt('2026-10-25T01:30:00Z'), '2026-10-25 02:30 CET')
  })
})

void test('AC-21: a start that cannot be read says not recorded and names no zone', () => {
  inZone('Europe/Amsterdam', () => {
    assert.equal(startedAt(''), 'not recorded')
    assert.equal(startedAt('soon'), 'not recorded')
  })
})

void test('AC-22: each time choice starts at the midnight of the viewer, by calendar days', () => {
  inZone('Europe/Amsterdam', () => {
    const now = new Date('2026-12-04T15:30:00Z')
    assert.equal(fromOf('', now), '')
    assert.equal(fromOf('today', now), '2026-12-03T23:00:00.000Z')
    assert.equal(fromOf('week', now), '2026-11-27T23:00:00.000Z')
    assert.equal(fromOf('month', now), '2026-11-04T23:00:00.000Z')
    const pastMidnight = new Date('2026-12-04T23:30:00Z')
    assert.equal(fromOf('today', pastMidnight), '2026-12-04T23:00:00.000Z')
  })
})

void test('AC-22: a time choice over a clock change still starts at midnight', () => {
  inZone('Europe/Amsterdam', () => {
    const autumn = new Date('2026-10-28T11:00:00Z')
    assert.equal(fromOf('week', autumn), '2026-10-21T22:00:00.000Z')
    const spring = new Date('2026-03-31T10:00:00Z')
    assert.equal(fromOf('week', spring), '2026-03-24T23:00:00.000Z')
    assert.equal(fromOf('today', new Date('2026-10-25T20:00:00Z')), '2026-10-24T22:00:00.000Z')
    assert.equal(fromOf('today', new Date('2026-03-29T20:00:00Z')), '2026-03-28T23:00:00.000Z')
  })
})

void test('AC-143: a from filter that is no choice of the viewer shows as Since with its time, never Any time', () => {
  inZone('Europe/Amsterdam', () => {
    const now = new Date('2026-12-04T15:30:00Z')
    assert.deepEqual(timeShown('', now), { choice: '' })
    assert.deepEqual(timeShown('2026-12-03T23:00:00Z', now), { choice: 'today' })
    assert.deepEqual(timeShown(fromOf('month', now), now), { choice: 'month' })
    const since = (from: string) => timeShown(from, now)
    assert.deepEqual(since('2026-12-04T00:00:00.000Z'), {
      choice: 'since',
      since: 'Since 2026-12-04 01:00 CET',
    })
    assert.deepEqual(since('2026-12-04T05:00:00Z').since, 'Since 2026-12-04 06:00 CET')
    assert.deepEqual(since('2026-12-02T23:00:00Z').since, 'Since 2026-12-03 00:00 CET')
    assert.deepEqual(since('soon').since, 'Since soon')
  })
})
