import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  closeSync,
  existsSync,
  mkdtempSync,
  openSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ciJob, ciJobsRunning, runsBeforePushAndInCi } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const manifest = (file: string): { scripts?: Record<string, string>; workspaces?: string[] } =>
  JSON.parse(read(file)) as { scripts?: Record<string, string>; workspaces?: string[] }

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout.trim() }
}

const BEFORE = 'b8d619b28f3f3decb34d3c2c0f733185e1cccc5c'
const CHANGE = '01M7JBAX5RWZFGGSB40TD4Q4SG'
const LATER = [
  '01M7MPMBCM2785WXAR4ZGSHGY9',
  '01M7PMKFN7EK1FV3MN9KMD0H9K',
  '01M7Q30BH1NRF4DB1YE7SKVAWK',
  '01M7Q85NN9S2J65NVHKXS7M45C',
  '01M7QMPE7T95E5BDSNV88HZCXK',
  '01M7R0TJ9CGP5QA38110CP75Q6',
  '01M7RG64VDNWGRMTKTKCM7GST9',
  '01M7SDBKYCKCMDCRE2N459BAF0',
  '01M7VWH7EW1E03516QC3JM3KQS',
  '01M7XNEFT9AVY1HTKAD9JWX7SH',
  '01M7YRSJ3006C4YRC6KKZX16VW',
  '01M804BX743JSRJZK9P7MTRT0E',
  '01M89HTRXP29V1Q0SWGP814FR5',
  '01M8AC6S95V3XSHQQ23NN0TSVE',
  '01M8EPHYRGWTM4AB73PHQZGW50',
  '01M8PZ3BGC43F2XEMK2R9G2X7E',
  '01M8YS2CEJR2GXFT0XSVYNNZ5Q',
  '01M8ZXX2HN9Y017R16WYKCZJ11',
]
const TEST_FILE = /(\.test\.[cm]?[jt]sx?|_test\.go)$/
const PINS_REPLACED = new Set([
  'TestTD01M7J92ZR9RL64ebAMailApprovalWithNoShowsNamesNeitherTheRecipientsNorTheFixedFrom',
  'TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYASyncAfterAModelChangePlansNoReRead',
  'TD-01M7ASCM0G8X5QEZ36QZH3K6X2: a page is read in one call of its block list, at most a hundred blocks and no children',
  'TestAC11ARunFoundRunningAtStartIsShownInterruptedAndNotResumed',
  'TestARunThatCannotBeMarkedInterruptedStopsTheStart',
  'the package runs nothing on install and is private',
  'AC-4: the Go lint config enables the rules linters and go.mod requires only the two ruled store drivers',
  'TestMemoryRule13TheSubjectRoutesTakeOnlyAnOperatorKey',
  'RL-0671: doctor asks a running guard for sign-ins with no address or operator key and shows nothing when it refuses',
  'the story hold passes axe in both themes, its faded steps inert',
  'TestAGateSparedTheGroupsCancelStillStopsOnTheRunsOwnCancel',
  'TestAGateThatNeverAnswersStopsOnTheRunsOwnCancelAfterASiblingFailed',
  'TestARunCancelledWithEveryChildCutOffStillFails',
  'TestTheGuardStoppingEndsAnAfterWaitAndARetryWait',
  'TestAWaitEndsWhenTheGuardStops',
  'AC-6, AC-7: the test clock at 06:00 starts one nightly report with the schedule as actor',
  'the build covers the workspaces that have source, the view last',
  'AC-61: the workspace job installs without scripts, builds, then runs its part of the workspace suites on Node 25',
  'AC-52: CI runs on Node 25, Go under -race at the 95% floor, and every workspace suite holds 95% coverage',
])

