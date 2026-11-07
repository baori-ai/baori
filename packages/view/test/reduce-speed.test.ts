import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { reduceAll } from '../src/state/reduce-run.js'
import { packageRoot } from './bundle-support.js'
import { made, stepRef } from './events-support.js'

const thousand = (): Event[] =>
  Array.from({ length: 1000 }, (_, at) =>
    made(at + 1, {
      type: at % 2 === 0 ? 'STEP_STARTED' : 'STEP_FINISHED',
      stepName: `s${String(Math.floor(at / 2))}`,
      step: stepRef(`s${String(Math.floor(at / 2))}`),
      status: 'done',
    }),
  )

void test('AC-42: the reducer takes 1,000 events in under 100 ms', () => {
  const events = thousand()
  const start = performance.now()
  const run = reduceAll(events)
  const spent = performance.now() - start
  assert.equal(run.order.length, 500)
  assert.ok(spent < 100, `it took ${String(spent)} ms`)
})

void test('AC-42: folding events runs no layout, as the state folder imports no diagram code', () => {
  const folder = join(packageRoot, 'src/state')
  for (const name of readdirSync(folder)) {
    assert.doesNotMatch(readFileSync(join(folder, name), 'utf8'), /diagram\//, name)
  }
})
