import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { failingFirst, loadProofs } from './guard-load-acceptance-proofs.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'
const changeSubject = 'The guard refuses a plan that breaks the contract at load'
const maxOutput = 256 * 1024 * 1024

interface Run {
  failed: boolean
  stdout: string
  stderr: string
}

const run = (
  command: string,
  args: string[],
  { cwd = root, env = process.env }: { cwd?: string; env?: NodeJS.ProcessEnv } = {},
): Promise<Run> =>
  new Promise((resolve) => {
    execFile(command, args, { cwd, env, maxBuffer: maxOutput }, (error, stdout, stderr) => {
      resolve({ failed: error !== null, stdout, stderr })
    })
  })

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const allProving = Object.values(loadProofs).flat()
const packages = [...new Set(allProving.map((name) => `./${dirname(name)}`))]
const names = [...new Set(allProving.map((name) => name.slice(dirname(name).length + 1)))]
/** Every guard these proofs start keeps its runs on a fresh embedded store file, as baori dev does. */
const onEmbedded = { ...process.env, BAORI_TEST_STORE: 'embedded' }

/**
 * The load thresholds of the durable store, stated here: 1,000 runs paused at their approval on the
 * embedded store, then answered through the approvals API by 8 people at once while the answered
 * runs resume, and each answer acknowledged within 50 ms at the 95th percentile. It runs without
 * the race detector, which slows every call it watches. On a GitHub-hosted runner the limit is
 * 300 ms: the same code measured 64 to 219 ms there and 27 ms on an idle laptop, so the shared
 * runner's hardware decides the number (owner rulings 2026-12-06, D-01M96G4VHJR6ZMV2BM1JG474W4).
 */
const loadRuns = 1000
const laptopP95Ms = 50
const hostedRunnerP95Ms = 300
const answerP95Ms = process.env.GITHUB_ACTIONS === 'true' ? hostedRunnerP95Ms : laptopP95Ms
const answerers = 8
const loadRun = run(
  'go',
  ['test', '-count=1', '-v', '-run', '^TestNFR1NFR4', './internal/server'],
  {
    cwd: join(root, 'runtime'),
    env: {
      ...onEmbedded,
      BAORI_LOAD_RUNS: String(loadRuns),
      BAORI_LOAD_ANSWER_P95_MS: String(answerP95Ms),
      BAORI_LOAD_ANSWERERS: String(answerers),
    },
  },
)

/**
 * The load is measured first and alone in this file: the race-detector proofs and the two tsx runs
 * below start once it has finished, as they would otherwise slow the answers it times.
 */
const afterLoad = (...command: Parameters<typeof run>): Promise<Run> =>
  loadRun.then(() => run(...command))
const provingRun = afterLoad(
  'go',
  ['test', '-race', '-count=2', '-json', '-run', `^(${names.join('|')})$`, ...packages],
  { cwd: join(root, 'runtime'), env: onEmbedded },
)

/** Every run of a test must pass: one failure among the repeats stays a failure. */
const readResults = (stdout: string): Map<string, string> => {
  const results = new Map<string, string>()
  for (const line of stdout.split('\n')) {
    if (!line.startsWith('{')) continue
    const event = JSON.parse(line) as GoEvent
    if (event.Test === undefined || !['pass', 'fail', 'skip'].includes(event.Action ?? '')) continue
    const name = `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`
    if (results.get(name) !== 'fail') results.set(name, event.Action ?? '')
  }
  return results
}

const results = provingRun.then((done) => readResults(done.stdout))

const assertProven = async (id: string): Promise<void> => {
  const proving = loadProofs[id] ?? []
  assert.ok(proving.length > 0, `${id} names no Go test`)
  const found = await results
  const { stderr } = await provingRun
  for (const name of proving) {
    assert.equal(found.get(name), 'pass', `${id}: ${name} did not run and pass. ${stderr}`)
  }
}

const parityRun = afterLoad('npx', ['tsx', '--test', 'test/plan-parity.test.ts'])
const assertParity = async (): Promise<void> => {
  const done = await parityRun
  assert.equal(done.failed, false, done.stdout)
}

const compilerRun = afterLoad('npx', ['tsx', '--test', 'test/sibling-read.test.ts'], {
  cwd: join(root, 'packages', 'baori'),
})
const assertCompiler = async (): Promise<void> => {
  const done = await compilerRun
  assert.equal(done.failed, false, done.stdout)
}

const record = (name: string): string =>
  readFileSync(join(root, 'test', 'guard-load-records', name), 'utf8')

/** The point this branch left main, or nothing where there is no git or no main. */
const mergeBase = async (): Promise<string> => {
  for (const main of ['origin/main', 'main']) {
    const done = await run('git', ['merge-base', 'HEAD', main])
    if (!done.failed) return done.stdout.trim()
  }
  return ''
}

/** Whether this change's own commits are still ahead of the given base. */
const changeIsAhead = async (base: string): Promise<boolean> => {
  const done = await run('git', ['log', '--format=%s', `${base}..HEAD`])
  return done.stdout.split('\n').some((line) => line.includes(changeSubject))
}

void test('AC-1: a mistyped access is refused at start-up and on reload, naming the path and the value', async () => {
  await assertProven('AC-1')
})

void test('AC-2: a missing access is refused, naming the parent path and the field', async () => {
  await assertProven('AC-2')
})

void test('AC-3: a tool field on a code step is refused, so unevaluatedProperties is enforced', async () => {
  await assertProven('AC-3')
})

void test('AC-4: a plan edited to a refused version answers 422 with its good version gone, and the other plan runs', async () => {
  await assertProven('AC-4')
})

