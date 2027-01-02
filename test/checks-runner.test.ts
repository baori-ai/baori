// @obligation AC-25
// @obligation AC-26
// @obligation AC-27
// scripts/checks.mjs runs the stages in order, side by side inside a stage, and stops at the first failure; scope
// picks the areas a change touches, and the gate is red when a needed job failed.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const scopePath = '../scripts/checks/scope.mjs'
const stagesPath = '../scripts/checks/stages.mjs'
const gatePath = '../scripts/checks-gate.mjs'
const { areasOf, changedFiles } = (await import(scopePath)) as {
  areasOf: (files: readonly string[]) => Set<string>
  changedFiles: (
    base: string,
    cwd: string,
    run: () => { status: number; stdout: string },
  ) => string[] | undefined
}
const { STAGES } = (await import(stagesPath)) as {
  STAGES: readonly {
    name: string
    checks: readonly { name: string; run: string; needs?: string; serial?: string }[]
  }[]
}
const { blocking } = (await import(gatePath)) as {
  blocking: (needs: Record<string, { result: string }>, reused?: boolean) => string[]
}

void test('AC-25: a failure stops its stage at once and the next stage never starts', () => {
  const started = Date.now()
  const done = spawnSync(process.execPath, ['scripts/checks.mjs', '--all'], {
    cwd: root,
    encoding: 'utf8',
    env: {
      ...process.env,
      CI: 'true',
      BAORI_CHECKS_STAGES: './../test/checks-runner/stages-fixture.mjs',
    },
  })
  assert.equal(done.status, 1, done.stderr)
  assert.ok(Date.now() - started < 15_000, 'the slow check was not stopped')
  assert.match(done.stderr, /first \/ broken failed, so the later stages did not run/u)
  assert.doesNotMatch(done.stdout, /second stage ran/u)
})

void test('AC-25: on a laptop a whole check is not run twice on one tree, and a part of it never counts as the whole', (t) => {
  const at = realpathSync(mkdtempSync(join(tmpdir(), 'baori-stamps-')))
  t.after(() => {
    rmSync(at, { recursive: true, force: true })
  })
  mkdirSync(join(at, 'scripts'))
  for (const one of ['checks', 'checks.mjs'])
    cpSync(join(root, 'scripts', one), join(at, 'scripts', one), { recursive: true })
  const stages = [{ name: 'only', checks: [{ name: 'one', run: 'echo it ran', area: 'all' }] }]
  writeFileSync(join(at, 'stages.mjs'), `export const STAGES = ${JSON.stringify(stages)}\n`)
  const env = {
    ...process.env,
    BAORI_CHECKS_STAGES: join(at, 'stages.mjs'),
    CI: undefined,
    BAORI_SHARD: undefined,
    BAORI_PLATFORM: undefined,
  }
  const who = ['-c', 'user.name=a', '-c', 'user.email=a@example.com', '-c', 'commit.gpgsign=false']
  for (const args of [
    ['init', '-q'],
    ['add', '.'],
    [...who, 'commit', '-qm', 'all', '--no-verify'],
  ])
    assert.equal(spawnSync('git', args, { cwd: at }).status, 0)
  const ran = (part: Readonly<Record<string, string>>): boolean => {
    const command = [join(at, 'scripts/checks.mjs'), '--all']
    const done = spawnSync('node', command, { cwd: at, env: { ...env, ...part }, encoding: 'utf8' })
    assert.equal(done.status, 0, done.stderr)
    return /^it ran$/mu.test(done.stdout)
  }
  assert.ok(ran({ BAORI_SHARD: '1/2' }))
  assert.ok(ran({ BAORI_SHARD: '2/2' }), 'the second slice runs after the first')
  assert.ok(ran({ BAORI_PLATFORM: 'linux-x64' }))
  assert.ok(ran({}), 'the whole check runs after its parts')
  assert.ok(!ran({}), 'a green whole check is not run again')
})

void test('AC-25: each check is in one stage only, in the order static, fast, heavy', () => {
  assert.deepEqual(
    STAGES.map((stage) => stage.name),
    ['static', 'fast', 'heavy'],
  )
  const names = STAGES.flatMap((stage) => stage.checks.map((check) => check.name))
  assert.equal(new Set(names).size, names.length)
  const runs = STAGES.flatMap((stage) => stage.checks.map((check) => check.run))
  assert.equal(
    runs.filter((run) => run === 'npm run test:go').length,
    1,
    'the Go race suite runs once',
  )
  const docker = STAGES.flatMap((stage) => stage.checks).filter((check) => check.needs === 'docker')
  assert.ok(
    docker.length >= 2 && docker.every((check) => check.serial === 'dev-server'),
    'the Docker proofs share host ports, so a laptop runs them one after another',
  )
  const heavy = STAGES.find((stage) => stage.name === 'heavy')?.checks ?? []
  const timed = ['tooling', 'framework', 'view', 'go-race']
  assert.deepEqual(
    heavy.filter((check) => timed.includes(check.name)).map((check) => check.serial),
    timed.map(() => 'dev-server'),
    'the timed suites and the Go race suite that fills the CPU run one after another on a laptop',
  )
  const statics = STAGES[0]?.checks ?? []
  const build = statics.findIndex((check) => check.name === 'build')
  const lint = statics.findIndex((check) => check.name === 'lint')
  assert.ok(build !== -1 && build < lint, 'build comes before lint')
  assert.equal(statics[lint]?.serial, statics[build]?.serial, 'lint waits for the built types')
})

