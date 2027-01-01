import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const SCREEN = '--test-reporter=spec'
const NAMED = /(?:^|\s)--test-reporter(-destination)?[=\s](\S+)/g

export interface TestRun {
  readonly args: readonly string[]
  readonly nodeOptions: string
}

/**
 * Node refuses a reporter in NODE_OPTIONS beside this script's two destinations, so the one named
 * there takes the screen's place and leaves NODE_OPTIONS, and the lcov the floor reads stays.
 */
export function forReporter(args: readonly string[], nodeOptions: string): TestRun {
  const named = [...nodeOptions.matchAll(NAMED)]
    .filter(([, destination]) => destination === undefined)
    .at(-1)?.[2]
  return {
    args:
      named === undefined
        ? args
        : args.map((arg) => (arg === SCREEN ? `--test-reporter=${named}` : arg)),
    nodeOptions: nodeOptions.replace(NAMED, '').trim(),
  }
}

const FIREFOX_FILE = /-firefox\.test\.tsx?$/u

/**
 * The Firefox files run only under `npm run test:firefox` (`--firefox`), which CI runs on a host
 * where Firefox starts; the default run leaves them out, so nothing in them ever skips.
 */
export function forBrowser(args: readonly string[]): readonly string[] {
  const firefox = args.includes('--firefox')
  return args
    .filter((arg) => arg !== '--firefox')
    .filter((arg) => firefox === FIREFOX_FILE.test(arg) || arg.startsWith('-'))
}

const UNREAD_COVERAGE = 'Could not report code coverage'
const NONE_FAILED = /^(?:ℹ|#) fail 0$/mu

/**
 * True when every test passed and only the coverage report failed, because Node found a coverage file one of its own
 * test processes left half written. Node's runner does this now and then; the run says nothing about the code.
 */
export function coverageUnread(status: number | null, output: string): boolean {
  return status !== 0 && output.includes(UNREAD_COVERAGE) && NONE_FAILED.test(output)
}

/** One run of the suite, its output shown once it ends and kept to judge. */
const runOnce = (
  args: readonly string[],
  nodeOptions: string,
  raw: string | undefined,
): { status: number | null; output: string } => {
  const run = spawnSync('tsx', args, {
    stdio: ['inherit', 'pipe', 'pipe'],
    encoding: 'utf8',
    maxBuffer: 512 * 1024 * 1024,
    env: {
      ...process.env,
      NODE_OPTIONS: nodeOptions,
      ...(raw === undefined ? {} : { NODE_V8_COVERAGE: raw }),
    },
  })
  process.stdout.write(run.stdout)
  process.stderr.write(run.stderr)
  return { status: run.status, output: `${run.stdout}\n${run.stderr}` }
}

const MERGE = join(import.meta.dirname, '../../../scripts/coverage-merge.mjs')

/** Judges the coverage the finished run left, without the half written file, so no test runs a second time. */
const judgeKept = (raw: string): number =>
  spawnSync('node', [MERGE, '--raw', raw, '--workspace', process.cwd()], { stdio: 'inherit' })
    .status ?? 1

/** Runs the suite once and keeps its raw coverage until the floor is judged. */
const runKept = (args: readonly string[], nodeOptions: string): number => {
  const raw = mkdtempSync(join(tmpdir(), 'baori-view-raw-'))
  try {
    const run = runOnce(args, nodeOptions, raw)
    if (!coverageUnread(run.status, run.output)) return run.status ?? 1
    process.stderr.write(
      'Every test passed but Node could not read one coverage file, so the floor is judged on the others.\n',
    )
    return judgeKept(raw)
  } finally {
    rmSync(raw, { recursive: true, force: true })
  }
}

if (process.argv[1]?.endsWith('run-tests.ts') === true) {
  const { args, nodeOptions } = forReporter(
    forBrowser(process.argv.slice(2)),
    process.env.NODE_OPTIONS ?? '',
  )
  const whole =
    args.includes('--experimental-test-coverage') && process.env.BAORI_COVERAGE_RAW === undefined
  process.exitCode = whole
    ? runKept(args, nodeOptions)
    : (runOnce(args, nodeOptions, undefined).status ?? 1)
}