void test('AC-5: a plan with two unknown keys gets the same sentence 20 times, compiled afresh', async () => {
  await assertProven('AC-5')
})

void test('AC-6: after a reload, agents and runs give the same refusal sentence', async () => {
  await assertProven('AC-6')
})

void test('AC-7: fixing the file and reloading clears the refusal and a run starts', async () => {
  await assertProven('AC-7')
})

void test('AC-8: an embedded copy one byte away fails and names the command that refreshes it', async () => {
  await assertProven('AC-8')
})

void test('AC-9: the refund plan, the compiled plans and the server plans pass the load check and the sibling rule', async () => {
  await assertProven('AC-9')
})

void test('AC-10: re-runs that the schema compiles and the server plans meet the check; recorded once, not re-run: 43 of 294 engine plans refused, where the spec says 44 of 295, and 0 sibling violators', async () => {
  await assertProven('AC-10')
  const first = JSON.parse(record('first-check.json')) as {
    engine: { unique: number; refused: number }
    server: { unique: number; refused: number }
    spec: { engineUnique: number; engineRefused: number }
    siblingViolators: number
  }
  assert.deepEqual(first.engine, { unique: 294, refused: 43 })
  assert.deepEqual(first.server, { unique: 11, refused: 0 })
  assert.deepEqual(first.spec, { engineUnique: 295, engineRefused: 44 })
  assert.equal(first.siblingViolators, 0)
})

void test('AC-11: the parity test walks the examples folder and fails on an empty walk', async () => {
  await assertParity()
})

void test('AC-12: plan.json goes parsed, agent.yaml as Node parsed it, and raw files are refused by both', async () => {
  await assertParity()
})

void test('AC-13: checkPlan and plan.Validate agree on the derived cases and the compiled plans', async () => {
  await assertParity()
})

void test('AC-14: guard: every row of the table; compiler: only the rows a flow can express', async () => {
  await assertProven('AC-14')
  await assertCompiler()
})

void test('AC-15: the guard and the compiler both give the stored sentence exactly', async () => {
  await assertProven('AC-15')
  await assertCompiler()
})

void test('AC-16: a sibling read gives the identical sentence at build and at reload', async () => {
  await assertProven('AC-16')
  await assertCompiler()
})

void test('AC-17: recorded, not re-run: each failing-first test has a captured FAIL line, TestAMistypedAccessIsRefusedAtLoad by a later overlay since it landed with its fix, and each passes now', async () => {
  await assertProven('AC-17')
  const redRuns = record('red-runs.txt')
  for (const name of failingFirst) assert.ok(redRuns.includes(`--- FAIL: ${name}`), name)
})

void test('AC-18: an approval in a group with a condition binding a write outside it is refused, with 0 sends', async () => {
  await assertProven('AC-18')
})

void test('AC-19: the tests that changed meaning assert the refusals, under names that say so', async () => {
  await assertProven('AC-19')
})

void test('AC-20: an input of 40 at the skip and 99999 at the send is refused with 0 sends', async () => {
  await assertProven('AC-20')
})

void test('AC-21: the same input at the skip and the send goes once, and the result holds the digest with skipped true', async () => {
  await assertProven('AC-21')
})

void test('AC-22: a mapping needing a later key fails the approval naming the key, with 0 sends', async () => {
  await assertProven('AC-22')
})

void test('AC-23: a mapping that gives no object fails the approval, with 0 sends', async () => {
  await assertProven('AC-23')
})

void test('AC-24: no answer on the mapping at the skip fails the approval, with 0 sends', async () => {
  await assertProven('AC-24')
})

void test('AC-25: show failing on a false condition fails the approval, with 0 sends', async () => {
  await assertProven('AC-25')
})

void test('AC-26: a fallback mapping another amount after a skip is refused, with 0 sends', async () => {
  await assertProven('AC-26')
})

void test('AC-27: refund runs at 40, 140 and 1200 match the streams captured from main', async () => {
  await assertProven('AC-27')
})

void test('AC-28: while this change is ahead of main, the contract schema and examples match the merge base; once merged, or with no git or main, nothing is left to compare and the run says so', async (t) => {
  const base = await mergeBase()
  if (base === '' || !(await changeIsAhead(base))) {
    t.diagnostic('this change is not ahead of main here, so nothing was compared')
    return
  }
  const done = await run('git', [
    'diff',
    '--exit-code',
    base,
    '--',
    'packages/contract/schema',
    'packages/contract/examples',
  ])
  assert.equal(done.failed, false, done.stdout)
})

void test('AC-29: a resume reads the keys of children that finished in a group that failed', async () => {
  await assertProven('AC-29')
})

void test('AC-30: a run paused after a group sends nothing twice, and unfinished children run once', async () => {
  await assertProven('AC-30')
})

void test('AC-31: both finishing orders give the same gate outcome, run status and sends, for a true and a false', async () => {
  await assertProven('AC-31')
})

void test('AC-32: a gate never reached behind a failed step fails the run, asked 0 times with 0 sends', async () => {
  await assertProven('AC-32')
})

void test('AC-33: a write behind a gate does not start after a sibling failed, and the gate still answers', async () => {
  await assertProven('AC-33')
})

void test('AC-34: a write in flight goes out once: behind a gate it completes, elsewhere the run parks', async () => {
  await assertProven('AC-34')
})

void test(`AC-17, NFR-1, NFR-4: ${String(loadRuns)} runs on the embedded store, ${String(answerers)} answering at once, each answer acknowledged within ${String(answerP95Ms)} ms at p95`, async () => {
  const done = await loadRun
  assert.equal(done.failed, false, done.stdout + done.stderr)
  assert.match(done.stdout, /--- PASS: TestNFR1NFR4/)
})
