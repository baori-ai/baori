import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, mock, test } from 'node:test'

import { landingOf, plansFingerprint, tickerOf, watchLanded } from '../src/cli/dev/landed-plans.js'
import { builtEntries, waysBlock } from '../src/cli/entries/ways-block.js'

const folder = mkdtempSync(join(tmpdir(), 'baori-landed-'))
after(() => {
  rmSync(folder, { recursive: true, force: true })
})

void test('AC-19: a file replaced with equal bytes still changes the fingerprint', () => {
  const file = join(folder, 'refund.json')
  writeFileSync(file, '{}')
  utimesSync(file, new Date(1000), new Date(1000))
  const before = plansFingerprint(folder)
  utimesSync(file, new Date(2000), new Date(2000))
  assert.notEqual(plansFingerprint(folder), before)
})

void test('AC-18: only direct json files count, and a missing folder reads as empty', () => {
  const before = plansFingerprint(folder)
  writeFileSync(join(folder, '.refund.json.1.tmp'), 'x')
  writeFileSync(join(folder, '.hidden.json'), 'x')
  writeFileSync(join(folder, 'notes.txt'), 'x')
  assert.equal(plansFingerprint(folder), before)
  assert.equal(plansFingerprint(join(folder, 'nope')), '')
})

void test('AC-18: a new set lands only once two reads agree', () => {
  let current = 'a'
  const landed = landingOf(() => current)
  assert.equal(landed(), false)
  current = 'b'
  assert.equal(landed(), false)
  current = 'c'
  assert.equal(landed(), false)
  assert.equal(landed(), true)
  assert.equal(landed(), false)
})

void test('FR-14: a baseline handed in stands, so a set that landed since it was read lands', () => {
  const landed = landingOf(() => 'after', 'before')
  assert.equal(landed(), false)
  assert.equal(landed(), true)
})

void test('AC-18: a set going back before it settles lands nothing', () => {
  let current = 'a'
  const landed = landingOf(() => current)
  current = 'b'
  assert.equal(landed(), false)
  current = 'a'
  assert.equal(landed(), false)
  current = 'b'
  assert.equal(landed(), false)
  assert.equal(landed(), true)
})

void test('AC-20: a tick that asks again runs the same set once more with nothing new landed', async () => {
  const answers: ('done' | 'again')[] = ['again', 'done']
  let offered = 0
  let after = 0
  const tick = tickerOf({
    landed: () => offered === 0,
    onLanded: () => {
      offered += 1
      return Promise.resolve(answers.shift() ?? 'done')
    },
    afterTick: () => {
      after += 1
      return Promise.resolve()
    },
  })
  await tick()
  await tick()
  await tick()
  assert.equal(offered, 2)
  assert.equal(after, 3)
})

void test('AC-20: a swap refused every time is offered a bounded number of tries, the last one marked', async () => {
  const lasts: boolean[] = []
  const tick = tickerOf({
    landed: () => lasts.length === 0,
    onLanded: (last) => {
      lasts.push(last)
      return Promise.resolve(last ? 'done' : 'again')
    },
    afterTick: () => Promise.resolve(),
  })
  for (let at = 0; at < 20; at += 1) await tick()
  assert.deepEqual(lasts, [false, false, false, false, true])
})

void test('AC-20: a new landing after a refused set starts its own tries', async () => {
  let fresh = true
  const lasts: boolean[] = []
  const tick = tickerOf({
    landed: () => {
      const now = fresh
      fresh = false
      return now
    },
    onLanded: (last) => {
      lasts.push(last)
      return Promise.resolve(last ? 'done' : 'again')
    },
    afterTick: () => Promise.resolve(),
  })
  for (let at = 0; at < 7; at += 1) await tick()
  fresh = true
  await tick()
  assert.equal(lasts.length, 6)
  assert.equal(lasts.at(-1), false)
})

void test('AC-18: a tick under way is shared, never run twice over itself', async () => {
  let offered = 0
  const tick = tickerOf({
    landed: () => true,
    onLanded: () => {
      offered += 1
      return Promise.resolve('done' as const)
    },
    afterTick: () => Promise.resolve(),
  })
  await Promise.all([tick(), tick()])
  assert.equal(offered, 1)
})

void test('AC-18: the timer ticks until stopped, and an error reaches the caller', async () => {
  mock.timers.enable({ apis: ['setInterval'] })
  try {
    const errors: unknown[] = []
    let ticks = 0
    const stop = watchLanded(
      {
        landed: () => {
          ticks += 1
          throw new Error('unreadable')
        },
        onLanded: () => Promise.resolve('done'),
        afterTick: () => Promise.resolve(),
      },
      (error) => errors.push(error),
    )
    mock.timers.tick(1000)
    await stop()
    assert.ok(ticks >= 1)
    const heard = errors.length
    assert.ok(heard >= 1)
    mock.timers.tick(5000)
    await Promise.resolve()
    assert.equal(errors.length, heard)
  } finally {
    mock.timers.reset()
  }
})

void test('AC-27: a change to the ways in alone lands, and the dev block reads them back', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-ways-'))
  const plans = join(root, 'plans')
  mkdirSync(plans)
  const before = plansFingerprint(plans)
  assert.deepEqual(builtEntries(root).routes, [])
  writeFileSync(join(root, 'entries.json'), '{"entries":1,"routes":[]}')
  assert.notEqual(plansFingerprint(plans), before)
  writeFileSync(join(root, 'entries.json'), '{"entries":2}')
  assert.deepEqual(waysBlock(builtEntries(root)), [
    'Nothing is reachable from outside: no agent has a route. Add one in entries/, such as entries/agents.ts.',
  ])
  rmSync(root, { recursive: true, force: true })
})
