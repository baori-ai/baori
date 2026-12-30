// The test script of a package that has a coverage floor, run on some of its files or on merged coverage. The script in
// its package.json stays the only place that says which sources count and what the floor is.
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { delimiter, join } from 'node:path'
import process from 'node:process'

const root = join(import.meta.dirname, '../..')

/** The parts of the checks whose coverage is judged as one, and the folder of each. */
export const SUITES = { framework: 'packages/baori', view: 'packages/view' }

const PATTERNS = /test\/\*\.test\.ts(?: test\/\*\.test\.tsx)?/u
const COVERAGE_FLAGS = / --(?:experimental-test-coverage|test-coverage-\S+)/gu

const scriptOf = (workspace) => {
  const { test } = JSON.parse(readFileSync(join(workspace, 'package.json'), 'utf8')).scripts
  if (!PATTERNS.test(test))
    throw new Error(
      `The test script of ${workspace} names no test/*.test.ts, so no slice of it can run.`,
    )
  return test
}

const shell = (command, workspace, env) =>
  spawnSync('sh', ['-c', command], {
    cwd: workspace,
    stdio: 'inherit',
    env: {
      ...process.env,
      ...env,
      PATH: `${join(root, 'node_modules/.bin')}${delimiter}${process.env.PATH ?? ''}`,
    },
  }).status ?? 1

/** The test files the script's own patterns stand for. */
export const testFiles = (workspace) => {
  const ends = scriptOf(workspace).includes('*.test.tsx') ? /\.test\.tsx?$/u : /\.test\.ts$/u
  return readdirSync(join(workspace, 'test'))
    .filter((name) => ends.test(name) && !name.includes('-firefox.test.'))
    .map((name) => `test/${name}`)
}

/** Runs some of the suite's files with no floor, each process leaving its raw coverage in the folder. */
export const runFiles = (workspace, files, raw) => {
  const [tests] = scriptOf(workspace).split(' && ')
  const command = tests.replaceAll(COVERAGE_FLAGS, '').replace(PATTERNS, files.join(' '))
  return shell(command, workspace, { NODE_V8_COVERAGE: raw })
}

/** Runs the script on merged coverage alone: Node reads the raw files as its own, counts them and judges the floor. */
export const judge = (workspace, raw) =>
  shell(
    scriptOf(workspace).replace(PATTERNS, join(import.meta.dirname, 'judge.test.mjs')),
    workspace,
    { BAORI_COVERAGE_RAW: raw, NODE_V8_COVERAGE: undefined },
  )
