import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { blockCopy } from '../src/scrub/index.js'
import { scanText } from '../src/scrub/scan.js'
import type { ScanKind } from '../src/seams/scrub.js'

interface Case {
  id: string
  language: 'en' | 'nl' | 'de'
  text: string
  planted: ScanKind[]
  note: string
}

const set = JSON.parse(
  readFileSync(join(import.meta.dirname, '__fixtures__', 'scrub', 's5-set.json'), 'utf8'),
) as { cases: Case[] }
const cases = set.cases
const planted = cases.filter((one) => one.planted.length > 0)
const clean = cases.filter((one) => one.planted.length === 0)
const alarming = (one: Case): boolean =>
  scanText(one.text).kinds.some(({ kind }) => kind !== 'date')

// @obligation AC-9
void test('AC-9 the S5 set holds 200 cases in English, Dutch and German', () => {
  assert.equal(cases.length, 200)
  assert.deepEqual([...new Set(cases.map((one) => one.language))].sort(), ['de', 'en', 'nl'])
  assert.equal(new Set(cases.map((one) => one.id)).size, 200)
  assert.ok(planted.length >= 100, 'a hundred or more planted cases')
})

// @obligation AC-9
void test('AC-9 at least 99 percent of planted identifiers are caught, kind for kind', () => {
  let wanted = 0
  let caught = 0
  const missed: string[] = []
  for (const one of planted) {
    const found = new Set(scanText(one.text).kinds.map(({ kind }) => kind))
    for (const kind of one.planted) {
      wanted += 1
      if (found.has(kind)) caught += 1
      else missed.push(`${one.id}:${kind}`)
    }
  }
  assert.ok(
    caught / wanted >= 0.99,
    `caught ${String(caught)} of ${String(wanted)}, missed ${missed.join(' ')}`,
  )
})

// @obligation AC-9
void test('AC-9 under 1 percent of clean texts alarm, and no checksum negative is flagged', () => {
  const alarms = clean.filter(alarming).map((one) => one.id)
  assert.ok(alarms.length / clean.length < 0.01, `alarms: ${alarms.join(' ')}`)
  const negatives = clean.filter((one) => one.note === 'invalid checksum')
  assert.equal(negatives.length, 20)
  assert.deepEqual(
    negatives.filter(alarming).map((one) => one.id),
    [],
  )
})

// @obligation AC-9
void test('AC-9 each case takes under 200 ms', () => {
  for (const one of cases) {
    const started = performance.now()
    scanText(one.text)
    assert.ok(performance.now() - started < 200, one.id)
  }
})

// @obligation AC-9
void test('AC-9 the copy never contains the found text', () => {
  for (const one of planted) {
    const found = scanText(one.text)
    const copy = blockCopy(found)
    for (const span of found.spans) {
      const text = one.text.slice(span.start, span.end)
      assert.ok(!copy.includes(text), `${one.id} leaked ${span.kind}`)
    }
  }
})