void test('AC-26: shared files run every area, a docs change runs only the checks for all, Go reaches Docker', () => {
  assert.equal(areasOf(['package-lock.json']).size, 6)
  assert.equal(areasOf([]).size, 6)
  assert.deepEqual([...areasOf(['docs/progress.md'])], ['all'])
  assert.deepEqual([...areasOf(['docs/drivers/aws.md'])], ['all', 'go'], 'a Go test reads it')
  assert.deepEqual([...areasOf(['runtime/cmd/guard/main.go'])].sort(), [
    'all',
    'docker',
    'go',
    'release',
  ])
  assert.ok(areasOf(['packages/view/src/app.ts']).has('ts'))
  assert.equal(areasOf(['packages/view/src/app.ts']).has('go'), false)
  const sources = ['tokens/src/tokens.css', 'view/public/fonts/jakarta-body.ttf']
  const lockup = ['view/src/components/shell/Lockup.tsx', 'view/src/components/bao/logo-paths.ts']
  for (const source of [...sources, ...lockup]) {
    const areas = areasOf([`packages/${source}`])
    assert.deepEqual([areas.has('go'), areas.has('ts')], [true, true], `AC-16 AC-29: ${source}`)
  }
  for (const folder of ['chain', 'pages', 'passkey', 'golive', 'viewlink']) {
    const areas = areasOf([`runtime/internal/egret/${folder}/a.go`])
    assert.deepEqual([areas.has('go'), areas.has('ts')], [true, true], `AC-16: ${folder}`)
  }
  assert.equal(areasOf(['runtime/internal/egret/road/a.go']).has('ts'), false)
  assert.ok(areasOf(['verified-packages.json']).has('listing'))
  assert.equal(
    changedFiles('origin/main', root, () => ({ status: 1, stdout: '' })),
    undefined,
  )
})

void test('AC-145: the gate is red when a suite passed and nothing judged its coverage', () => {
  const needs = Object.fromEntries(
    ['scope', 'static', 'fast', 'framework', 'view', 'framework-coverage'].map((name) => [
      name,
      { result: 'success' },
    ]),
  )
  assert.deepEqual(blocking({ ...needs, 'view-coverage': { result: 'skipped' } }), [
    'view-coverage: skipped, so no coverage floor was judged',
  ])
  assert.deepEqual(blocking({ ...needs, 'view-coverage': { result: 'failure' } }), [
    'view-coverage: failure',
  ])
  assert.deepEqual(blocking({ ...needs, 'view-coverage': { result: 'success' } }), [])
})

void test('AC-26: the gate is red when scope, static or fast did not pass, or any other job neither passed nor was skipped', () => {
  assert.deepEqual(
    blocking({
      scope: { result: 'success' },
      static: { result: 'success' },
      fast: { result: 'success' },
      view: { result: 'skipped' },
    }),
    [],
  )
  assert.deepEqual(
    blocking({
      scope: { result: 'success' },
      static: { result: 'skipped' },
      fast: { result: 'success' },
    }),
    ['static: skipped'],
  )
  assert.deepEqual(
    blocking({
      scope: { result: 'success' },
      static: { result: 'success' },
      fast: { result: 'success' },
      view: { result: 'cancelled' },
    }),
    ['view: cancelled'],
  )
  const green = {
    scope: { result: 'success' },
    static: { result: 'success' },
    fast: { result: 'success' },
  }
  for (const result of ['abandoned', 'a-result-github-adds-later', 'timed_out', 'neutral', ''])
    assert.deepEqual(blocking({ ...green, 'clean-machine-macos': { result } }), [
      `clean-machine-macos: ${result}`,
    ])
  assert.deepEqual(
    blocking({ ...green, view: { result: 'success' }, pack: { result: 'skipped' } }),
    [],
  )
})

const reusePath = '../scripts/checks-reuse.mjs'
const { greenTwin } = (await import(reusePath)) as {
  greenTwin: (
    tree: string,
    runs: readonly { conclusion: string; event: string; head_sha: string }[],
    treeOf: (sha: string) => string,
  ) => { head_sha: string } | undefined
}

void test('AC-27: a main push reuses only a passed pull request run on the exact same tree', () => {
  const trees: Record<string, string> = { a: 't1', b: 't2', c: 't2' }
  const treeOf = (sha: string): string => trees[sha] ?? ''
  const runs = [
    { conclusion: 'failure', event: 'pull_request', head_sha: 'b' },
    { conclusion: 'success', event: 'push', head_sha: 'c' },
    { conclusion: 'success', event: 'pull_request', head_sha: 'a' },
    { conclusion: 'success', event: 'pull_request', head_sha: 'c' },
  ]
  assert.equal(greenTwin('t2', runs, treeOf)?.head_sha, 'c')
  assert.equal(greenTwin('t3', runs, treeOf), undefined)
  assert.deepEqual(
    blocking({ scope: { result: 'success' }, static: { result: 'skipped' } }, true),
    [],
  )
  assert.deepEqual(blocking({ scope: { result: 'failure' } }, true), ['scope: failure'])
})
