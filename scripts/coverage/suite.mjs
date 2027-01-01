// The test script of a package that has a coverage floor, run on some of its files or on merged coverage. The script in
// its package.json stays the only place that says which sources count and what the floor is.
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { delimiter, join } from 'node:path'
import process from 'node:process'

const root = join(import.meta.dirname, '../..')

/** The parts of the checks whose coverage is judged as one, and the folder of each. */
export const SUITES = { framework: 'packages/baori', view: 'packages/view' }

const [TS, TSX] = ['test/*.test.ts', 'test/*.test.tsx']
const COVERAGE_FLAG = /^--(?:experimental-test-coverage|test-coverage-.+)$/u
/** A word with no meaning to a shell but its own: plain characters, and parts in single quotes. */
const PLAIN = /^(?:[\w@%+=:,./-]|'[^']*')+$/u

const scriptOf = (workspace) => {
  const { test } = JSON.parse(readFileSync(join(workspace, 'package.json'), 'utf8')).scripts
  if (!test.split(' ').includes(TS))
    throw new Error(`The test script of ${workspace} names no ${TS}, so no slice of it can run.`)
  return test
}

/** The commands of the script, each as its words with the files in the place of the patterns. No shell reads them. */
const commandsOf = (workspace, files) =>
  scriptOf(workspace)
    .split(' && ')
    .map((command) =>
      (command.match(/(?:[^\s']|'[^']*'?)+/gu) ?? []).flatMap((word) => {
        if (word === TS) return files
        if (word === TSX) return []
        if (PLAIN.test(word)) return [word.replaceAll("'", '')]
        throw new Error(
          `The test script of ${workspace} needs a shell for ${word}, so no slice of it can run.`,
        )
      }),
    )

/** Runs the commands one after another and stops at the first that fails, as && does. */
const run = (commands, workspace, env) => {
  for (const [program, ...args] of commands) {
    const { status } = spawnSync(program, args, {
      cwd: workspace,
      stdio: 'inherit',
      env: {
        ...process.env,
        ...env,
        PATH: `${join(root, 'node_modules/.bin')}${delimiter}${process.env.PATH ?? ''}`,
      },
    })
    if (status !== 0) return status ?? 1
  }
  return 0
}

/** The test files the script's own patterns stand for. */
export const testFiles = (workspace) => {
  const ends = scriptOf(workspace).includes(TSX) ? /\.test\.tsx?$/u : /\.test\.ts$/u
  return readdirSync(join(workspace, 'test'))
    .filter((name) => ends.test(name) && !name.includes('-firefox.test.'))
    .map((name) => `test/${name}`)
}

/** Runs some of the suite's files with no floor, each process leaving its raw coverage in the folder. */
export const runFiles = (workspace, files, raw) => {
  const [tests] = commandsOf(workspace, files)
  const words = tests.filter((word) => !COVERAGE_FLAG.test(word))
  return run([words], workspace, { NODE_V8_COVERAGE: raw })
}

/** Runs the script on merged coverage alone: Node reads the raw files as its own, counts them and judges the floor. */
export const judge = (workspace, raw) =>
  run(commandsOf(workspace, [join(import.meta.dirname, 'judge.test.mjs')]), workspace, {
    BAORI_COVERAGE_RAW: raw,
    NODE_V8_COVERAGE: undefined,
  })
