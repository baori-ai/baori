#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

import { shardOf, sliceOf, weightsOf } from './checks/shard.mjs'

const TEST_LIMIT_MS = 600_000

const ALONE = [
  'test/guard-load-acceptance.test.ts',
  'test/living-view-acceptance.test.ts',
  'test/rules-runner.test.ts',
]

const root = join(import.meta.dirname, '..')
/** The root test files (the plugin build test among them) and the erase joining test left under test/phase-i. */
const testsIn = (folder) =>
  readdirSync(join(root, folder))
    .filter((name) => name.endsWith('.test.ts'))
    .map((name) => `${folder}/${name}`)
/** This shard's files (every file when BAORI_SHARD is unset); the timed ones run alone inside it. */
const files = sliceOf(
  [...testsIn('test'), ...testsIn('test/phase-i')],
  shardOf(),
  weightsOf('tooling'),
)

/** The tests' environment: the shard picks the files here, so no test sees it and each runs as in a whole run. */
const testEnv = { ...process.env }
delete testEnv.BAORI_SHARD

/** What node --test prints, and after each file the seconds it took, from which the slices are planned. */
const REPORTERS = ['spec', import.meta.resolve('./checks/file-seconds.mjs')].flatMap((reporter) => [
  `--test-reporter=${reporter}`,
  '--test-reporter-destination=stdout',
])

const tsx = (args) =>
  spawnSync(
    'npx',
    [
      ...['tsx', '--test', `--test-timeout=${TEST_LIMIT_MS}`, '--test-force-exit'],
      ...REPORTERS,
      ...args,
    ],
    { cwd: root, stdio: 'inherit', env: testEnv },
  ).status ?? 1

const run = (args, chosen) => (chosen.length === 0 ? 0 : tsx([...args, ...chosen]))
const together = run(
  [],
  files.filter((file) => !ALONE.includes(file)),
)
const alone = run(
  ['--test-concurrency=1'],
  files.filter((file) => ALONE.includes(file)),
)
process.exit(together === 0 && alone === 0 ? 0 : 1)
