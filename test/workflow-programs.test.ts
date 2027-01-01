// @obligation AC-119
// A runner has the programs its image ships and no other, and macOS has no Go on the path. So each job of these
// workflows installs what its steps call before the first step that calls it, also when a script or a test makes the call.
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Step {
  readonly uses?: string
  readonly run?: string
  readonly with?: Readonly<Record<string, unknown>>
}

/** What no image gives: how a command line and a source call it, and the step that installs it. */
const PROGRAMS = [
  {
    name: 'go',
    said: /^\s*go /mu,
    called: /(?:execFile|spawn)(?:Sync)?\(\s*'go'/u,
    installs: /^actions\/setup-go@/mu,
  },
  {
    name: 'golangci-lint',
    said: /^\s*golangci-lint /mu,
    called: /(?:execFile|spawn)(?:Sync)?\(\s*'golangci-lint'/u,
    installs: /^golangci\/golangci-lint-action@/mu,
  },
  {
    name: 'softhsm2-util',
    said: /^\s*softhsm2-util /mu,
    called: /execFileSync\('softhsm2-util'/u,
    installs: /apt-get install .*\bsofthsm2\b/u,
  },
  {
    name: 'claude',
    said: /plugin-validate\.mjs/u,
    called: /(?:execFile|spawn)(?:Sync)?\(\s*'claude'/u,
    installs: /npm install -g .*@anthropic-ai\/claude-code@/u,
  },
] as const

/** The file and every file of the repository it imports, by its relative imports. */
const reached = (file: string, seen = new Set<string>()): Set<string> => {
  if (seen.has(file)) return seen
  seen.add(file)
  for (const [, from = ''] of read(file).matchAll(/(?:from|import\() ?'(\.[^']+)'/gu)) {
    const path = join(dirname(file), from)
    const source = [path, path.replace(/\.js$/u, '.ts')].find((one) => existsSync(join(root, one)))
    if (source !== undefined) reached(source, seen)
  }
  return seen
}

const filesIn = (run: string): string[] =>
  [...run.matchAll(/(?:scripts|test)\/[\w./-]+\.(?:mjs|ts)/gu)].flatMap(([file]) => [
    ...reached(file),
  ])

const WORKFLOWS = [
  'presence-helpers',
  'signing-s6',
  'plugin-publish',
  'plugin-after-release',
  'plugin-sync-check',
]

const jobs = WORKFLOWS.flatMap((name) => {
  const flow = parse(read(`.github/workflows/${name}.yml`)) as {
    jobs: Record<string, { steps: readonly Step[] }>
  }
  return Object.entries(flow.jobs).map(([job, { steps }]) => ({ name: `${name} ${job}`, steps }))
})

void test('AC-119: a job installs every program its steps call that its runner does not ship', () => {
  const needs: Record<string, string[]> = {}
  for (const { name, steps } of jobs)
    for (const { name: program, said, called, installs } of PROGRAMS) {
      const calls = ({ run = '' }: Step): boolean =>
        said.test(run) || filesIn(run).some((file) => called.test(read(file)))
      const first = steps.findIndex(calls)
      if (first === -1) continue
      ;(needs[program] ??= []).push(name)
      const installed = steps.findIndex(({ uses = '', run = '' }) =>
        installs.test(`${uses}\n${run}`),
      )
      assert.ok(installed !== -1 && installed < first, `${name} calls ${program}, not installed`)
    }
  const helpers = ['presence-helpers mac', 'presence-helpers linux']
  assert.deepEqual(needs.go, [...helpers, 'presence-helpers publish', 'signing-s6 verify'])
  assert.deepEqual(needs['golangci-lint'], ['presence-helpers linux'])
  assert.deepEqual(needs['softhsm2-util'], ['presence-helpers linux'])
  assert.deepEqual(needs.claude, ['plugin-publish build'])
})

void test('AC-119: the Go a job sets up is the one of every module its tests build', () => {
  const goOf = (file: string): string[] => read(file).match(/^(?:go|toolchain) .*$/gmu) ?? []
  assert.equal(goOf('runtime/go.mod').length, 2)
  assert.deepEqual(goOf('helpers/presence/linux/go.mod'), goOf('runtime/go.mod'))
})
