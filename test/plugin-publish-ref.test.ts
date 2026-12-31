// @obligation AC-123
// Which ref the plugins are published from: the tag of a release, never a branch and never a name somebody typed.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, join } from 'node:path'
import { after, test } from 'node:test'

import { parse } from 'yaml'

import type { Job, Step, Workflow } from './ci/checks.js'

const root = join(import.meta.dirname, '..')
const scratch = mkdtempSync(join(tmpdir(), 'plugin-publish-ref-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

type Flow = Workflow & { readonly env?: Readonly<Record<string, string>> }
const [publish, afterRelease] = ['plugin-publish.yml', 'plugin-after-release.yml'].map(
  (name) => parse(readFileSync(join(root, '.github/workflows', name), 'utf8')) as Flow,
) as [Flow, Flow]
const jobOf = (flow: Flow, name: string): Job => {
  const job = flow.jobs[name]
  assert.ok(job !== undefined, name)
  return job
}

/** Runs one step of a job as the runner does, and gives how it ended. */
const runStep = (step: Step | undefined, cwd: string, env: Readonly<Record<string, string>>) =>
  spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step?.run ?? 'exit 99'], {
    cwd,
    env: { ...process.env, ...env },
    encoding: 'utf8',
  })

void test('AC-123: it is started on a release tag alone, and no input names a version or a ref', () => {
  assert.deepEqual(Object.keys(publish.on), ['workflow_dispatch'])
  const byHand = publish.on.workflow_dispatch as { readonly inputs: Record<string, unknown> }
  assert.deepEqual(Object.keys(byHand.inputs), ['dry_run'])
  assert.equal(publish.env?.VERSION, '${{ github.ref_name }}')
  assert.equal(jobOf(publish, 'switches').if, "github.repository == 'baori-ai/baori'")
  for (const [name, job] of Object.entries(publish.jobs))
    if (name !== 'switches')
      assert.ok(
        [job.needs].flat().some((one) => one !== undefined),
        name,
      )
})

/** Runs the step that checks the tag in a clone of a repository, and gives what it hands to the later jobs. */
function checkedCommit(
  cwd: string,
  version: string,
  type = 'tag',
): { status: number | null; commit?: string } {
  const output = join(cwd, 'output')
  writeFileSync(output, '')
  const step = jobOf(publish, 'switches').steps.find(({ run = '' }) => run.includes('merge-base'))
  const ran = runStep(step, cwd, {
    VERSION: version,
    GITHUB_REF_TYPE: type,
    GITHUB_OUTPUT: output,
  })
  const commit = /^commit=(.*)$/mu.exec(readFileSync(output, 'utf8'))?.[1]
  return { status: ran.status, ...(commit === undefined ? {} : { commit }) }
}

void test('AC-123: a run is refused unless it stands on a release tag of main, and every later job unless it has that commit', () => {
  const at = mkdtempSync(join(scratch, 'tag-'))
  const git = (...args: string[]) => {
    const who = [
      '-c',
      'user.name=a',
      '-c',
      'user.email=a@example.com',
      '-c',
      'commit.gpgsign=false',
    ]
    const ran = spawnSync('git', [...who, ...args], { cwd: at, encoding: 'utf8' })
    assert.equal(ran.status, 0, ran.stderr)
    return ran.stdout.trim()
  }
  const commit = (text: string) => {
    git('commit', '--allow-empty', '--no-verify', '-q', '-m', text)
    return git('rev-parse', 'HEAD')
  }
  git('init', '-q', '-b', 'main')
  const released = commit('the release')
  git('-c', 'tag.gpgsign=false', 'tag', '-a', 'v0.1.2', '-m', 'v0.1.2')
  git('update-ref', 'refs/remotes/origin/main', released)
  git('checkout', '-q', '-b', 'side')
  const other = commit('not on main')
  git('branch', 'v0.1.2')
  git('-c', 'tag.gpgsign=false', 'tag', 'v0.1.3')
  const refused = (version: string, type?: string) => {
    assert.deepEqual(checkedCommit(at, version, type), { status: 1 }, `${type ?? 'tag'} ${version}`)
  }
  refused('v0.1.3')
  refused('v0.1.2')
  git('checkout', '-q', '--detach', released)
  assert.deepEqual(checkedCommit(at, 'v0.1.2'), { status: 0, commit: released })
  refused('v0.1.2', 'branch')
  refused('main', 'branch')
  refused('v9.9.9')
  refused('contract-v1.0.0')
  for (const [name, job] of Object.entries(publish.jobs)) {
    const uses = job.steps.map((step) => step.uses ?? '')
    const checkouts = job.steps.filter(
      (_, at) => uses[at]?.startsWith('actions/checkout@') === true,
    )
    assert.equal(checkouts.length, 1, name)
    for (const key of ['ref', 'repository'])
      assert.equal(checkouts[0]?.with?.[key], undefined, name)
    if (name === 'switches') continue
    assert.ok([job.needs].flat().includes('switches'), `${name} reads what switches gives`)
    assert.match(uses[0] ?? '', /^actions\/checkout@/u)
    const held = job.steps[1]
    assert.deepEqual(held?.env, { COMMIT: '${{ needs.switches.outputs.commit }}' }, name)
    assert.equal(runStep(held, at, { COMMIT: released }).status, 0, name)
    for (const wrong of [other, '']) assert.equal(runStep(held, at, { COMMIT: wrong }).status, 1)
  }
})

