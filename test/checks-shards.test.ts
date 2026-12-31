import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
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
  setUp: number
  lanes: number
  alone?: string[]
  longestFirst?: boolean
  other: number
  seconds: Record<string, number>
  longTests?: Record<string, number>
}
const numbered = (total: number): string[] =>
  Array.from({ length: total }, (_, at) => `${String(at + 1)}/${String(total)}`)
const { plannedSeconds, shardOf, sliceOf, weightsOf } = (await import(
  new URL('../scripts/checks/shard.mjs', import.meta.url).href
)) as {
  plannedSeconds: (items: readonly string[], weights: Weights) => number
  shardOf: (env: Record<string, string>) => Shard | undefined
  sliceOf: (items: readonly string[], shard: Shard | undefined, weights?: Weights) => string[]
  weightsOf: (check: string) => Weights
}
const { packagesBut, partArgs, PARTS, restItems } = (await import(
  new URL('../scripts/dockerproofs-rounds.mjs', import.meta.url).href
)) as {
  packagesBut: (options: { cwd: string }) => string[]
  partArgs: (
    item: string,
    given: { flags: string[]; options: object; list: () => { status: number; stdout: string } },
  ) => string[]
  PARTS: Record<string, number>
  restItems: (packages: readonly string[]) => string[]
}
/** How many slices CI deals each check to. */
const SLICES = { tooling: 10, framework: 4, view: 2, 'go-race': 3, dockerproofs: 10 } as const
/** The most a job is planned to take, its set-up included, so a slow runner still ends within eight minutes. */
const PLANNED_SECONDS = 390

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
  for (const [check, total] of Object.entries(SLICES)) {
    const weights = weightsOf(check)
    const items = [...Object.keys(weights.seconds), 'one/never/measured', 'another/never/measured']
    const slices = numbered(total).map((value) =>
      sliceOf(items, shardOf({ BAORI_SHARD: value }), weights),
    )
    assert.deepEqual(slices.flat().sort(), [...items].sort(), check)
    assert.deepEqual(sliceOf(items, shardOf({}), weights), items, check)
    const loads = slices.map((slice) => plannedSeconds(slice, weights))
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

void test('AC-144: a Docker proof package dealt in parts has a measured weight for each part and none for the whole', () => {
  const weights = weightsOf('dockerproofs')
  const dealt = restItems(Object.keys(PARTS))
  assert.ok(dealt.length > Object.keys(PARTS).length)
  for (const part of dealt) assert.ok((weights.seconds[part] ?? 0) > weights.other, part)
  for (const whole of Object.keys(PARTS)) assert.equal(weights.seconds[whole], undefined, whole)
  assert.ok('github.com/baori-ai/baori/runtime/cmd/deploy' in PARTS)
})

void test('AC-144: the longest Docker proofs of a package dealt in parts are in different parts, and each is still a Go test', () => {
  const long = Object.keys(weightsOf('dockerproofs').longTests ?? {})
  assert.ok(long.length > 0)
  for (const [name, total] of Object.entries(PARTS)) {
    const folder = join(root, name.replace('github.com/baori-ai/baori/', ''))
    const sources = readdirSync(folder)
      .filter((file) => file.endsWith('_test.go'))
      .map((file) => readFileSync(join(folder, file), 'utf8'))
      .join('\n')
    const its = long.filter((one) => sources.includes(`func ${one}(`))
    assert.equal(its.length, total, `${name} has one long test for each part`)
    const list = () => ({ status: 0, stdout: [...its, 'TestY', 'TestX'].join('\n') })
    const runs = numbered(total).map(
      (part) => partArgs(`${name}#${part}`, { flags: [], options: {}, list })[1] ?? '',
    )
    for (const run of runs) assert.equal(its.filter((one) => run.includes(one)).length, 1, run)
    for (const one of ['TestX', 'TestY'])
      assert.equal(runs.filter((run) => run.includes(one)).length, 1, one)
  }
})

const goPackages = (tags: readonly string[]): string[] =>
  execFileSync('go', ['list', ...tags, './...'], { cwd: join(root, 'runtime'), encoding: 'utf8' })
    .split('\n')
    .filter((line) => line !== '')

const testsIn = (folder: string): string[] =>
  readdirSync(join(root, folder))
    .filter((name) => /\.test\.tsx?$/u.test(name) && !name.includes('-firefox.test.'))
    .map((name) => `test/${name}`)

void test('AC-144: every job of a sharded check is planned under its share of eight minutes, with its set-up and all it really runs', () => {
  const items: Record<keyof typeof SLICES, string[]> = {
    tooling: testsIn('test'),
    framework: testsIn('packages/baori/test'),
    view: testsIn('packages/view/test'),
    'go-race': goPackages([]),
    dockerproofs: restItems(packagesBut({ cwd: join(root, 'runtime') })),
  }
  for (const [check, total] of Object.entries(SLICES)) {
    const weights = weightsOf(check)
    for (const value of numbered(total)) {
      const slice = sliceOf(
        items[check as keyof typeof SLICES],
        shardOf({ BAORI_SHARD: value }),
        weights,
      )
      const planned = weights.setUp + plannedSeconds(slice, weights)
      assert.ok(planned <= PLANNED_SECONDS, `${check} ${value}: ${String(planned)} seconds`)
    }
  }
})

void test('AC-144: a plan counts lanes, a long item that starts late and the items that run alone', () => {
  const weights = { setUp: 0, lanes: 2, other: 1, seconds: { a: 4, b: 4, c: 10, 'd#1/2': 5 } }
  assert.equal(plannedSeconds(['a', 'b', 'c'], weights), 14)
  assert.equal(plannedSeconds(['a', 'b', 'c'], { ...weights, longestFirst: true }), 10)
  assert.equal(plannedSeconds(['a', 'b', 'c', 'd#1/2'], weights), 19, 'a part runs alone')
  assert.equal(plannedSeconds(['a', 'b', 'c'], { ...weights, alone: ['a'] }), 14)
  assert.deepEqual(
    sliceOf(['a', 'b', 'c'], { index: 1, total: 1 }, { ...weights, longestFirst: true }),
    ['c', 'a', 'b'],
    'a Go run gets its longest package first',
  )
  const alone = /const ALONE = \[([^\]]*)\]/u.exec(read('scripts/test-tooling.mjs'))?.[1] ?? ''
  assert.deepEqual(
    [...alone.matchAll(/'([^']+)'/gu)].map(([, file]) => file),
    weightsOf('tooling').alone,
    'the plan knows the files the tooling runner runs alone',
  )
})

