import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { parse } from 'yaml'

const root = fileURLToPath(new URL('..', import.meta.url))
const NPM_RELEASE = '.github/workflows/npm-release.yml'
const CONTRACT_PACK = '.github/workflows/contract-pack.yml'
const SIGNING_S6 = '.github/workflows/signing-s6.yml'
const CI = '.github/workflows/checks.yml'
const NIGHTLY = '.github/workflows/crypto-nightly.yml'
const MAIN_REPOSITORY = "github.repository == 'baori-ai/baori'"

interface Step {
  readonly name?: string
  readonly uses?: string
  readonly run?: string
  readonly if?: string
  readonly env?: Record<string, string>
}

interface Job {
  readonly steps: Step[]
  readonly needs?: string | string[]
  readonly if?: string
  readonly environment?: string
  readonly permissions?: Record<string, string>
  readonly 'timeout-minutes'?: number
  readonly 'runs-on'?: string
  readonly strategy?: {
    matrix?: { include?: { os: string; platform: string }[]; shard?: string[] }
  }
}

interface Workflow {
  readonly on: Record<string, { tags?: string[]; branches?: string[] } | null>
  readonly permissions: Record<string, string>
  readonly jobs: Record<string, Job>
}

const workflow = (file: string): Workflow =>
  parse(readFileSync(join(root, file), 'utf8')) as Workflow

const jobOf = (flow: Workflow, name: string): Job => {
  const job = flow.jobs[name]
  assert.ok(job !== undefined, `the ${name} job is missing`)
  return job
}

const runs = (job: Job): string[] =>
  job.steps.flatMap((step) => (step.run === undefined ? [] : [step.run]))

