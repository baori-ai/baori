// @obligation AC-123
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { parse } from 'yaml'

const root = join(import.meta.dirname, '..')
const scratch = mkdtempSync(join(tmpdir(), 'plugin-publish-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

interface Step {
  readonly name?: string
  readonly uses?: string
  readonly run?: string
  readonly env?: Record<string, string>
}
interface Job {
  readonly if?: string
  readonly needs?: string | string[]
  readonly environment?: string
  readonly permissions?: Record<string, string>
  readonly steps: readonly Step[]
  readonly 'timeout-minutes': number
}
interface Flow {
  readonly on: { workflow_run?: unknown }
  readonly permissions: Record<string, string>
  readonly jobs: Readonly<Record<string, Job>>
}
const flowOf = (name: string): Flow =>
  parse(readFileSync(join(root, '.github/workflows', name), 'utf8')) as Flow
const publish = flowOf('plugin-publish.yml')
const nightly = flowOf('plugin-sync-check.yml')
const jobOf = (flow: Flow, name: string): Job => {
  const job = flow.jobs[name]
  assert.ok(job !== undefined, name)
  return job
}

/** What the switches step gives the jobs, for the variables given. */
function switches(env: Readonly<Record<string, string>>): Record<string, string> {
  const output = join(mkdtempSync(join(scratch, 'out-')), 'output')
  writeFileSync(output, '')
  const ran = spawnSync('node', [join(root, 'scripts/publish-switches.mjs')], {
    env: { PATH: process.env.PATH, GITHUB_OUTPUT: output, ...env },
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  const lines = readFileSync(output, 'utf8').trim().split('\n')
  return Object.fromEntries(lines.map((line) => line.split('=') as [string, string]))
}

/** The jobs that write somewhere, each with its switch, its secret and its environment. */
const writers = {
  push: ['plugin', 'BAORI_PLUGIN_PUBLISH', 'BAORI_PLUGIN_TOKEN', 'plugin-release'],
  homebrew: ['homebrew', 'BAORI_HOMEBREW_PUBLISH', 'BAORI_HOMEBREW_TOKEN', 'homebrew-release'],
  marketplace: [
    'marketplace',
    'BAORI_MARKETPLACE_PUBLISH',
    'BAORI_MARKETPLACE_TOKEN',
    'marketplace-release',
  ],
} as const

void test('AC-123: a switch that is unset, or anything but exactly on, leaves its job skipped', () => {
  for (const [job, [output, variable]] of Object.entries(writers)) {
    assert.equal(switches({})[output], 'false')
    for (const value of ['', 'ON', 'On', 'true', ' on', 'on '])
      assert.equal(switches({ [variable]: value })[output], 'false', `${variable}=${value}`)
    const on = switches({ [variable]: 'on' })
    assert.deepEqual(
      Object.entries(on).filter(([, is]) => is === 'true'),
      [[output, 'true']],
      'one switch turns on one job',
    )
    assert.equal(
      jobOf(publish, job).if,
      `inputs.dry_run != true && needs.switches.outputs.${output} == 'true'`,
      'a job whose if is false is skipped, which is green',
    )
  }
  assert.equal(jobOf(nightly, 'check').if, "needs.switches.outputs.plugin == 'true'")
})

/** Runs a script of the workflow with no token at all in its environment. */
const script = (name: string, ...args: string[]) =>
  spawnSync('node', [join(root, 'scripts', name), ...args], {
    env: { PATH: process.env.PATH, HOME: scratch },
    encoding: 'utf8',
  })

void test('AC-123: a job that is on with no token is red and names its secret and nothing else', () => {
  const plugin = ['--host', 'codex', '--tree', scratch, '--version', 'v0.1.2']
  const release = ['--version', 'v0.1.2']
  const commands = [
    ['BAORI_PLUGIN_TOKEN', script('plugin-push.mjs', ...plugin)],
    ['BAORI_HOMEBREW_TOKEN', script('homebrew-formula.mjs', ...release)],
    ['BAORI_MARKETPLACE_TOKEN', script('marketplace-entry.mjs', ...release)],
  ] as const
  for (const [secret, ran] of commands) {
    assert.equal(ran.status, 1)
    assert.equal(
      ran.stderr,
      `::error::${secret} is not set. Add it as a secret of this job's environment, then run the job again.\n`,
    )
  }
})

void test('AC-123: the marketplace entry moves only after both plugins hold the release', () => {
  assert.deepEqual(jobOf(publish, 'marketplace').needs, ['switches', 'push'])
})

void test('AC-123: only a job that writes holds a secret, in its protected environment', () => {
  for (const [name, job] of [...Object.entries(publish.jobs), ...Object.entries(nightly.jobs)]) {
    const secrets = [...JSON.stringify(job).matchAll(/secrets\.(\w+)/gu)].map((one) => one[1])
    const writer = Object.entries(writers).find(([one]) => one === name)?.[1]
    assert.deepEqual([...new Set(secrets)], writer === undefined ? [] : [writer[2]], name)
    assert.equal(job.environment, writer?.[3], name)
    assert.equal(job.permissions, undefined, `${name} reads contents and nothing more`)
    assert.ok(job['timeout-minutes'] <= 15)
    for (const { uses } of job.steps)
      if (uses !== undefined) assert.match(uses, /^[\w./-]+@[0-9a-f]{40}$/u)
    const said = job.steps.map((step) => step.run ?? '').join('\n')
    assert.doesNotMatch(said, /\$\{\{|--force|git push/u, `${name}: values reach a script by env`)
  }
  assert.deepEqual(
    [publish.permissions, nightly.permissions],
    [{ contents: 'read' }, { contents: 'read' }],
  )
})

void test('AC-123: it runs after a finished npm release of main alone, or by hand', () => {
  assert.deepEqual(publish.on.workflow_run, { workflows: ['npm-release'], types: ['completed'] })
  const first = jobOf(publish, 'switches')
  assert.match(first.if ?? '', /workflow_run\.conclusion == 'success'/u)
  assert.match(first.if ?? '', /^github\.repository == 'baori-ai\/baori'/u)
  const said = first.steps.map((step) => step.run ?? '').join('\n')
  assert.match(said, /git merge-base --is-ancestor "refs\/tags\/\$VERSION" origin\/main/u)
  for (const [name, job] of Object.entries(publish.jobs))
    if (name !== 'switches')
      assert.ok(
        [job.needs].flat().some((one) => one !== undefined),
        name,
      )
})

void test('AC-123: the dry run asks for no secret and prints none', () => {
  const dry = jobOf(publish, 'dry-run')
  const commands = dry.steps.flatMap((step) => (step.run ?? '').split('\n'))
  const pushes = commands.filter((line) => line.includes('scripts/') && line.trim() !== '')
  assert.equal(pushes.length, 4)
  for (const line of pushes) assert.match(line, /--dry-run$/u)
  const given = 'fake-token-that-must-not-show'
  const at = join(root, 'scripts/publish/git.mjs')
  const program = `const m = await import(${JSON.stringify(at)}); console.log(String(m.tokenOf('BAORI_PLUGIN_TOKEN', { dryRun: true })))`
  const ran = spawnSync('node', ['--input-type=module', '-e', program], {
    env: { PATH: process.env.PATH, BAORI_PLUGIN_TOKEN: given },
    encoding: 'utf8',
  })
  assert.equal(ran.stdout, 'undefined\n', 'a token that is there is not even read')
})

void test('AC-123: one data file names the repositories, and the design names the same ones', () => {
  const named = JSON.parse(readFileSync(join(root, 'plugins/repositories.json'), 'utf8')) as Record<
    string,
    string
  >
  assert.deepEqual(named, {
    'claude-code': 'baori-ai/baori-claude-plugin',
    codex: 'baori-ai/baori-openai-plugin',
    homebrew: 'Eliyce/homebrew-tap',
    marketplace: 'Eliyce/plugins',
  })
  const design = readFileSync(join(root, 'docs/design/ai-first.md'), 'utf8')
  const row = design.split('\n').find((line) => line.includes('**The names of the repositories'))
  assert.ok(row !== undefined)
  for (const repository of Object.values(named)) assert.ok(row.includes(repository), repository)
  const scripts = readdirSync(join(root, 'scripts/publish')).map((name) => `publish/${name}`)
  for (const name of [
    ...scripts,
    'plugin-push.mjs',
    'homebrew-formula.mjs',
    'marketplace-entry.mjs',
  ])
    for (const repository of Object.values(named))
      assert.ok(!readFileSync(join(root, 'scripts', name), 'utf8').includes(repository), name)
})
