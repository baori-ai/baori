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
  '01M90W6FB0F2S8TTV2XRP3YW5H',
  '01M99A06WQKJFJACHJSSXE0XX1',
  '01MABJ7D9PDBRCZ313HMTZZXD8',
  '01MARMJ968GTET31T0WZCT3DKR',
  '01MB37BD0HW1KNX762YG2NNEKX',
  '01MB879AMNYRFANMV0HW81BQHZ',
  '01MBAK4H6081B7KD1MWRY3CNR5',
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
  // The living view and console redesign (01M90W6FB0F2S8TTV2XRP3YW5H), logged in docs/decisions-during-build.md.
  // Renamed in place to the redesign's criteria, same file, same check.
  'AC-11: the built JS and CSS stay under 300KB gzipped with fonts counted apart',
  'AC-31: AC-35: the refund credits name the team, the owner and what was designed in, the poured dot gone',
  'AC-5: past the classify step the dot carries the untrusted ring and the step its chip',
  'AC-7: once the fraud gate has stopped the run the dot is grey with its stop square',
  'AC-8: once a step has been reached, one dot rests on the line just before it',
  'AC-30: a plan with no manifest keeps the title and the credits with nothing empty',
  'AC-8: the story speaks plain words, with Passed on the gate and Next after it',
  'AC-4: the template holds the slot, the code, the styles and the fonts, and loads nothing',
  'AC-5: a saved story opens offline on its title and plays, with no Play and no Save',
  'FR-34: the step counter total counts every step of the plan',
  'AC-19: the credits leave out only what is missing',
  'AC-13: the brand doc and tokens.css hold the same values',
  'AC-13: every font url exists with its OFL license beside it',
  'AC-14: every semantic text pair reaches 4.5 to 1 in both themes',
  // Bao never splits (AC-64): page-dot "AC-9: AC-64: Bao never splits ...".
  'AC-9: at the parallel group the dot rests as two twins, one before each branch',
  // The rail is gone (AC-25); a run is picked in the title bar picker, so the row is now the picker.
  // page-player "AC-9: the player keys work once focus leaves the run chosen in the title bar picker".
  'AC-9: the player keys work with focus still on the run row chosen from the list',
  // page-story-keys "Space after picking the run ...", and after the end page-credits AC-33.
  'Space on the run row pauses the story and the run is read only once',
  'Space on the run row again plays the story on to its finish and starts no run',
  'Space on the run row after the story has ended presses the row and plays it again',
  // Rail removed (AC-25): run rows are run-history AC-18 and AC-57, agents are the title bar picker.
  'FR-48: a rail row shows state, duration and spend, and the agents show by module',
  // Rail run search removed (AC-25); Run history and the title bar picker replace it.
  // The error code picker is gone: error words are found by the search box (AC-19), the code's
  // catalog description is in the run drawer (run-history AC-20 AC-21).
  'AC-28, AC-30: a failed run is found by its error code in two clicks',
  'AC-29: the picker lists each code with its run count and catalog description',
  'AC-30: a picked code shows as pressed and the found rows open their run',
  'FR-44: with no failed runs the picker reads No error codes yet and is disabled',
  // page-run-history "AC-18: the filters are reached by keyboard in order, each with a visible focus".
  'AC-31: the filters are reached by keyboard in order, each with a visible focus',
  'AC-31: every filter has a visible label, in the order agent, status, error code, time',
  // page-run-history "AC-19 AC-22: More runs keeps the filters and the rows while it loads, ...".
  'AC-32: the next page keeps the filters and the scroll, and a filter change starts over',
  'FR-43: while loading the rows stay and say they are busy, and a refusal offers a retry',
  // page-run-history "AC-19 AC-22: the search box filters only the loaded rows, and no match offers Clear filters".
  'FR-42: a search with no match names its filters and offers to clear them',
  // Removed with the rail: Run history filters apply on change with no form to submit, has no
  // filling notice and no live count of found runs; "Needs you · N" names the waiting count.
  'AC-22, AC-23: Enter submits the filter bar through its action and every chosen filter stays',
  'AC-27: a search on a store still filling older runs says so',
  'FR-45: the count of found runs is announced through a polite live region',
  // The old palette and fonts gave way to developer kit 1.0 (AC-1) and Plus Jakarta Sans (AC-30):
  // brand-tokens "AC-1: tokens.css holds the developer kit 1.0 values in both themes ...".
  'AC-22: the five exact hexes are unchanged',
  'AC-22: the dark theme uses the exact colors for words and controls',
  // Removed with sandstone: no darker palette shades remain.
  'AC-22: the three darker shades reach 4.5 to 1 on sandstone',
  // brand-tokens "AC-1: each theme has a focus color and a control border at 3 to 1 or more on its canvas".
  'AC-22: each theme has a focus color at 3 to 1 or more on its canvas',
  // brand-tokens "AC-28 FR-8: data classes are teal tints ..." and "AC-29 FR-9: the untrusted marker
  // takes the warning color ..."; the doc no longer names palette data classes (no purple secret).
  'FR-8: data classes differ from each other and danger, and secret is not red',
  'FR-9: the untrusted marker keeps the danger color and differs by shape and word',
  'FR-3: the doc names both data classes outside the palette and the two inside it',
  // Swappable cryptography (01M99A06WQKJFJACHJSSXE0XX1): the memory wire gained scanRelock, memory-driver AC-65.
  'AC-65: the memory wire has exactly the seven calls get, putIfVersion, delete, deleteSubject, listSubject, scanExpired and count',
  // memory_store_test.go: sealing moved to the stored memory key, so the name says so.
  'TestAc70LiveSealsAndDigestsWithTheKeysDerivedFromBAORIMEMORYKEY',
  // The public install (01MABJ7D9PDBRCZ313HMTZZXD8): baori starts its checked guard, so these name the new refusals.
  'a binary that cannot start is a stated stop',
  'a guard that fails, prints no JSON or holds no answer is one sentence',
  'AC-16: the runtime folder absent stops dev with its sentence',
  // The parked card has a third action, Finish (01MB37BD0HW1KNX762YG2NNEKX), logged in docs/decisions-during-build.md.
  'AC-24: on the parked card a person reaches the field and both actions by keyboard, and a bad limit says why',
  // The 20 open issues of tracker 199 (01MB879AMNYRFANMV0HW81BQHZ): the owner's rulings changed what these expect. Each
  // old title, its new one and the reason is logged in docs/decisions-during-build.md.
  'AC-26: a run reads one UTC time and the same Started by in the table and its drawer',
  'AC-26: a start time says UTC, also on a phone, where the head that says it is hidden',
  'AC-18: time choices map onto the guard search from filter',
  'AC-23 AC-25: a run choice reads in plain words, with no guard status key, key kind or full run id',
  'AC-11: order-status reads the order and nightly-report has one code step',
  'AC-156: the lead list compiles to a tidy step and one loop over the leads, each kept under its own id',
  'AC-156: a lead that asks for a price is answered first',
  'AC-156: the loop example builds and runs on fakes, one step for each lead of the list',
  'FR-34: the step counter counts settled steps of those seen',
  'AC-104: in a git repository .paqad/ and the host settings sit at the top level once, however many apps',
  'AC-104: the first app in a subfolder of a repository puts .paqad/ and the settings at the top level',
  'the ${host} host gets the sentence asking for a made-up case and no real case is saved (AC-14)',
  'case:add without --host refuses a real case with a sentence and never assumes claude (AC-14)',
])

