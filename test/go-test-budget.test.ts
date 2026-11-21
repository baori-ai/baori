import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { GO_PROOF_LIMIT_MS } from './go-proofs/runner.js'

// The Go tests under -race with cgo, before a push and in CI, and the 5-minute budget (RL-f26f).

const root = join(import.meta.dirname, '..')
const budget = join(root, 'scripts/go-test-budget.mjs')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Stubbed {
  readonly status: number | null
  readonly stdout: string
  readonly seen: string
}

/** Runs the budget script over a stand-in go that records its cgo setting and arguments. */
const withStubGo = (exit: number, seconds: string, leaves = ''): Stubbed => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-go-budget-'))
  try {
    const tree = join(folder, 'tree')
    mkdirSync(tree)
    spawnSync('git', ['init', '-q'], { cwd: tree })
    const record = join(folder, 'seen')
    const go = join(folder, 'go')
    const leave = leaves === '' ? '' : `echo run > "${join(tree, leaves)}"\n`
    writeFileSync(
      go,
      `#!/bin/sh\necho "$CGO_ENABLED $*" > "${record}"\n${leave}exit ${String(exit)}\n`,
    )
    chmodSync(go, 0o755)
    const run = spawnSync(process.execPath, [budget, go, 'test', '-race', './...'], {
      cwd: tree,
      encoding: 'utf8',
      env: { ...process.env, CGO_ENABLED: '0', BAORI_GO_TEST_BUDGET_SECONDS: seconds },
    })
    return {
      status: run.status,
      stdout: run.stdout + run.stderr,
      seen: readFileSync(record, 'utf8').trim(),
    }
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

void test('AC-7: test:go runs every runtime package under -race with cgo, before each push and in CI', () => {
  const scripts = (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts
  assert.match(
    scripts['test:go'] ?? '',
    /^cd runtime && node \.\.\/scripts\/go-test-budget\.mjs go test -race .* \.\/\.\.\. /u,
  )
  assert.match(read('lefthook.yml'), /^pre-push:[\s\S]*- name: go-race\n\s+run: npm run test:go$/mu)
  assert.match(read('.github/workflows/go-race.yml'), /run: npm run test:go$/mu)
  assert.match(read('scripts/go-test-budget.mjs'), /BAORI_GO_TEST_BUDGET_SECONDS \?\? 300\)/u)
})

void test('AC-7: the Go tests run with CGO_ENABLED=1 even when the shell turned cgo off', () => {
  const run = withStubGo(0, '300')
  assert.equal(run.status, 0)
  assert.equal(run.seen, '1 test -race ./...')
  assert.equal(run.stdout, '')
})

void test('AC-7: a run over the budget prints a report line and still passes', () => {
  const run = withStubGo(0, '-1')
  assert.equal(run.status, 0)
  assert.match(run.stdout, /^Report: the Go tests with -race took \d+s, over the -1s budget/u)
})

void test('AC-7: a failing Go run fails whatever its time', () => {
  assert.equal(withStubGo(3, '-1').status, 3)
  assert.equal(withStubGo(3, '300').status, 3)
})

void test('a Go test that leaves a file in the source tree fails the run and names the file', () => {
  const run = withStubGo(0, '300', 'INDEX.md')
  assert.equal(run.status, 1)
  assert.match(run.stdout, /The Go tests left 1 files in the source tree[^\n]*\nINDEX\.md\n/u)
  assert.equal(withStubGo(0, '300').status, 0)
})

void test('a Go proof run that hangs is ended within ten minutes, and its results never start the next test inside its exit callback', () => {
  assert.equal(GO_PROOF_LIMIT_MS, 600_000)
  const runner = read('test/go-proofs/runner.ts')
  assert.match(runner, /timeout: GO_PROOF_LIMIT_MS/u)
  assert.match(runner, /setImmediate\(\(\) => \{\s+resolve\(found\)/u)
})