void test('AC-123: no step of the publish workflow writes a cache', () => {
  for (const [name, job] of Object.entries(publish.jobs))
    for (const { uses = '', with: given } of job.steps) {
      assert.doesNotMatch(uses, /^actions\/(?:cache|setup-go)/u, name)
      assert.equal(given?.cache, undefined, name)
      if (uses.startsWith('actions/setup-node@'))
        assert.equal(given?.['package-manager-cache'], false, name)
    }
})

void test('AC-123: after a finished npm release a job with no checkout starts it on the tag of that release', () => {
  assert.deepEqual(afterRelease.on, {
    workflow_run: { workflows: ['npm-release'], types: ['completed'] },
  })
  assert.deepEqual(afterRelease.permissions, { contents: 'read' })
  assert.deepEqual(Object.keys(afterRelease.jobs), ['start'])
  const start = jobOf(afterRelease, 'start')
  assert.equal(
    start.if,
    "github.repository == 'baori-ai/baori' && github.event.workflow_run.conclusion == 'success' && github.event.workflow_run.event == 'push' && github.event.workflow_run.head_repository.full_name == github.repository",
  )
  assert.deepEqual(start.permissions, { actions: 'write' })
  assert.equal(start.steps.length, 1)
  const [step] = start.steps
  assert.equal(step?.uses, undefined, 'nothing of the release is run in the context of main')
  assert.equal(step?.env?.TAG, '${{ github.event.workflow_run.head_branch }}')
  assert.doesNotMatch(step.run ?? '', /\$\{\{/u)
  const bin = mkdtempSync(join(scratch, 'gh-'))
  writeFileSync(join(bin, 'gh'), '#!/bin/sh\necho "$@"\n', { mode: 0o755 })
  const PATH = `${bin}${delimiter}${process.env.PATH ?? ''}`
  assert.equal(
    runStep(step, scratch, { PATH, TAG: 'v0.2.0' }).stdout,
    'workflow run plugin-publish.yml --ref v0.2.0 -f dry_run=false\n',
  )
  for (const TAG of ['main', 'contract-v1.0.0', 'v0.2.0 --repo x/y', '']) {
    const ran = runStep(step, scratch, { PATH, TAG })
    assert.equal(ran.status, 1, TAG)
    assert.doesNotMatch(ran.stdout, /workflow run/u)
  }
})

void test('AC-123: every command by hand in the documents and the messages starts it on the tag', () => {
  for (const file of ['docs/repository-setup.md', 'scripts/plugin-sync-check.mjs']) {
    const text = readFileSync(join(root, file), 'utf8')
    const commands = [...text.matchAll(/gh workflow run plugin-publish\.yml[^`\n]*/gu)].map(String)
    assert.ok(commands.length > 0, file)
    for (const command of commands) {
      assert.match(command, / --ref v/u, file)
      assert.doesNotMatch(command, /version=/u, file)
    }
  }
  const setup = readFileSync(join(root, 'docs/repository-setup.md'), 'utf8')
  assert.match(setup, /three environments[^\n]*tag[^\n]*`v\*`/u)
})
