import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Slice H4 (with the W0 seam): per-item slim context, ruling Q9, TD-01M7SXQT2PFBD1QXCE230HNHQR.
// @obligation SD-12
const engine = (name: string): string => `internal/engine/${name}`
const root = join(import.meta.dirname, '..')
const tdFile = join(root, 'docs/instructions/tech-debt/TD-01M7SXQT2PFBD1QXCE230HNHQR.md')

// @obligation AC-1
void test(
  'AC-1: the W0 context seam keeps the full snapshot for every step call',
  goProof(engine('TestAC1ContextSeamKeepsTheFullSnapshot')),
)

// @obligation AC-38
void test(
  'AC-38: worker bytes at 400 items are at most 2.2 times those at 200',
  goProof(engine('TestAC38WorkerBytesGrowLinearly')),
)

// @obligation AC-39
void test(
  'AC-39: a worker that lost its context answers context-unknown, gets it again, and step code reads every earlier value',
  goProof(
    engine('TestAC39ContextUnknownResendsFullContext'),
    'internal/worker/TestAC39AHeldContextIsLaidUnderEachCallAndAMissIsContextUnknown',
  ),
)

const field = (text: string, name: string): string =>
  new RegExp(`^${name}: "?([^"\\n]*)"?$`, 'm').exec(text)?.[1] ?? ''

// @obligation AC-40
void test('AC-40: the entry closes only with the 10,000 item time and peak memory, or stays open with its reason', () => {
  const text = readFileSync(tdFile, 'utf8')
  const status = field(text, 'status')
  if (status === 'open') {
    assert.match(text, /## Why it stays open\n\n\S/)
    return
  }
  assert.equal(status, 'closed')
  assert.match(field(text, 'closed_reason'), /10,000 items/)
  const close = text.split('## How it closed')[1] ?? ''
  const took = /the three runs of the scale mode took ([\d.]+) s/.exec(close)?.[1]
  assert.ok(
    took !== undefined && Number(took) <= 300,
    `the 10,000 item time ${String(took)} is within 300 s`,
  )
  assert.match(close, /peak memory \(maximum resident set\) was \d+ MB/)
  const base = readFileSync(join(root, 'runtime/internal/engine/scope/base.go'), 'utf8')
  assert.match(
    base,
    /joined := maps\.Clone\(b\.values\)/,
    'an item call that falls back gets the whole shared context',
  )
})
