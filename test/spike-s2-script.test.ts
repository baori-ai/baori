// The S2 runner on cost files with known values: its p50 and p90, and what it refuses to call a result.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

const root = join(import.meta.dirname, '..')
const scratch = mkdtempSync(join(tmpdir(), 'baori-s2-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

let made = 0
/** One cost file as Paqad seals it, of a change of its own, that took so many minutes, tokens and dollars. */
const cost = ([minutes, tokens, usd]: [number, number, number], more: object = {}): string => {
  made += 1
  const file = join(scratch, `cost-${String(made)}.json`)
  const from = Date.UTC(2026, 11, 1, 9)
  const window = { from: new Date(from), to: new Date(from + minutes * 60_000), sealed: true }
  const all = {
    schema: 'paqad.cost/1',
    change: `C${String(made)}`,
    window,
    tokens: { total: tokens },
  }
  writeFileSync(file, JSON.stringify({ ...all, usd, ...more }))
  return file
}
const run = (files: string[]) =>
  spawnSync(process.execPath, [join(root, 'scripts/spike-s2.mjs'), ...files], { encoding: 'utf8' })

const RUNS: [number, number, number][] = [
  [40, 400_000, 4],
  [10, 100_000, 1],
  [50, 500_000, 5.5],
  [20, 200_000, 2],
  [30, 300_000, 3.25],
]
const TABLE = `| Over 5 runs | p50 | p90 |
| --- | --- | --- |
| Minutes | 30.0 | 50.0 |
| Tokens | 300000 | 500000 |
| USD at API prices | 3.25 | 5.50 |
`

void test('AC-150: over fixture cost files the table holds the known p50 and p90, and is no result', () => {
  const done = run(RUNS.map((one) => cost(one, { fixture: true })))
  assert.equal(done.stdout, TABLE)
  assert.equal(done.status, 1)
  assert.match(done.stderr, /this is no result: 0 of the 5 files are sealed real runs/u)
  const ten = run(Array.from({ length: 10 }, (_, at) => cost([at + 1, at + 1, at + 1])))
  assert.match(ten.stdout, /^\| Minutes \| 5\.0 \| 9\.0 \|$/mu)
})

void test('AC-150: five sealed runs of five changes are a result, and four or a repeated one are refused', () => {
  const files = RUNS.map((one) => cost(one))
  const five = run(files)
  assert.equal(five.status, 0, five.stderr)
  assert.equal(five.stdout, `${TABLE}S2 result: p50 and p90 over 5 real runs.\n`)
  const [first = '', ...four] = files
  const refused = [
    four,
    [...four, four[0] ?? ''],
    [...four, cost([1, 1, 1], { window: { from: 0, to: 1, sealed: false } })],
    [first, ...four, cost([1, 1, 1], { fixture: true })],
  ]
  for (const given of refused) {
    const done = run(given)
    assert.equal(done.status, 1)
    assert.match(done.stderr, /this is no result: [45] of the \d files/u)
    assert.doesNotMatch(done.stdout, /S2 result/u)
  }
})

void test('AC-150: a file that is no cost file, or has no number, is named and no table is made', () => {
  for (const [more, said] of [
    [{ schema: 'other/1' }, /is not a cost file of Paqad/u],
    [{ usd: 'much' }, /has no amount in USD/u],
    [{ window: {} }, /has no start and end/u],
  ] as const) {
    const done = run([cost([1, 1, 1], more)])
    assert.deepEqual([done.status, done.stdout], [1, ''])
    assert.match(done.stderr, said)
  }
  assert.match(run([]).stderr, /give the cost\.json file of each run/u)
})

void test('AC-150: the record of S2 says the five real runs are not done and gives no number', () => {
  const record = readFileSync(join(root, 'docs/design/spike-s2-estimate.md'), 'utf8')
  assert.match(record, /The five real runs are not done/u)
  assert.doesNotMatch(record, /^\|.*\d|\d[\d,.]* (tokens|USD|minutes)/mu)
})
