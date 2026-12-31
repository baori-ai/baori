// Spike S14 on the x86_64 runner: what the script asks and writes there, and the job that runs it. The record itself is
// the output of a real run and is never written by hand; until one is committed, no result for x86_64 is claimed.
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'

import { parse } from 'yaml'

import type { Workflow } from './ci/checks.js'

const root = join(import.meta.dirname, '..')
const script = join(root, 'scripts/spike-s14/run.mjs')
const s14 = (await import(pathToFileURL(script).href)) as {
  recordOf: (onItself: boolean, cpu: string) => string
  runOf: (env: Record<string, string>) => string | undefined
  versionCommand: (onItself: boolean, name: string) => [string, string[]]
  recorded: (found: object, env: Record<string, string>, ranFrom: string) => Record<string, string>
  verdict: (engine: { runtime: string }, ran: { passed: boolean; landed?: string }) => string
}
const RECORDS = join(root, 'docker/runtime/spike-s14')

void test('AC-147: on the runner the runsc version is read on that machine, and on the laptop in the OrbStack machine', () => {
  assert.deepEqual(s14.versionCommand(true, 'runner'), ['runsc', ['--version']])
  assert.deepEqual(s14.versionCommand(false, 'baori-s14'), [
    'ssh',
    ['baori-s14@orb', 'runsc', '--version'],
  ])
})

void test('AC-147: the x86_64 record has a file of its own and names its run, and the arm64 record stays', () => {
  assert.equal(s14.recordOf(true, 'x64'), join(RECORDS, 'result-x86_64.json'))
  assert.equal(s14.recordOf(false, 'arm64'), join(RECORDS, 'result.json'))
  const env = {
    GITHUB_SERVER_URL: 'https://github.com',
    GITHUB_REPOSITORY: 'baori-ai/baori',
    GITHUB_RUN_ID: '42',
    GITHUB_RUN_ATTEMPT: '2',
  }
  assert.equal(s14.runOf(env), 'https://github.com/baori-ai/baori/actions/runs/42/attempts/2')
  assert.equal(s14.runOf({}), undefined)
  const made = s14.recorded({ result: 'pass' }, env, 'linux 6.14 x64')
  assert.deepEqual(
    [made.run, made.ran_from, made.result],
    [s14.runOf(env), 'linux 6.14 x64', 'pass'],
  )
  const laptop = JSON.parse(readFileSync(join(RECORDS, 'result.json'), 'utf8')) as object
  assert.deepEqual(
    Object.entries(laptop).filter(([key]) => ['arch', 'result', 'machine'].includes(key)),
    [
      ['result', 'pass'],
      ['arch', 'aarch64'],
      ['machine', 'baori-s14'],
    ],
  )
})

void test('AC-147: a run that did not land on gVisor never passes', () => {
  const runsc = { runtime: 'runsc' }
  assert.equal(s14.verdict(runsc, { passed: true, landed: 'runsc' }), 'pass')
  assert.equal(s14.verdict(runsc, { passed: false, landed: 'runsc' }), 'fail')
  assert.equal(s14.verdict(runsc, { passed: true, landed: 'runc' }), 'fail-closed')
  assert.equal(s14.verdict({ runtime: 'missing' }, { passed: false }), 'fail-closed')
})

void test('AC-147: the builder-sandbox job runs S14 itself after its proofs and hands on the record it made', () => {
  const { jobs } = parse(
    readFileSync(join(root, '.github/workflows/checks.yml'), 'utf8'),
  ) as Workflow
  const steps = jobs['builder-sandbox']?.steps ?? []
  const at = (word: RegExp): number => steps.findIndex((step) => word.test(String(step.run)))
  const spike = at(/^node scripts\/spike-s14\.mjs --here$/u)
  assert.ok(spike > at(/--only builder-sandbox --all/u) && at(/runsc install/u) > 0)
  const kept = steps[spike + 1]
  assert.match(String(kept?.uses), /^actions\/upload-artifact@[0-9a-f]{40}$/u)
  assert.equal(kept?.with?.path, 'docker/runtime/spike-s14/result-x86_64.json')
  assert.match(steps[spike + 2]?.run ?? '', /gh run cancel/u)
})

void test('AC-147: a committed x86_64 record is a runner own output, and without one the progress page says it is owed', () => {
  const file = join(RECORDS, 'result-x86_64.json')
  if (!existsSync(file)) {
    const row = /^\| S14 .*$/mu.exec(readFileSync(join(root, 'docs/progress.md'), 'utf8'))?.[0]
    assert.match(row ?? '', /not run on x86_64/u)
    return
  }
  const record = JSON.parse(readFileSync(file, 'utf8')) as Record<string, string>
  assert.equal(record.arch, 'x86_64')
  assert.match(record.runtime_version ?? '', /^runsc version /u)
  assert.match(record.run ?? '', /^https:\/\/github\.com\/baori-ai\/baori\/actions\/runs\/\d+/u)
  assert.match(record.ran_from ?? '', /^linux .* x64$/u)
})
