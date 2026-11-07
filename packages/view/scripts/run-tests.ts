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

if (process.argv[1]?.endsWith('run-tests.ts') === true) {
  const { args, nodeOptions } = forReporter(process.argv.slice(2), process.env.NODE_OPTIONS ?? '')
  const { status } = spawnSync('tsx', args, {
    stdio: 'inherit',
    env: { ...process.env, NODE_OPTIONS: nodeOptions },
  })
  process.exitCode = status ?? 1
}