void test('the framework, view, tooling, go-race and Docker proof jobs run in shards that cover them whole, each step naming its shard', () => {
  const { dockerproofs, ...others } = SLICES
  for (const [job, total] of Object.entries(others)) {
    assert.deepEqual(matrixValues(ciJob(job), 'shard'), numbered(total), job)
    assert.equal(ciJob(job).strategy?.['fail-fast'], true, job)
    const step = ciJob(job).steps.find((one) => one.run?.startsWith(RUN_CHECKS) === true)
    assert.equal(step?.env?.BAORI_SHARD, '${{ matrix.shard }}', job)
  }
  assert.deepEqual(matrixValues(ciJob('dockerproofs'), 'shard'), [...numbered(dockerproofs), ''])
})

void test('AC-144: one job compiles the Go code of the change, and each slice that runs it takes that code before its checks', () => {
  const build = ciJob('go-build')
  assert.equal(
    build.needs,
    'scope',
    'it runs beside static and fast, so nothing waits for it alone',
  )
  assert.equal(build.permissions, undefined, 'it holds the read right of the workflow only')
  const compiled = build.steps.find((step) => step.run?.includes('go list -export') === true)?.run
  for (const how of ['', ' -race', ' -race -tags dockerproofs'])
    assert.ok(compiled?.includes(`go list -export -deps -test${how} ./...`) === true, how)
  const handed = build.steps.at(-1)
  assert.match(
    handed?.uses ?? '',
    /^actions\/upload-artifact@/u,
    'the cache of the repository is full',
  )
  for (const name of ['tooling', 'dockerproofs']) {
    const job = ciJob(name)
    assert.deepEqual(job.needs, ['scope', 'fast', 'go-build'], name)
    const taken = job.steps.findIndex((step) => step.with?.name === handed?.with?.name)
    const unpacked = job.steps.findIndex((step) => step.run?.includes('go-build.tar.zst') === true)
    const checks = job.steps.findIndex((step) => step.run?.startsWith(RUN_CHECKS) === true)
    assert.ok(taken !== -1 && taken < unpacked && unpacked < checks, name)
  }
  assert.equal(
    build.if,
    ciJob('tooling').if,
    'a slice waits for it, so it is skipped with them only',
  )
  assert.ok([ciJob('gate').needs].flat().includes('go-build'))
})

void test('AC-144: the tooling suites print the seconds of each file, from which the plan is read', async () => {
  const { default: fileSeconds } = (await import(
    new URL('../scripts/checks/file-seconds.mjs', import.meta.url).href
  )) as { default: (source: Iterable<unknown>) => AsyncIterable<string> }
  const lines: string[] = []
  const events = [
    { type: 'test:pass', data: { file: join(root, 'test/a.test.ts') } },
    {
      type: 'test:summary',
      data: { file: join(process.cwd(), 'test/a.test.ts'), duration_ms: 1_200 },
    },
    { type: 'test:summary', data: { duration_ms: 9_000 } },
  ]
  for await (const line of fileSeconds(events)) lines.push(line)
  assert.deepEqual(lines, ['[seconds] 2 test/a.test.ts\n'])
  assert.match(read('scripts/test-tooling.mjs'), /checks\/file-seconds\.mjs/u)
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
