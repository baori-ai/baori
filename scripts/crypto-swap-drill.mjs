#!/usr/bin/env node
// The swap drill (#115, FR-33): the one local command, and what the crypto-swap-drill CI job runs. It swaps each job
// of a copy of packages/contract/crypto/crypto-suite.json to the test-only swap-drill driver and back, one job at a
// time, in Go (runtime/internal/cryptojob/drill, built with the swapdrill tag) and then in Node
// (packages/contract/test/crypto-swap-drill.test.ts). Data sealed or signed before each switch must still open or
// verify. It then checks that a drill with one job's wiring broken fails, and that a release build refuses a suite
// naming swap-drill and carries no drill driver. Every step runs alone, never beside the full suite, so it fits a
// small machine. The shipped suite file is never changed.
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const drillPackage = './internal/cryptojob/drill/'
const swapTest = 'TestAC55EveryJobIsSwappedToTheDrillDriverAndBackAndDataMadeBeforeStillOpens'

/** Go names a subtest by its name with spaces turned into underscores; -run reads each level as a pattern. */
const escaped = (name) => name.replaceAll(' ', '_').replace(/[.+]/gu, (c) => `\\${c}`)

/** The swaps of the shipped suite, named as the Go drill names its subtests: each job but transit, each lock. */
export function swapsOf(suite) {
  const locks = suite.signing.longLived.split('+').map((_, i) => `signing.longLived lock ${i + 1}`)
  return [...locks, 'signing.request', 'sealing', 'mac', 'keyedDigest', 'kdf', 'digest']
}

/** The Node drill's tests, one job at a time, by the job name in each test title. */
export const nodeSteps = [
  'every Node drill driver passes the shared conformance harness',
  'drill swap of signing.longLived:',
  'drill swap of signing.request:',
  'drill swap of sealing:',
  'drill swap of mac:',
  'drill swap of keyedDigest:',
  'drill swap of kdf:',
  'drill swap of digest:',
  'a suite copy never changes the shipped suite',
]

const regexOf = (text) => text.replace(/[.*+?^${}()|[\]\\]/gu, (c) => `\\${c}`)

const goTest = (run) => ['test', '-tags', 'swapdrill', '-count=1', '-v', '-run', run, drillPackage]
const tsxTest = (pattern, file) => ['tsx', '--test', '--test-name-pattern', pattern, file]

/** The Go steps: each swap alone, then the drill with one job's wiring broken. */
const goSteps = (suite) => [
  ...swapsOf(suite).map((swap) => ({
    label: `Go drill: ${swap}`,
    command: 'go',
    args: goTest(`^${swapTest}$/^${escaped(swap)}$`),
    cwd: join(root, 'runtime'),
    expect: `--- PASS: ${swapTest}/${swap.replaceAll(' ', '_')} `,
  })),
  {
    label: 'Go drill: one job with broken wiring fails the drill',
    command: 'go',
    args: goTest('^TestAC56OneJobsBrokenWiringFailsTheDrill$'),
    cwd: join(root, 'runtime'),
    expect: '--- PASS: TestAC56OneJobsBrokenWiringFailsTheDrill ',
  },
]

/**
 * Every step of the drill, in order: a label, the command, its arguments, the folder and what shows it ran. A test
 * filter that matches nothing still passes, so each step must show its own test passing.
 */
export function steps(suite) {
  return [
    ...goSteps(suite),
    ...nodeSteps.map((name) => ({
      label: `Node drill: ${name.replace(/:$/u, '')}`,
      command: 'npx',
      args: tsxTest(regexOf(name), 'test/crypto-swap-drill.test.ts'),
      cwd: join(root, 'packages/contract'),
      expect: /ℹ pass [1-9]/u,
    })),
    {
      label:
        'A suite file change moves the job; a release build refuses swap-drill and has no drill driver',
      command: 'npx',
      args: tsxTest('AC-9|AC-57', 'test/crypto-swap-drill-go-proof.test.ts'),
      cwd: root,
      expect: /ℹ pass [1-9]/u,
    },
  ]
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const suite = JSON.parse(
    readFileSync(join(root, 'packages/contract/crypto/crypto-suite.json'), 'utf8'),
  )
  const failed = []
  for (const step of steps(suite)) {
    process.stdout.write(`\n== ${step.label}\n`)
    const ran = spawnSync(step.command, step.args, {
      cwd: step.cwd,
      encoding: 'utf8',
      maxBuffer: 2 ** 26,
    })
    process.stdout.write(`${ran.stdout ?? ''}${ran.stderr ?? ''}`)
    const out = ran.stdout ?? ''
    const ranIt =
      step.expect === undefined ||
      (typeof step.expect === 'string' ? out.includes(step.expect) : step.expect.test(out))
    if (ran.status !== 0 || !ranIt) failed.push(step.label)
  }
  for (const label of failed) process.stderr.write(`swap drill failed: ${label}\n`)
  process.stdout.write(failed.length === 0 ? '\nThe swap drill passed.\n' : '')
  process.exitCode = failed.length === 0 ? 0 : 1
}
