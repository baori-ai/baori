// How the public install is proven before it is published: the pack and clean-machine jobs of the pull request and of the
// release tag, the after-release workflow, and who may ask GitHub for an identity.
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { parse } from 'yaml'

import { areasOf, checkNamed, ci, type Job, type Workflow } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const FOLDER = '.github/workflows'

interface Release extends Workflow {
  readonly concurrency?: { readonly group: string; readonly 'cancel-in-progress': boolean }
}

const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const workflow = (file: string): Release => parse(read(join(FOLDER, file))) as Release
const release = workflow('npm-release.yml')

const jobIn = (flow: Workflow, name: string): Job => {
  const job = flow.jobs[name]
  assert.ok(job !== undefined, `there is no ${name} job`)
  return job
}
const commands = (job: Job): string => job.steps.map((step) => step.run ?? '').join('\n')
const uses = (job: Job, action: string) =>
  job.steps.find((step) => step.uses?.startsWith(`actions/${action}@`) === true)?.with

const PROOFS = ['clean-machine', 'clean-machine-macos']

void test('AC-23: one concurrency group queues a second release and never cancels one', () => {
  assert.deepEqual(release.concurrency, { group: 'npm-release', 'cancel-in-progress': false })
})

void test('AC-24: publish builds and installs nothing of the repository, and waits for every proof', () => {
  const publish = jobIn(release, 'publish')
  assert.doesNotMatch(
    commands(publish),
    /npm ci|npm run|go build|npx|npm install(?! --global npm@)/,
  )
  for (const need of ['pack', 'verify', ...PROOFS])
    assert.ok(publish.needs?.includes(need) === true, need)
  assert.equal(publish.steps[0]?.with?.['fetch-depth'], 0, 'the check for main needs the history')
  assert.deepEqual(jobIn(release, 'pack').permissions, { contents: 'read' })
})

void test('AC-26: the jobs that build and pack a release restore no cache', () => {
  for (const flow of [ci(), release]) {
    assert.equal(uses(jobIn(flow, 'runtime-binaries'), 'setup-go')?.cache, false)
    for (const name of ['runtime-binaries', 'pack']) {
      const job = jobIn(flow, name)
      assert.equal(uses(job, 'setup-node')?.cache, undefined, name)
      assert.equal(uses(job, 'cache'), undefined, name)
    }
  }
})

void test('AC-27: CI builds one platform twice in different folders with empty caches and compares', () => {
  assert.match(
    commands(jobIn(ci(), 'same-bytes')),
    /node scripts\/runtime-binaries\.mjs --twice --only linux-x64/,
  )
})

void test('AC-71: the pull request packs once and hands the very tarballs to both clean-machine jobs, which the gate needs', () => {
  const pack = jobIn(ci(), 'pack')
  assert.match(commands(pack), /checks\.mjs --only pack --all/)
  assert.match(checkNamed('pack').run, /npm-release\.mjs --pack --binaries dist\/runtime-binaries/)
  const built = jobIn(ci(), 'runtime-binaries')
  assert.match(commands(built), /checks\.mjs --only runtime-binaries --all/)
  assert.ok(pack.needs?.includes('runtime-binaries') === true)
  const given = uses(pack, 'upload-artifact')
  assert.equal(given?.path, 'dist/npm-release', 'only tarballs keep mode 755 in an artifact')
  for (const name of PROOFS) {
    const job = jobIn(ci(), name)
    assert.match(commands(job), new RegExp(`checks\\.mjs --only ${name} --all`))
    assert.doesNotMatch(commands(job), /runtime-binaries|--pack/)
    assert.equal(uses(job, 'download-artifact')?.name, given.name)
    assert.ok(job.needs?.includes('pack') === true)
    assert.match(
      checkNamed(name).run,
      /scripts\/clean-machine\/(container|host)\.mjs --tarballs dist\/npm-release$/,
    )
  }
  for (const name of ['pack', ...PROOFS])
    assert.ok(jobIn(ci(), 'gate').needs?.includes(name) === true, name)
})

void test('AC-71 AC-76: every job this change adds stops after eight minutes and may only read', () => {
  const added = ['runtime-binaries', 'pack', ...PROOFS]
  const jobs = [
    ...added.map((name) => jobIn(release, name)),
    ...[...added, 'same-bytes'].map((name) => jobIn(ci(), name)),
    ...Object.values(workflow('after-release.yml').jobs),
  ]
  for (const job of jobs) {
    assert.equal(job['timeout-minutes'], 8)
    assert.deepEqual(job.permissions, { contents: 'read' })
  }
})

