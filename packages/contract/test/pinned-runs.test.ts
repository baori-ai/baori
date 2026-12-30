import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkPinnedRuns, readPinnedRuns } from '../src/index.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json

void test('AC-54: pinned runs hold counts and times, and never a run or its content', () => {
  const example = read('examples/pinned-runs/pinned-runs.json')
  assert.equal(checkPinnedRuns(example).ok, true)
  for (const field of ['run_id', 'input', 'result', 'started_by'])
    for (const place of ['releases', 'unrecorded'] as const) {
      const held = example[place]
      const leaking = Array.isArray(held)
        ? [{ ...(held[0] as Json), [field]: 'x' }]
        : { ...(held as Json), [field]: 'x' }
      assert.equal(checkPinnedRuns({ ...example, [place]: leaking }).ok, false, field)
    }
  assert.equal(readPinnedRuns({ ...example, added_later: true }).ok, true)
})

void test('AC-54: the pinned runs a gate answers with are a document of this schema', () => {
  const answers = read('examples/gate-upload/answers.json') as unknown as { result?: Json }[]
  const found = answers.flatMap(({ result }) => result?.pinned_runs ?? [])
  assert.equal(found.length, 1)
  assert.equal(checkPinnedRuns(found[0]).ok, true)
})
