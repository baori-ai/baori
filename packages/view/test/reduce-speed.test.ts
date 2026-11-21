import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { reduceAll, reduceRun } from '../src/state/reduce-run.js'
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

const timed = (events: readonly Event[]): number => {
  const start = performance.now()
  reduceAll(events)
  return performance.now() - start
}

void test('AC-42: the reducer takes 1,000 events in under 100 ms', () => {
  const events = thousand()
  assert.equal(reduceAll(events).order.length, 500)
  const spent = Math.min(...Array.from({ length: 5 }, () => timed(events)))
  assert.ok(spent < 100, `its best of five warm runs took ${String(spent)} ms`)
})

void test('AC-42: a fold adds steps in place only to what it made, never to a run held before or after it', () => {
  const events = thousand()
  const before = reduceAll(events.slice(0, 10))
  const held = { steps: { ...before.steps }, order: [...before.order] }
  const after = reduceAll(events.slice(10), before)
  assert.deepEqual({ steps: before.steps, order: before.order }, held)
  assert.equal(after.order.length, 500)
  const kept = { steps: { ...after.steps }, order: [...after.order] }
  const next = reduceRun(
    after,
    made(1001, { type: 'STEP_STARTED', stepName: 'late', step: stepRef('late') }),
  )
  assert.deepEqual({ steps: after.steps, order: after.order }, kept)
  assert.equal(next.order.length, 501)
})

void test('AC-42: folding events runs no layout, as the state folder imports no diagram code', () => {
  const folder = join(packageRoot, 'src/state')
  const files = readdirSync(folder, { withFileTypes: true, recursive: true }).filter((entry) =>
    entry.isFile(),
  )
  for (const entry of files) {
    const file = join(entry.parentPath, entry.name)
    assert.doesNotMatch(readFileSync(file, 'utf8'), /diagram\//, file)
  }
})
