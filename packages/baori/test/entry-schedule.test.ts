import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { BuildError, entry } from '../src/index.js'
import { takeRecorded } from '../src/entries/recorder.js'
import { checkSchedule, scheduleWords } from '../src/entries/Schedule.js'
import type { Schedule } from '../src/entries/Schedule.js'
import { Base } from './__fixtures__/shop/base.js'

afterEach(() => {
  takeRecorded()
})

const refused = (body: () => unknown, words: RegExp): void => {
  assert.throws(body, (error: unknown) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'entry-bad-schedule')
    assert.match(error.message, words)
    return true
  })
}

const finished = (build: (s: Schedule) => Schedule): void => {
  build(entry.schedule(Base))
  const [route] = takeRecorded()
  checkSchedule(route?.schedule ?? {})
}

const words = (build: (s: Schedule) => Schedule): string => {
  build(entry.schedule(Base))
  return scheduleWords(takeRecorded()[0]?.schedule ?? {})
}

void test('AC-15: out-of-range times and steps stop with a sentence', () => {
  refused(() => entry.schedule(Base).daily().at(24), /at\(24, 0\)/)
  refused(() => entry.schedule(Base).daily().at(-1), /at\(-1, 0\)/)
  refused(() => entry.schedule(Base).daily().at(6, 60), /at\(6, 60\)/)
  refused(() => entry.schedule(Base).daily().at(6.5), /at\(6.5, 0\)/)
  refused(() => entry.schedule(Base).everyMinutes(0), /divides 60/)
  refused(() => entry.schedule(Base).everyMinutes(-5), /divides 60/)
  refused(() => entry.schedule(Base).everyMinutes(7), /divides 60/)
  refused(() => entry.schedule(Base).daily().at(6).in('Mars/Olympus'), /no time zone/)
  refused(() => entry.schedule(Base).daily().hourly(), /already runs daily/)
})

void test('AC-15: no verb, daily with no at() and hourly with at() stop the build', () => {
  refused(() => {
    finished((s) => s)
  }, /has no verb/)
  refused(() => {
    finished((s) => s.daily())
  }, /says no time/)
  refused(() => {
    finished((s) => s.hourly().at(3))
  }, /takes no at/)
})

void test('AC-15: at(0) and at(23, 59) pass, and every verb finishes', () => {
  finished((s) => s.daily().at(0))
  finished((s) => s.weekdays().at(23, 59))
  for (const day of [
    'mondays',
    'tuesdays',
    'wednesdays',
    'thursdays',
    'fridays',
    'saturdays',
    'sundays',
  ] as const) {
    finished((s) => s[day]().at(7))
  }
  finished((s) => s.monthlyOnLastDay().at(6))
  finished((s) => s.everyMinutes(15))
})

void test('FR-6: a schedule says itself in words, in UTC when it names no zone', () => {
  assert.equal(
    words((s) => s.daily().at(6).in('Europe/Amsterdam')),
    'daily at 06:00 Europe/Amsterdam',
  )
  assert.equal(
    words((s) => s.hourly()),
    'hourly UTC',
  )
  assert.equal(
    words((s) => s.everyMinutes(15)),
    'every 15 minutes UTC',
  )
  assert.equal(
    words((s) => s.monthlyOnLastDay().at(23, 5)),
    'on the last day of the month at 23:05 UTC',
  )
})
