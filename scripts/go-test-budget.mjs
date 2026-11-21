#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { performance } from 'node:perf_hooks'
import process from 'node:process'

// Runs the Go test command it is given with cgo on, which the race detector needs, and reports a
// run over the time budget (RL-f26f: 5 minutes on a developer machine) without failing it: the
// owner ruled that a slow run is a finding to look at, not a broken push. A Go test that leaves a
// file in the source tree fails the run: each test writes under t.TempDir(), never beside its code.

const BUDGET_SECONDS = Number(process.env.BAORI_GO_TEST_BUDGET_SECONDS ?? 300)

const [command, ...args] = process.argv.slice(2)
if (command === undefined) {
  process.stderr.write('Give the Go test command to run, such as go test -race ./...\n')
  process.exit(2)
}

const untracked = () => {
  const listed = spawnSync('git', ['ls-files', '--others', '--exclude-standard'], {
    encoding: 'utf8',
  })
  if (listed.status !== 0) {
    process.stderr.write(`git could not list the untracked files: ${listed.stderr}\n`)
    process.exit(1)
  }
  return new Set(listed.stdout.split('\n').filter((line) => line !== ''))
}

const before = untracked()
const started = performance.now()
const run = spawnSync(command, args, {
  stdio: 'inherit',
  env: { ...process.env, CGO_ENABLED: '1' },
})
const seconds = Math.round((performance.now() - started) / 1000)

if (run.error !== undefined) {
  process.stderr.write(`${command} did not start: ${run.error.message}\n`)
  process.exit(1)
}
const left = [...untracked()].filter((file) => !before.has(file))
if (left.length > 0) {
  process.stderr.write(
    `The Go tests left ${String(left.length)} files in the source tree; write them under t.TempDir() instead:\n${left.join('\n')}\n`,
  )
  process.exit(1)
}
if (seconds > BUDGET_SECONDS) {
  process.stdout.write(
    `Report: the Go tests with -race took ${seconds}s, over the ${BUDGET_SECONDS}s budget of RL-f26f. The run still counts; look at the slow packages.\n`,
  )
}
process.exit(run.status ?? 1)
