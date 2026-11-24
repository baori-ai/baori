import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { ACCOUNT, HOME, load, root } from './aws-sandbox/harness.js'

interface Deps {
  root: string
  home: string
  runner: (argv: string[]) => { status: number; stdout: string; stderr: string }
  onPath: () => boolean
  fileExists: () => boolean
  now: () => number
  out: (line: string) => void
  err: (line: string) => void
}

const { main } = await load<{ main: (args: string[], deps: Deps) => number }>('aws-sandbox.mjs')

const COMMANDS = [
  ['setup', '--account', ACCOUNT, '--alert-email', 'ops@example.com'],
  ['teardown', '--account', ACCOUNT],
  ['sweep', '--account', ACCOUNT],
]

const withNoRunner = (args: string[]): { code: number; out: string[]; err: string[] } => {
  const out: string[] = []
  const err: string[] = []
  const code = main(args, {
    root,
    home: HOME,
    runner: (argv) => assert.fail(`AC-7 the runner was called with ${argv.join(' ')}`),
    onPath: () => assert.fail('AC-7 PATH was read'),
    fileExists: () => assert.fail('AC-7 a file was read'),
    now: () => assert.fail('AC-7 the clock was read'),
    out: (line) => out.push(line),
    err: (line) => err.push(line),
  })
  return { code, out, err }
}

void test('AC-7: without --yes every subcommand prints its plan, refuses and calls nothing', () => {
  for (const args of COMMANDS) {
    const { code, out, err } = withNoRunner(args)
    assert.equal(code, 1, args[0])
    assert.ok(out.length > 0, `AC-7 ${args[0] ?? ''} printed no plan`)
    assert.match(err.join('\n'), /refusing to run for real without --yes/u)
  }
})

void test('AC-7: --dry-run prints the planned calls and calls nothing', () => {
  for (const args of COMMANDS) {
    const { code, out } = withNoRunner([...args, '--dry-run', '--yes'])
    assert.equal(code, 0, args[0])
    assert.ok(out.length > 0)
  }
  const { out } = withNoRunner([...(COMMANDS[0] ?? []), '--dry-run'])
  assert.ok(out.some((line) => line.startsWith('aws iam create-role --role-name sandbox-deployer')))
  assert.ok(out.some((line) => line.startsWith('go run ./cmd/awspolicy')))
  assert.ok(!out.some((line) => /cosign\.key.*(?:passphrase|PASSWORD)/iu.test(line)))
})

/** Runs the CLI with only a stand-in aws on PATH that answers a different account and records each call. */
const withStubAws = (
  args: string[],
): { status: number | null; stderr: string; calls: string[] } => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-sandbox-aws-'))
  try {
    const record = join(folder, 'calls')
    const aws = join(folder, 'aws')
    writeFileSync(
      aws,
      `#!/bin/sh\necho "$*" >> "${record}"\necho '{"Account":"999999999999","Arn":"x"}'\n`,
    )
    chmodSync(aws, 0o755)
    const run = spawnSync(
      process.execPath,
      [join(root, 'scripts/aws-sandbox.mjs'), ...args, '--yes'],
      {
        cwd: root,
        encoding: 'utf8',
        env: { PATH: folder, HOME: folder },
      },
    )
    const calls = existsSync(record) ? readFileSync(record, 'utf8').trim().split('\n') : []
    return { status: run.status, stderr: run.stderr, calls }
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

void test('AC-8 AC-23: with --yes and another account, the only call is sts get-caller-identity', () => {
  for (const args of COMMANDS) {
    const run = withStubAws(args)
    assert.equal(run.status, 1, args[0])
    assert.deepEqual(run.calls, ['sts get-caller-identity --output json'], args[0])
    assert.match(run.stderr, new RegExp(`account 999999999999, not --account ${ACCOUNT}`, 'u'))
  }
})

void test('AC-23: a bad input is refused before any plan, on a machine with no aws, docker or cosign', () => {
  const run = spawnSync(
    process.execPath,
    [join(root, 'scripts/aws-sandbox.mjs'), 'setup', '--account', '12'],
    {
      cwd: root,
      encoding: 'utf8',
      env: { PATH: '' },
    },
  )
  assert.equal(run.status, 1)
  assert.match(run.stderr, /--account "12" is refused/u)
  assert.equal(run.stdout, '')
})