const titlesOf = (source: string): string[] => [
  ...[
    ...source.matchAll(/(?<![\w.])(?:test|it|describe)\(\s*(['"`])((?:\\.|(?!\1)[^\\])*)\1/gs),
  ].map((match) => match[2] ?? ''),
  ...[...source.matchAll(/^func (Test\w+)\(/gm)].map((match) => match[1] ?? ''),
]

const titlesNow = (file: string): string[] => {
  if (!file.endsWith('_test.go')) return existsSync(join(root, file)) ? titlesOf(read(file)) : []
  const folder = dirname(file)
  if (!existsSync(join(root, folder))) return []
  return readdirSync(join(root, folder))
    .filter((name) => name.endsWith('_test.go'))
    .flatMap((name) => titlesOf(read(`${folder}/${name}`)))
}

/** Asserts the command is a check run before each push and by its own job of checks.yml, which sets up Node 25. */
const runsInItsJobOnNode25 = (command: string, job: string): void => {
  assert.deepEqual(ciJobsRunning(runsBeforePushAndInCi(command).name), [job])
  const node = ciJob(job).steps.find(
    (step) => step.uses?.startsWith('actions/setup-node@') === true,
  )
  assert.equal(node?.with?.['node-version'], 25, job)
}

void test('AC-52: CI runs on Node 25, Go under -race at the 95% floor, and every workspace suite holds 95% coverage', () => {
  const flows = readdirSync(join(root, '.github/workflows')).map((name) =>
    read(`.github/workflows/${name}`),
  )
  const pinned = flows.filter((flow) => flow.includes('actions/setup-node'))
  assert.ok(pinned.length >= 2, 'no workflow sets up Node')
  for (const flow of pinned) assert.match(flow, /node-version: 25\n/)
  runsInItsJobOnNode25('npm run test:go', 'go-race')
  runsInItsJobOnNode25('npm run listing:check', 'listing')
  const goTest = manifest('package.json').scripts?.['test:go'] ?? ''
  assert.match(goTest, /go test -race .*\.\/\.\.\. && .*go-coverage-floor\.mjs/)
  assert.match(read('scripts/go-coverage-floor.mjs'), /^const GO_COVERAGE_FLOOR = 95$/m)
  for (const workspace of manifest('package.json').workspaces ?? []) {
    const script = manifest(`${workspace}/package.json`).scripts?.test
    if (script === undefined || !workspace.startsWith('packages/')) continue
    for (const figure of ['lines', 'branches', 'functions'])
      assert.match(script, new RegExp(`--test-coverage-${figure}=95\\b`), workspace)
  }
})

void test('AC-53: every earlier test this change edits keeps all its titles, and each edit is logged', () => {
  const changed = git('diff', '--name-only', '--diff-filter=DM', BEFORE)
  assert.ok(changed.ok, `git cannot compare with ${BEFORE}, the commit this change started from`)
  const earlier = changed.out.split('\n').filter((file) => TEST_FILE.test(file))
  assert.ok(earlier.length > 0, 'this change edits no earlier test')
  for (const file of earlier) {
    const before = git('show', `${BEFORE}:${file}`)
    assert.ok(before.ok, `${file} is not at ${BEFORE}`)
    const now = new Set(titlesNow(file))
    const lost = titlesOf(before.out).filter(
      (title) => !now.has(title) && !PINS_REPLACED.has(title),
    )
    assert.deepEqual(lost, [], `${file} lost or renamed a title`)
  }
  const logged = read('docs/decisions-during-build.md')
    .split('\n## ')
    .filter((section) =>
      [CHANGE, ...LATER].some((change) => (section.split('\n')[0] ?? '').includes(change)),
    )
    .flatMap((section) => section.split('\n'))
    .filter((line) => line.startsWith('- **Edits to earlier suites'))
    .join('\n')
  const unlogged = earlier.filter((file) => !logged.includes(basename(file)))
  assert.deepEqual(unlogged, [], 'an earlier test edited by this change is not in its log')
})

void test('AC-50: the L7 row of the launch scope says thirty, as many as the connector packages and the listing hold', () => {
  const folders = readdirSync(join(root, 'packages')).filter((name) =>
    name.startsWith('connector-'),
  )
  const listed = (JSON.parse(read('verified-packages.json')) as { packages: { name: string }[] })
    .packages
  assert.equal(folders.length, 30)
  assert.deepEqual(
    listed.map((entry) => entry.name).sort(),
    folders.map((name) => `@baori/${name}`).sort(),
  )
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => /^\| L7 +\|/.test(line))
  assert.ok(row !== undefined, 'the launch scope has no L7 row')
  for (const name of [
    '**Thirty connector packages:**',
    'Intercom, Jira, Confluence and Linear',
    'MySQL 8.4',
    'listing:check',
  ])
    assert.ok(row.includes(name), name)
})

const rules = '.paqad/scripts/rules/baori'
const base = (): string => {
  const remote = git('merge-base', 'origin/main', 'HEAD')
  const found = remote.ok ? remote : git('merge-base', 'main', 'HEAD')
  return found.ok && found.out !== '' ? found.out : BEFORE
}

const findingsOf = (script: string, files: readonly string[]): { file: string }[] => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-l7-rule-input-'))
  const path = join(dir, 'input.json')
  writeFileSync(path, JSON.stringify({ projectRoot: root, files }))
  const input = openSync(path, 'r')
  const done = spawnSync(process.execPath, [join(root, rules, script)], {
    cwd: root,
    encoding: 'utf8',
    stdio: [input, 'pipe', 'pipe'],
    maxBuffer: 2 ** 26,
    timeout: 60_000,
  })
  closeSync(input)
  rmSync(dir, { recursive: true, force: true })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  return (JSON.parse(done.stdout) as { findings: { file: string }[] }).findings
}

const sourcesIn = (folder: string, at: string): number =>
  git('ls-tree', '--name-only', `${at}:${folder}`)
    .out.split('\n')
    .filter(
      (name) =>
        /\.(ts|mts|cts|tsx|go)$/u.test(name) && !/(\.d\.ts|\.test\.tsx?|_test\.go)$/u.test(name),
    ).length

const codeLines = (file: string): number =>
  read(file)
    .split('\n')
    .filter((line) => line.trim() !== '' && !line.trim().startsWith('//')).length

void test('AC-54: the files this change touched hold no code comment, no em dash, no Go file over 300 lines and no folder over its limit', () => {
  const from = base()
  const files = git('diff', '--name-only', '--diff-filter=d', from)
    .out.split('\n')
    .filter((file) => file !== '' && existsSync(join(root, file)))
  assert.ok(files.length > 0, `this change touches no file since ${from}`)
  const scripts = [
    'code-shape/001-no-code-comments-ts.mjs',
    'code-shape/002-no-code-comments-go.mjs',
    'constitution/001-no-em-dash.mjs',
  ]
  assert.deepEqual(
    scripts.flatMap((script) => findingsOf(script, files)),
    [],
  )
  const long = files.filter((file) => file.endsWith('.go') && codeLines(file) > 300)
  assert.deepEqual(long, [])
  const grown = findingsOf('code-shape/003-directory-size.mjs', files)
    .map(({ file }) => dirname(file))
    .filter((folder) => sourcesIn(folder, 'HEAD') > sourcesIn(folder, from))
  assert.deepEqual([...new Set(grown)], [])
})