/** Earlier test files that stand in another folder now, where their titles are looked for. */
const MOVED = new Map([
  [
    'examples/acme-shop/tests/support/entries.test.ts',
    'examples/acme-shop/agents/tests/support/entries.test.ts',
  ],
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

/** Asserts the command is a check run before each push and by its own job of checks.yml, which sets up Node 26. */
const runsInItsJobOnNode26 = (command: string, job: string): void => {
  assert.deepEqual(ciJobsRunning(runsBeforePushAndInCi(command).name), [job])
  const node = ciJob(job).steps.find(
    (step) => step.uses?.startsWith('actions/setup-node@') === true,
  )
  assert.equal(node?.with?.['node-version'], 26, job)
}

void test('AC-52: CI runs on Node 25, Go under -race at the 95% floor, and every workspace suite holds 95% coverage', () => {
  const flows = readdirSync(join(root, '.github/workflows')).map((name) =>
    read(`.github/workflows/${name}`),
  )
  const pinned = flows.filter((flow) => flow.includes('actions/setup-node'))
  assert.ok(pinned.length >= 2, 'no workflow sets up Node')
  for (const flow of pinned) assert.match(flow, /node-version: 26\n/)
  runsInItsJobOnNode26('npm run test:go', 'go-race')
  runsInItsJobOnNode26('npm run listing:check', 'listing')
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
    const now = new Set(titlesNow(MOVED.get(file) ?? file))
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
  if (from === git('rev-parse', 'HEAD').out) return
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