const repositoryFiles = (): string[] =>
  execFileSync('git', ['ls-files', '-co', '--exclude-standard', '-z'], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
    .split('\0')
    .filter((file) => file !== '')

const TOKEN_NAMES = new RegExp(['NPM', '_TOKEN|NODE', '_AUTH', '_TOKEN'].join(''))

// Files that name a token only to refuse it: the rule script and its fixtures, and tests that check its absence.
const refusesTheToken = (file: string): boolean =>
  file.startsWith('.paqad/scripts/rules/') || /^test\/[^/]+\.test\.ts$/.test(file)

// @obligation AC-38
void test('AC-38: the S6 hook is wired', () => {
  const s6 = workflow(SIGNING_S6)
  assert.deepEqual(Object.keys(s6.on), ['workflow_dispatch'])
  const names = Object.keys(s6.jobs)
  assert.equal(names.length, 1)
  const job = jobOf(s6, names[0] ?? '')
  const oses = (job.strategy?.matrix?.include ?? []).map((one) => one.os).sort()
  assert.deepEqual(oses, ['macos-latest', 'ubuntu-latest', 'windows-latest'])
  assert.ok(
    runs(job).some((command) => command.startsWith('node scripts/s6-signature.mjs verify')),
    'the S6 job does not call scripts/s6-signature.mjs verify',
  )
  const script = readFileSync(join(root, 'scripts/s6-signature.mjs'), 'utf8')
  assert.match(script, /verifyInTypeScript\(paths\)/)
  assert.match(script, /verifyInGo\(paths\)/)
  assert.match(script, /signing\.verifyEnvelope\(/)
  assert.match(script, /execFileSync\('go', \['test'/)
})

// @obligation AC-61
void test('AC-61: the npm release is locked down', () => {
  const release = workflow(NPM_RELEASE)
  assert.deepEqual(Object.keys(release.on), ['push'])
  assert.deepEqual(release.on.push, { tags: ['v*'] })
  assert.deepEqual(release.permissions, { contents: 'read' })
  for (const [name, job] of Object.entries(release.jobs)) {
    assert.equal(job.if, MAIN_REPOSITORY, `${name} runs outside the main repository`)
    const holdsIdToken = job.permissions?.['id-token'] === 'write'
    assert.equal(holdsIdToken, name === 'publish', `${name} id-token`)
  }
  const publish = jobOf(release, 'publish')
  assert.equal(publish.environment, 'npm-publish')
  assert.deepEqual(publish.needs, ['verify', 'pack', 'clean-machine', 'clean-machine-macos'])
  const npm = runs(publish).find((command) => command.startsWith('npm install --global npm@'))
  const wanted = /^npm install --global npm@(\d+)\.(\d+)\.(\d+)$/.exec(npm ?? '')
  assert.ok(
    wanted !== null,
    `the publish job installs ${npm ?? 'no npm'}: pin an exact npm version, 11.5.1 or later, such as npm@11.21.3`,
  )
  const [major, minor, patch] = wanted.slice(1).map(Number) as [number, number, number]
  assert.ok(
    major > 11 || (major === 11 && (minor > 5 || (minor === 5 && patch >= 1))),
    `npm ${wanted[0]} is older than 11.5.1`,
  )
  const named = repositoryFiles().filter(
    (file) =>
      !refusesTheToken(file) &&
      !file.includes('node_modules/') &&
      (() => {
        try {
          return TOKEN_NAMES.test(readFileSync(join(root, file), 'utf8'))
        } catch {
          return false
        }
      })(),
  )
  assert.deepEqual(named, [], 'an npm token name appears in the repository')
})

// @obligation AC-62
void test('AC-62: release workflows pin actions and time out', () => {
  for (const file of [NPM_RELEASE, CONTRACT_PACK, SIGNING_S6]) {
    for (const [name, job] of Object.entries(workflow(file).jobs)) {
      assert.ok(
        typeof job['timeout-minutes'] === 'number' && job['timeout-minutes'] > 0,
        `${file} ${name} has no timeout-minutes`,
      )
      const unpinned = job.steps
        .flatMap((step) => (step.uses === undefined ? [] : [step.uses]))
        .filter((uses) => !uses.startsWith('./') && !/^[\w.-]+\/[\w./-]+@[0-9a-f]{40}$/.test(uses))
      assert.deepEqual(unpinned, [], `${file} ${name} uses an action not pinned by full commit SHA`)
    }
  }
})

// @obligation AC-63
void test('AC-63: two release workflows, one build', () => {
  assert.deepEqual(workflow(NPM_RELEASE).on, { push: { tags: ['v*'] } })
  assert.deepEqual(workflow(CONTRACT_PACK).on, {
    push: { tags: ['contract-v1.0.0-rc.*', 'contract-v*.*.*'] },
  })
  const commands = runs(jobOf(workflow(NPM_RELEASE), 'publish'))
  assert.deepEqual(commands, [
    'npm install --global npm@11.21.3',
    'node scripts/npm-release.mjs --verified --tag "$GITHUB_REF_NAME" --tarballs dist/npm-release',
  ])
  assert.deepEqual(jobOf(workflow(NPM_RELEASE), 'publish').steps.at(-1)?.env, {
    BAORI_RELEASE_RECORD: '${{ needs.pack.outputs.record }}',
  })
})

// @obligation AC-131
void test('AC-63: the release gate runs as parallel slices of about ten minutes, and verify waits for every one', () => {
  const release = workflow(NPM_RELEASE)
  const slices = ['workspaces', 'framework', 'view', 'tooling', 'go']
  assert.deepEqual(jobOf(release, 'verify').needs, slices)
  const after = [
    'verify',
    'runtime-binaries',
    'pack',
    'clean-machine',
    'clean-machine-macos',
    'publish',
  ]
  assert.deepEqual(Object.keys(release.jobs).sort(), [...slices, ...after].sort())
  for (const name of slices) {
    const limit = jobOf(release, name)['timeout-minutes'] ?? Infinity
    assert.ok(limit <= 20, `the ${name} slice may run ${String(limit)} minutes, over 20`)
  }
  const shards = (name: string): string[] | undefined =>
    jobOf(release, name).strategy?.matrix?.shard
  assert.equal(shards('framework')?.length, 4)
  assert.equal(shards('tooling')?.length, 8)
  assert.equal(shards('go')?.length, 2)
  assert.equal(jobOf(workflow(CI), 'tooling').strategy?.matrix?.shard?.length, 12)
})

// @obligation AC-57
void test('AC-57: the crypto nightly runs the swap drill and the end-date check on a schedule, in a file of its own', () => {
  const nightly = workflow(NIGHTLY)
  assert.deepEqual(Object.keys(nightly.on).sort(), ['schedule', 'workflow_dispatch'])
  assert.deepEqual(nightly.on.schedule, [{ cron: '23 3 * * *' }])
  assert.deepEqual(Object.keys(workflow(CI).on).sort(), ['pull_request', 'push'])
  assert.deepEqual(nightly.permissions, { contents: 'read' })
  assert.deepEqual(runs(jobOf(nightly, 'swap-drill')).slice(-1), [
    'node scripts/crypto-swap-drill.mjs',
  ])
  assert.deepEqual(runs(jobOf(nightly, 'end-dates')).slice(-1), [
    'npm run check:crypto-end-dates -w @baori/contract',
  ])
  for (const [name, job] of Object.entries(nightly.jobs)) {
    assert.ok(typeof job['timeout-minutes'] === 'number', `${name} has no timeout-minutes`)
    const unpinned = job.steps
      .flatMap((step) => (step.uses === undefined ? [] : [step.uses]))
      .filter((uses) => !/^[\w.-]+\/[\w./-]+@[0-9a-f]{40}$/.test(uses))
    assert.deepEqual(unpinned, [], `${name} uses an action not pinned by full commit SHA`)
  }
})

interface DryRun {
  dryRun: (options: { root: string }) => { packed: string[] }
}

// @obligation AC-64
void test('AC-64: packaging is dry-run on every build, for every public package and the held ones too, at one version', async () => {
  const ci = workflow(CI)
  assert.deepEqual(Object.keys(ci.on).sort(), ['pull_request', 'push'])
  assert.deepEqual(
    ci.on.push,
    { branches: ['main'] },
    'the CI build runs on every pull request and every push to main, not only tags',
  )
  const commands = runs(jobOf(ci, 'fast'))
  assert.equal(
    jobOf(ci, 'fast').if,
    "needs.scope.outputs.reuse != 'true'",
    'the dry run is skipped for a change other than a main push reusing a passed tree',
  )
  const dry = commands.indexOf('node scripts/npm-release.mjs --dry-run')
  assert.ok(dry > commands.indexOf('npm run build'), 'the dry run does not follow the build')
  for (const file of ['scripts/npm-release.mjs', 'scripts/npm-release/publish.mjs']) {
    assert.doesNotMatch(
      readFileSync(join(root, file), 'utf8'),
      /'publish', '--dry-run'/,
      `${file} asks the registry in the dry run, which refuses a version already on npm`,
    )
  }
  const { dryRun } = (await import(
    pathToFileURL(join(root, 'scripts/npm-release.mjs')).href
  )) as DryRun
  const { packed } = dryRun({ root })
  const { readPackages } = (await import(
    pathToFileURL(join(root, 'scripts/npm-release/order.mjs')).href
  )) as {
    readPackages: (at: string) => {
      dir: string
      manifest: { name: string; private?: boolean }
    }[]
  }
  const { version } = JSON.parse(
    readFileSync(join(root, 'packages/baori/package.json'), 'utf8'),
  ) as { version: string }
  const wanted = readPackages(root)
    .filter((one) => one.manifest.private !== true)
    .map((one) => `${one.manifest.name}@${version}`)
  assert.deepEqual([...packed].sort(), [...wanted].sort())
})

const RELEASE_NOTES = '.github/workflows/release-notes.yml'

void test('AC-14: the release notes come from a workflow of their own, after npm-release or by hand, that may only write releases', () => {
  const notes = workflow(RELEASE_NOTES)
  const on = notes.on as unknown as {
    workflow_run?: unknown
    workflow_dispatch?: { inputs?: Record<string, { required?: boolean }> }
  }
  assert.deepEqual(Object.keys(on).sort(), ['workflow_dispatch', 'workflow_run'])
  assert.deepEqual(on.workflow_run, { workflows: ['npm-release'], types: ['completed'] })
  assert.equal(on.workflow_dispatch?.inputs?.tag?.required, true, 'the by-hand run takes a tag')
  assert.deepEqual(notes.permissions, { contents: 'read' })
  assert.deepEqual(Object.keys(notes.jobs), ['notes'])
  const job = jobOf(notes, 'notes')
  assert.equal(
    job.if,
    `${MAIN_REPOSITORY} && (github.event_name == 'workflow_dispatch' || (github.event.workflow_run.conclusion == 'success' && github.event.workflow_run.event == 'push' && github.event.workflow_run.head_repository.full_name == github.repository))`,
  )
  assert.deepEqual(
    job.permissions,
    { contents: 'write' },
    'the notes job holds anything but a write of releases',
  )
  assert.ok((job['timeout-minutes'] ?? Infinity) <= 5, 'the notes job may run over 5 minutes')
  assert.deepEqual(
    job.steps.filter((step) => step.uses !== undefined),
    [],
    'the notes job uses an action',
  )
  const script = runs(job).join('\n')
  assert.doesNotMatch(script, /\$\{\{/, 'a tag must reach the shell through env')
  assert.equal(
    job.steps.at(-1)?.env?.TAG,
    '${{ inputs.tag || github.event.workflow_run.head_branch }}',
  )
  assert.ok(script.includes("form='^v[0-9]+\\.[0-9]+\\.[0-9]+$'"), 'the tag form is not checked')
  assert.match(script, /if \[\[ ! "\$TAG" =~ \$form \]\]; then\n[^\n]*\n\s*exit 1/)
  assert.match(
    script,
    /if gh release view "\$TAG" [^\n]*; then\n[^\n]*exists already[^\n]*\n\s*exit 0/,
  )
  assert.match(script, /^gh release create "\$TAG" --verify-tag --generate-notes\b/m)
  assert.match(
    script,
    /^prev=\$\(gh api "repos\/\$GH_REPO\/git\/matching-refs\/tags\/v" [^\n]*grep -E "\$form"[^\n]*\| sort -V \|/m,
    'the notes do not look for the v<version> tag before this one',
  )
  assert.match(script, /start=\(--notes-start-tag "\$prev"\)/, 'the notes have no start tag')
  assert.match(script, /^gh release create [^\n]*--generate-notes "\$\{start\[@\]\}"/m)
  assert.doesNotMatch(script, /secrets\.|NPM|npm /, 'the notes job touches npm or a stored secret')
})

void test('AC-15: npm-release keeps its jobs, and no job of it writes a release', () => {
  const release = workflow(NPM_RELEASE)
  for (const [name, job] of Object.entries(release.jobs)) {
    assert.notEqual(job.permissions?.contents, 'write', `${name} may write the repository`)
    assert.ok(
      !runs(job).some((command) => command.includes('gh release')),
      `${name} makes a release`,
    )
  }
  for (const [name, job] of Object.entries(workflow(RELEASE_NOTES).jobs))
    assert.notEqual(job.permissions?.['id-token'], 'write', `${name} may ask for an identity`)
})
