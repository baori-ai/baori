import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compile, kindOf, refuses } from './__fixtures__/compile.js'

void test('AC-115: a slow tool compiles to slow true and a 1 hour deadline', async () => {
  const step = kindOf(await compile('flows/slow.ts', 'SlowDefault'), 'verifyIdentity', 'tool')
  assert.equal(step.slow, true)
  assert.equal(step.deadline, '1h')
  const keys = Object.keys(step)
  assert.deepEqual(keys.slice(-2), ['slow', 'deadline'])
})

void test('AC-115: withinHours(2) and withinMinutes(30) on the slow tool line change its deadline', async () => {
  const hours = kindOf(await compile('flows/slow.ts', 'SlowHours'), 'verifyIdentity', 'tool')
  const minutes = kindOf(await compile('flows/slow.ts', 'SlowMinutes'), 'verifyIdentity', 'tool')
  assert.equal(hours.deadline, '2h')
  assert.equal(minutes.deadline, '30m')
})

void test('AC-115: a within on a quick tool or a code step is refused at build with a sentence', async () => {
  const quick = await refuses(compile('flows/slow.ts', 'QuickWithin'), 'within-not-slow')
  assert.match(
    quick,
    /^FindOrder .* has \.within\.\.\.\(\), but only an approval or a slow tool waits/,
  )
  assert.match(quick, /declare readonly slow = true on the tool\.$/)
  const code = await refuses(compile('flows/slow.ts', 'CodeWithin'), 'within-not-slow')
  assert.match(code, /^Tally /)
})

void test('AC-115: a quick tool carries neither slow nor deadline', async () => {
  const step = kindOf(await compile('flows/time.ts', 'Waits'), 'order', 'tool')
  assert.equal('slow' in step, false)
  assert.equal('deadline' in step, false)
})

void test('AC-34: a slow tool declaring checkBack compiles the interval into plan.json', async () => {
  const step = kindOf(await compile('flows/slow.ts', 'Checked'), 'checkIdentity', 'tool')
  assert.equal(step.checkBack, '5m')
  assert.equal(step.deadline, '1h')
})

void test('AC-30: checkBack under one minute or on a quick tool stops the build', async () => {
  const short = await refuses(compile('flows/slow.ts', 'CheckedTooOften'), 'check-back-too-short')
  assert.match(short, /checkBack = '30s'.*at least one minute/)
  const quick = await refuses(compile('flows/slow.ts', 'QuickChecked'), 'check-back-not-slow')
  assert.match(quick, /^QuickCheck .* declares checkBack, but only a slow tool waits/)
})
