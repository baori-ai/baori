import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ciJob, jobRuns, matrixValues, RUN_CHECKS } from './ci/checks.js'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Shard {
  index: number
  total: number
}
const { shardOf, sliceOf } = (await import(
  new URL('../scripts/checks/shard.mjs', import.meta.url).href
)) as {
  shardOf: (env: Record<string, string>) => Shard | undefined
  sliceOf: (items: readonly string[], shard: Shard | undefined) => string[]
}
type Merged = Map<string, unknown>
const { mergeInto, percentsOf } = (await import(
  new URL('../scripts/lcov-floor.mjs', import.meta.url).href
)) as {
  mergeInto: (merged: Merged, text: string) => Merged
  percentsOf: (merged: Merged) => Record<'lines' | 'branches' | 'functions', number>
}

void test('a shard is i/n, unset means the whole check, and a bad value is refused with the form', () => {
  assert.equal(shardOf({}), undefined)
  assert.equal(shardOf({ BAORI_SHARD: '' }), undefined)
  assert.deepEqual(shardOf({ BAORI_SHARD: '2/3' }), { index: 2, total: 3 })
  for (const bad of ['0/2', '3/2', 'two', '1-2'])
    assert.throws(() => shardOf({ BAORI_SHARD: bad }), /i\/n with 1 <= i <= n/u, bad)
})

void test('the slices of a list hold every item exactly once, and no shard means the whole list', () => {
  const items = Array.from(
    { length: 23 },
    (_, at) => `test/file-${String(at).padStart(2, '0')}.test.ts`,
  )
  assert.deepEqual(sliceOf(items, undefined), items)
  for (const total of [2, 3, 4]) {
    const slices = Array.from({ length: total }, (_, at) =>
      sliceOf(items, { index: at + 1, total }),
    )
    assert.deepEqual(slices.flat().sort(), [...items].sort(), String(total))
    assert.ok(
      Math.max(...slices.map((one) => one.length)) - Math.min(...slices.map((one) => one.length)) <=
        1,
    )
  }
})

void test('the merged floor counts a line, branch or function hit when any shard hit it', () => {
  const first =
    'SF:src/a.ts\nFN:1,run\nFNDA:1,run\nDA:1,1\nDA:2,0\nBRDA:2,0,0,1\nBRDA:2,0,1,0\nend_of_record\n'
  const second =
    'SF:src/a.ts\nFN:1,run\nFNDA:0,run\nDA:1,0\nDA:2,3\nBRDA:2,0,0,0\nBRDA:2,0,1,2\nend_of_record\n'
  const alone = percentsOf(mergeInto(new Map(), first))
  assert.deepEqual(alone, { lines: 50, branches: 50, functions: 100 })
  const merged = percentsOf(mergeInto(mergeInto(new Map(), first), second))
  assert.deepEqual(merged, { lines: 100, branches: 100, functions: 100 })
})

void test('every CI job over eight minutes runs in shards that cover it whole, each step naming its shard', () => {
  for (const [job, shards] of [
    ['tooling', ['1/4', '2/4', '3/4', '4/4']],
    ['framework', ['1/3', '2/3', '3/3']],
    ['go-race', ['1/2', '2/2']],
  ] as const) {
    assert.deepEqual(matrixValues(ciJob(job), 'shard'), shards, job)
    assert.equal(ciJob(job).strategy?.['fail-fast'], true, job)
    const step = ciJob(job).steps.find((one) => one.run?.startsWith(RUN_CHECKS) === true)
    assert.equal(step?.env?.BAORI_SHARD, '${{ matrix.shard }}', job)
  }
  assert.deepEqual(matrixValues(ciJob('dockerproofs'), 'shard'), ['1/2', '2/2', ''])
})

void test('the framework shards hand their lcov to one job that applies the floor to them together', () => {
  const upload = ciJob('framework').steps.find(
    (step) => step.uses?.startsWith('actions/upload-artifact@') === true,
  )
  assert.ok(upload !== undefined, 'the framework job uploads no coverage')
  assert.equal(upload.with?.path, 'coverage/framework-*.lcov')
  assert.equal(upload.if, 'always()')
  const floor = ciJob('framework-coverage')
  assert.deepEqual(floor.needs, ['scope', 'framework'])
  assert.ok(jobRuns(floor).includes('node scripts/lcov-floor.mjs coverage/framework-*.lcov'))
  assert.ok((ciJob('gate').needs ?? []).includes('framework-coverage'))
  assert.match(
    read('packages/baori/package.json'),
    /--test-coverage-lines=95 --test-coverage-branches=95 --test-coverage-functions=95 --test-coverage-include='src\/\*\*'/u,
  )
})

void test('each sharded runner takes its slice from BAORI_SHARD and runs everything without it', () => {
  for (const script of [
    'scripts/test-tooling.mjs',
    'scripts/go-test-budget.mjs',
    'scripts/dockerproofs-rounds.mjs',
    'scripts/test-workspaces.mjs',
  ])
    assert.match(read(script), /from '\.\/checks\/shard\.mjs'/u, script)
  assert.match(
    read('scripts/test-workspaces.mjs'),
    /--test-shard=\$\{String\(index\)\}\/\$\{String\(total\)\}/u,
  )
})

void test('a heavy job that fails cancels the rest of the run, and a failed shard cancels its siblings', () => {
  for (const name of [
    'tooling',
    'framework',
    'view',
    'go-race',
    'listing',
    'dockerproofs',
    'builder-sandbox',
  ]) {
    const job = ciJob(name)
    assert.deepEqual(job.permissions, { contents: 'read', actions: 'write' }, name)
    const last = job.steps.at(-1)
    assert.equal(last?.if, 'failure()', name)
    assert.equal(
      last.run,
      'gh run cancel ${{ github.run_id }} --repo ${{ github.repository }} || true',
      name,
    )
    if (job.strategy !== undefined) assert.equal(job.strategy['fail-fast'], true, name)
  }
})

void test('the merged floor counts two functions of one name on one line as two, as Node counts them', () => {
  const record =
    'SF:src/b.ts\nFN:3,anonymous_0\nFN:3,anonymous_0\nFNDA:4,anonymous_0\nFNDA:0,anonymous_0\nend_of_record\n'
  assert.equal(percentsOf(mergeInto(new Map(), record)).functions, 50)
})
