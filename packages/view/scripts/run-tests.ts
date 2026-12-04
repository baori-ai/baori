import { spawnSync } from 'node:child_process'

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

if (process.argv[1]?.endsWith('run-tests.ts') === true) {
  const { args, nodeOptions } = forReporter(
    forBrowser(process.argv.slice(2)),
    process.env.NODE_OPTIONS ?? '',
  )
  const { status } = spawnSync('tsx', args, {
    stdio: 'inherit',
    env: { ...process.env, NODE_OPTIONS: nodeOptions },
  })
  process.exitCode = status ?? 1
}