void test('AC-72: a change to a package, the runtime, an example or the release scripts asks for the clean machine', async () => {
  for (const file of [
    'packages/baori/src/index.ts',
    'runtime/cmd/guard/main.go',
    'examples/support-triage/agents/package.json',
    'scripts/npm-release/stage.mjs',
    'scripts/runtime-binaries.mjs',
    'scripts/clean-machine/walk.mjs',
    'scripts/after-release.mjs',
    'scripts/contract-pack/tag.mjs',
    'scripts/deploy-pin/check.mjs',
    'scripts/docker-extra-ca.mjs',
  ])
    assert.ok(areasOf([file]).has('release'), file)
  for (const name of ['pack', ...PROOFS]) assert.equal(checkNamed(name).area, 'release')
  const { blocking } = (await import(
    new URL('../scripts/checks-gate.mjs', import.meta.url).href
  )) as { blocking: (needs: Record<string, { result: string }>) => string[] }
  const green = {
    scope: { result: 'success' },
    static: { result: 'success' },
    fast: { result: 'success' },
  }
  for (const name of PROOFS)
    assert.deepEqual(blocking({ ...green, [name]: { result: 'failure' } }), [`${name}: failure`])
})

/** A script with every file of the repository it imports, near or far. */
const withImports = (file: string, seen = new Set<string>()): Set<string> => {
  if (seen.has(file)) return seen
  seen.add(file)
  for (const [, , near] of read(file).matchAll(/(from |import\()'(\.[^']+)'/g))
    withImports(join(file, '..', near ?? ''), seen)
  return seen
}

void test('AC-72: every file the release and clean-machine scripts import asks for the clean machine too', () => {
  const entries = [
    'scripts/npm-release.mjs',
    'scripts/runtime-binaries.mjs',
    'scripts/after-release.mjs',
    'scripts/clean-machine.mjs',
    'scripts/clean-machine/container.mjs',
    'scripts/clean-machine/host.mjs',
    'scripts/clean-machine/start.mjs',
  ]
  const files = [...new Set(entries.flatMap((file) => [...withImports(file)]))]
  assert.ok(files.includes('scripts/deploy-pin/check.mjs') && files.length > 25, files.join())
  assert.deepEqual(
    files.filter((file) => !areasOf([file]).has('release')),
    [],
  )
})

void test('AC-73 AC-74 AC-75: each platform is started: macOS from a Linux build, arm64 Linux on its own runner, Intel under Rosetta', () => {
  for (const flow of [ci(), release]) {
    assert.equal(jobIn(flow, 'runtime-binaries')['runs-on'], 'ubuntu-latest')
    const mac = jobIn(flow, 'clean-machine-macos')
    assert.match(mac['runs-on'], /^macos-\d+$/)
    assert.match(commands(mac), /clean-machine\/start\.mjs --platform darwin-x64/)
    assert.deepEqual(jobIn(flow, 'clean-machine').strategy?.matrix?.os, [
      'ubuntu-latest',
      'ubuntu-24.04-arm',
    ])
  }
  const walk = read('scripts/clean-machine/walk.mjs')
  assert.match(walk, /digest === list\.platforms\[here\]\[program\]/)
  assert.match(walk, /codesign --verify/)
})

void test('AC-76: a release tag walks the exact tarballs it will publish, and a failure stops the publish', () => {
  const given = uses(jobIn(release, 'pack'), 'upload-artifact')
  for (const name of [...PROOFS, 'publish'])
    assert.equal(uses(jobIn(release, name), 'download-artifact')?.name, given?.name, name)
  assert.doesNotMatch(jobIn(release, 'publish').if ?? '', /always|failure|cancelled/)
  for (const name of PROOFS) assert.equal(jobIn(release, name).needs, 'pack')
})

void test('AC-8 AC-10 AC-31 AC-36 AC-61 AC-63: the check plays each of these on the real tarballs, with the network cut between its halves', () => {
  const install = read('scripts/clean-machine/install.mjs')
  const all = install.slice(install.indexOf('export const installAll'))
  for (const part of [
    /machine\.pass\('npm create baori --yes'\)/,
    /examples\.length === 4/,
    /for \(const name of examples\)\s+await create\(/,
    /madeConnector\(/,
    /interrupted\(/,
    /withoutOptional\(/,
    /otherLockfile\(/,
    /for \(const app of repaired\) await works\(/,
  ])
    assert.match(all, part)
  const container = read('scripts/clean-machine/container.mjs')
  const at = ["check('install'", "'network', 'disconnect'", "check('walk'"].map((part) =>
    container.indexOf(part),
  )
  assert.ok(
    at.every((one, index) => one > (at[index - 1] ?? 0)),
    at.join(),
  )
  assert.match(container, /'mirror\.gcr\.io\/library\/node:26[\w.-]*@sha256:[0-9a-f]{64}'/)
  assert.match(container, /'--no-tools', 'go,git'/)
  assert.match(container, /'--offline'/)
})

// @obligation AC-38
void test('AC-38: the clean-machine check fails when npm says that a package does not support this Node', async () => {
  const module = '../scripts/clean-machine/machine.mjs'
  const { machineAt } = (await import(module)) as {
    machineAt: (at: { work: string }) => { pass: (command: string) => Promise<string> }
  }
  const work = mkdtempSync(join(tmpdir(), 'baori-engines-'))
  try {
    const machine = machineAt({ work })
    const warning = 'npm warn EBADENGINE Unsupported engine { package: @sigstore/core }'
    await assert.rejects(
      machine.pass(`echo '${warning}' >&2`),
      /^Error: echo .* installed a package that does not support this Node:\n.*@sigstore\/core/,
    )
    assert.equal(await machine.pass("echo 'added 3 packages'"), 'added 3 packages\n')
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
  assert.match(read('scripts/clean-machine/install.mjs'), /machine\.pass\(next\.install, /)
})

void test('AC-77: the after-release check follows a good release or a person, only reads, and says its two failures apart', () => {
  const flow = workflow('after-release.yml')
  assert.deepEqual(flow.on.workflow_run, { workflows: ['npm-release'], types: ['completed'] })
  assert.ok('workflow_dispatch' in flow.on)
  assert.deepEqual(flow.permissions, { contents: 'read' })
  for (const job of Object.values(flow.jobs)) {
    assert.deepEqual(job.permissions, { contents: 'read' })
    assert.equal(
      job.if,
      "github.repository == 'baori-ai/baori' && (github.event_name == 'workflow_dispatch' || (github.event.workflow_run.conclusion == 'success' && github.event.workflow_run.event == 'push' && github.event.workflow_run.head_repository.full_name == github.repository))",
    )
    assert.doesNotMatch(commands(job), /\$\{\{/, 'a tag name must reach the shell through env')
  }
})

void test('AC-123: a workflow that follows another run follows only a push to this repository, so no pull request starts it', () => {
  const following = readdirSync(join(root, FOLDER)).filter(
    (file) => 'workflow_run' in Object(workflow(file).on),
  )
  assert.deepEqual(following.sort(), [
    'after-release.yml',
    'plugin-after-release.yml',
    'release-notes.yml',
  ])
  for (const file of following)
    for (const [name, job] of Object.entries(workflow(file).jobs)) {
      const asks = job.if ?? ''
      assert.ok(asks.includes("workflow_run.event == 'push' &&"), `${file} ${name}`)
      assert.ok(
        asks.includes('workflow_run.head_repository.full_name == github.repository'),
        `${file} ${name}`,
      )
    }
})

type Permissions = string | Readonly<Record<string, string>> | undefined

const mayAsk = (permissions: Permissions): boolean =>
  permissions === 'write-all' ||
  (typeof permissions === 'object' && permissions['id-token'] === 'write')

/** Every workflow, and every job of its own, that may ask GitHub for an identity. */
const holders = (flows: Readonly<Record<string, Workflow>>): string[] =>
  Object.entries(flows).flatMap(([file, flow]) => [
    ...(mayAsk(flow.permissions) ? [file] : []),
    ...Object.entries(flow.jobs)
      .filter(([, job]) => mayAsk(job.permissions))
      .map(([name]) => `${file} ${name}`),
  ])

void test('AC-107: only the npm publish job and the AWS nightly may ask for an identity, and another holder is named', () => {
  const flows = Object.fromEntries(
    readdirSync(join(root, FOLDER))
      .filter((file) => /\.ya?ml$/.test(file))
      .map((file) => [file, workflow(file)]),
  )
  assert.deepEqual(holders(flows).sort(), ['aws-sandbox-nightly.yml', 'npm-release.yml publish'])
  const open = parse(
    'permissions: write-all\njobs:\n  a: { permissions: { id-token: write } }',
  ) as Workflow
  assert.deepEqual(holders({ 'x.yml': open }), ['x.yml', 'x.yml a'])
})
