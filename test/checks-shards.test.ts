import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ciJob, matrixValues, RUN_CHECKS } from './ci/checks.js'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Shard {
  index: number
  total: number
}
interface Weights {
  other: number
  seconds: Record<string, number>
}
const numbered = (total: number): string[] =>
  Array.from({ length: total }, (_, at) => `${String(at + 1)}/${String(total)}`)
const { shardOf, sliceOf, weightsOf } = (await import(
  new URL('../scripts/checks/shard.mjs', import.meta.url).href
)) as {
  shardOf: (env: Record<string, string>) => Shard | undefined
  sliceOf: (items: readonly string[], shard: Shard | undefined, weights?: Weights) => string[]
  weightsOf: (check: string) => Weights
}
const { PARTS, restItems } = (await import(
  new URL('../scripts/dockerproofs-rounds.mjs', import.meta.url).href
)) as {
  PARTS: Record<string, number>
  restItems: (packages: readonly string[]) => string[]
}
/** What a runner needs before its first proof: the images, the services and the compile of the tests. */
const SET_UP_SECONDS = 240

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

void test('AC-144: every sharded round deals each item to exactly one slice, one with no weight included, and no shard gives the whole list', () => {
  for (const [check, total] of [
    ['tooling', 10],
    ['framework', 3],
    ['view', 2],
    ['go-race', 2],
    ['dockerproofs', 6],
  ] as const) {
    const weights = weightsOf(check)
    const items = [...Object.keys(weights.seconds), 'one/never/measured', 'another/never/measured']
    const slices = numbered(total).map((value) =>
      sliceOf(items, shardOf({ BAORI_SHARD: value }), weights),
    )
    assert.deepEqual(slices.flat().sort(), [...items].sort(), check)
    assert.deepEqual(sliceOf(items, shardOf({}), weights), items, check)
    const loads = slices.map((slice) =>
      slice.reduce((sum, item) => sum + (weights.seconds[item] ?? weights.other), 0),
    )
    const longest = Math.max(...Object.values(weights.seconds))
    assert.ok(Math.max(...loads) - Math.min(...loads) <= longest, `${check}: ${loads.join(' ')}`)
  }
})

void test('AC-144: a measured item is a file or a package that still exists, so no weight is kept for nothing', () => {
  const at = { tooling: '', framework: 'packages/baori/', view: 'packages/view/' } as const
  for (const [check, folder] of Object.entries(at))
    for (const file of Object.keys(weightsOf(check).seconds))
      assert.ok(existsSync(join(root, folder, file)), `${check}: ${file}`)
  for (const check of ['go-race', 'dockerproofs'])
    for (const name of Object.keys(weightsOf(check).seconds)) {
      const folder = name.replace(/^github\.com\/baori-ai\/baori\//u, '').replace(/#.*$/u, '')
      assert.ok(existsSync(join(root, folder)), `${check}: ${name}`)
    }
})

void test('AC-144: a Docker proof package dealt in parts has a measured weight for each part and none for the whole, and no slice is planned over its share of eight minutes', () => {
  const weights = weightsOf('dockerproofs')
  const dealt = restItems(Object.keys(PARTS))
  assert.ok(dealt.length > Object.keys(PARTS).length)
  for (const part of dealt) assert.ok((weights.seconds[part] ?? 0) > weights.other, part)
  for (const whole of Object.keys(PARTS)) assert.equal(weights.seconds[whole], undefined, whole)
  assert.ok('github.com/baori-ai/baori/runtime/cmd/deploy' in PARTS)
  for (const value of numbered(6)) {
    const slice = sliceOf(Object.keys(weights.seconds), shardOf({ BAORI_SHARD: value }), weights)
    const busy = slice.reduce((sum, item) => sum + (weights.seconds[item] ?? weights.other), 0) / 2
    assert.ok(busy + SET_UP_SECONDS <= 480, `${value}: ${String(busy)}`)
  }
})

void test('the framework, view, tooling, go-race and Docker proof jobs run in shards that cover them whole, each step naming its shard', () => {
  for (const [job, shards] of [
    ['tooling', numbered(10)],
    ['framework', numbered(3)],
    ['view', numbered(2)],
    ['go-race', numbered(2)],
  ] as const) {
    assert.deepEqual(matrixValues(ciJob(job), 'shard'), shards, job)
    assert.equal(ciJob(job).strategy?.['fail-fast'], true, job)
    const step = ciJob(job).steps.find((one) => one.run?.startsWith(RUN_CHECKS) === true)
    assert.equal(step?.env?.BAORI_SHARD, '${{ matrix.shard }}', job)
  }
  assert.deepEqual(matrixValues(ciJob('dockerproofs'), 'shard'), [...numbered(6), ''])
})

void test('AC-145: one job judges the floor of a sharded suite on as many slices as its matrix holds', () => {
  for (const suite of ['framework', 'view']) {
    const total = String(matrixValues(ciJob(suite), 'shard').length)
    const judge = ciJob(`${suite}-coverage`)
    assert.deepEqual(judge.needs, ['scope', suite])
    assert.equal(judge.if, ciJob(suite).if)
    assert.equal(
      judge.steps.at(-1)?.run,
      `node scripts/coverage-merge.mjs ${suite} --slices ${total}`,
    )
    const handed = ciJob(suite).steps.find(({ with: given }) => given?.path === 'dist/coverage')
    assert.equal(handed?.with?.name, `coverage-${suite}-\${{ strategy.job-index }}`)
    const taken = judge.steps.find(({ with: given }) => given?.path === 'dist/coverage')
    assert.equal(taken?.with?.pattern, `coverage-${suite}-*`)
  }
})

void test('each sharded runner takes its slice from BAORI_SHARD and runs everything without it', () => {
  for (const script of [
    'scripts/test-tooling.mjs',
    'scripts/test-workspaces.mjs',
    'scripts/go-test-budget.mjs',
    'scripts/dockerproofs-rounds.mjs',
  ])
    assert.match(read(script), /from '\.\/checks\/shard\.mjs'/u, script)
})

void test('a heavy job that fails cancels the rest of the run, and a failed shard cancels its siblings', () => {
  assert.equal(
    ciJob('listing').permissions,
    undefined,
    'the listing job holds no token, so it cancels nothing',
  )
  for (const name of [
    'tooling',
    'framework',
    'view',
    'go-race',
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

void test('the tooling runner keeps BAORI_SHARD from the tests, so each test runs as in a whole run', () => {
  const script = read('scripts/test-tooling.mjs')
  assert.match(script, /delete testEnv\.BAORI_SHARD/u)
  assert.match(script, /env: testEnv/u)
})
