// @obligation AC-17
// @obligation AC-18
// @obligation AC-19
// @obligation AC-29
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

interface Release {
  tarball?: string
  fingerprint?: string
  notes?: string
  registryIntegrity?: string
}
interface Outcome {
  action: string
  signer: string
  publish: string[]
  plan: { next: string; note: string }
}
interface ChainArgs {
  version: string
  fetchRelease: (version: string) => Promise<Release>
  pinFile: string
  versionFile: string
  baoriVersion: string
  ownLevel?: string
  dryRun?: boolean
}

const chainPath = '../scripts/paqad-chain/chain.mjs'
const notesPath = '../scripts/paqad-chain/notes.mjs'
const listingPath = '../scripts/listing-package.mjs'
const { PUBLISH, publishList, runChain } = (await import(chainPath)) as {
  PUBLISH: string[]
  publishList: (list?: string[]) => string[]
  runChain: (args: ChainArgs) => Promise<Outcome>
}
const { planRelease, releaseType } = (await import(notesPath)) as {
  planRelease: (args: Record<string, string>) => { next: string }
  releaseType: (notes: string) => string
}
const { integrityOf } = (await import(listingPath)) as { integrityOf: (file: string) => string }

const root = join(import.meta.dirname, '..')

interface Step {
  readonly uses?: string
  readonly run?: string
  readonly env?: Record<string, string>
}
interface Job {
  readonly if?: string
  readonly permissions?: Record<string, string>
  readonly steps: Step[]
}
interface Workflow {
  readonly on: {
    repository_dispatch?: { types: string[] }
    workflow_dispatch?: { inputs: Record<string, unknown> }
  }
  readonly permissions: Record<string, string>
  readonly jobs: Record<string, Job>
}

const workflowText = readFileSync(join(root, '.github/workflows/paqad-chain.yml'), 'utf8')
const workflow = parse(workflowText) as Workflow

const pinnedVersion = (file: string): string =>
  (JSON.parse(readFileSync(file, 'utf8')) as { version: string }).version

const setup = (pinned = '1.135.0') => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-chain-test-'))
  const pinFile = join(dir, 'paqad-pin.json')
  const versionFile = join(dir, 'paqad-version.ts')
  writeFileSync(
    pinFile,
    JSON.stringify({ version: pinned, integrity: 'sha512-old', fingerprint: 'sha256:old' }),
  )
  writeFileSync(versionFile, `export const BUNDLED_PAQAD_VERSION = '${pinned}'\n`)
  const tarball = join(dir, 'paqad-ai.tgz')
  mkdirSync(dir, { recursive: true })
  writeFileSync(tarball, 'tarball bytes')
  const fetchRelease = (type: string | undefined) => () =>
    Promise.resolve({
      tarball,
      fingerprint: 'sha256:new',
      notes: type === undefined ? 'Fixes only.' : `Notes\nRelease type: ${type}\n`,
    })
  return { pinFile, versionFile, tarball, fetchRelease }
}

for (const type of ['patch', 'minor', 'major']) {
  void test(`AC-17: a ${type} Paqad release plans a ${type} Baori release with the note`, async () => {
    const s = setup()
    const result = await runChain({
      version: '1.136.0',
      fetchRelease: s.fetchRelease(type),
      pinFile: s.pinFile,
      versionFile: s.versionFile,
      baoriVersion: '1.2.3',
    })
    const next = { patch: '1.2.4', minor: '1.3.0', major: '2.0.0' }[type]
    assert.equal(result.plan.next, next)
    assert.equal(result.plan.note, `Includes Paqad 1.136.0, ${type} changes`)
  })
}

void test('AC-17: Baori own bigger change wins the level', () => {
  const plan = planRelease({
    baoriVersion: '1.2.3',
    paqadVersion: '1.136.0',
    notes: 'Release type: patch',
    ownLevel: 'minor',
  })
  assert.equal(plan.next, '1.3.0')
})

void test('AC-17: a missing or unknown Release type fails with a sentence and plans nothing', async () => {
  assert.throws(() => releaseType('no line here'), /Release type/)
  assert.throws(() => releaseType('Release type: huge'), /not major, minor or patch/)
  const s = setup()
  await assert.rejects(
    runChain({
      version: '1.136.0',
      fetchRelease: s.fetchRelease(undefined),
      pinFile: s.pinFile,
      versionFile: s.versionFile,
      baoriVersion: '1.2.3',
    }),
    /Release type/,
  )
  assert.equal(pinnedVersion(s.pinFile), '1.135.0')
})

void test('AC-18: the publish list is explicit and never holds packages/signer', async () => {
  assert.ok(PUBLISH.includes('packages/baori'))
  assert.ok(PUBLISH.every((dir) => !dir.startsWith('packages/signer')))
  assert.throws(() => publishList([...PUBLISH, 'packages/signer']), /released by hand/)
  const s = setup()
  const result = await runChain({
    version: '1.136.0',
    fetchRelease: s.fetchRelease('patch'),
    pinFile: s.pinFile,
    versionFile: s.versionFile,
    baoriVersion: '1.2.3',
  })
  assert.match(result.signer, /signer is released by hand/)
  assert.ok(!result.publish.includes('packages/signer'))
})

void test('AC-19: the workflow trigger, guard, pins, permissions, dry run and env-only version', () => {
  assert.deepEqual(workflow.on.repository_dispatch?.types, ['paqad-release'])
  assert.deepEqual(workflow.permissions, { contents: 'read' })
  for (const [name, job] of Object.entries(workflow.jobs)) {
    assert.match(job.if ?? '', /github\.repository == 'baori-ai\/baori'/, `guard on ${name}`)
    for (const step of job.steps) {
      if (step.uses !== undefined) assert.match(step.uses, /^[\w.-]+\/[\w.-]+@[0-9a-f]{40}$/)
      assert.doesNotMatch(step.run ?? '', /\$\{\{/, `no expression in run of ${name}`)
    }
  }
  const writers = Object.entries(workflow.jobs).filter(
    ([, job]) => job.permissions?.contents === 'write',
  )
  assert.deepEqual(
    writers.map(([name]) => name),
    ['release'],
  )
  const fromVersion = Object.values(workflow.jobs).flatMap((job) =>
    job.steps.filter((step) =>
      /client_payload|inputs\.version/.test(JSON.stringify(step.env ?? {})),
    ),
  )
  assert.ok(fromVersion.length >= 2)
  assert.doesNotMatch(workflowText, /run:[^\n]*(client_payload|inputs\.)/)
})

void test('AC-29: a version that is not strict semver fails with a sentence', async () => {
  const s = setup()
  for (const version of ['1.2', 'v1.2.3', '1.2.3-beta.1', '1.2.3; rm -rf /', '']) {
    await assert.rejects(
      runChain({
        version,
        fetchRelease: s.fetchRelease('patch'),
        pinFile: s.pinFile,
        versionFile: s.versionFile,
        baoriVersion: '1.2.3',
      }),
      /strict semver/,
    )
  }
})

void test('AC-29: a tarball whose integrity cannot be pinned fails and moves nothing', async () => {
  const s = setup()
  const base = {
    version: '1.136.0',
    pinFile: s.pinFile,
    versionFile: s.versionFile,
    baoriVersion: '1.2.3',
  }
  await assert.rejects(
    runChain({ ...base, fetchRelease: () => Promise.reject(new Error('offline')) }),
    /could not be fetched/,
  )
  await assert.rejects(
    runChain({ ...base, fetchRelease: () => Promise.resolve({ notes: 'Release type: patch' }) }),
    /could not be pinned/,
  )
  await assert.rejects(
    runChain({
      ...base,
      fetchRelease: () =>
        Promise.resolve({
          tarball: s.tarball,
          fingerprint: 'sha256:x',
          notes: 'Release type: patch',
          registryIntegrity: 'sha512-other',
        }),
    }),
    /registry says/,
  )
  assert.equal(pinnedVersion(s.pinFile), '1.135.0')
})

void test('AC-29: a duplicate or older version is a no-op and the pin never moves back', async () => {
  const s = setup()
  const base = {
    pinFile: s.pinFile,
    versionFile: s.versionFile,
    baoriVersion: '1.2.3',
    fetchRelease: s.fetchRelease('patch'),
  }
  for (const version of ['1.135.0', '1.134.9', '0.9.0']) {
    const result = await runChain({ ...base, version })
    assert.equal(result.action, 'noop')
  }
  assert.equal(pinnedVersion(s.pinFile), '1.135.0')
  assert.match(readFileSync(s.versionFile, 'utf8'), /'1\.135\.0'/)
})

void test('AC-29: a newer version moves the pin and the constant together, a dry run moves neither', async () => {
  const s = setup()
  const base = {
    version: '1.136.0',
    pinFile: s.pinFile,
    versionFile: s.versionFile,
    baoriVersion: '1.2.3',
    fetchRelease: s.fetchRelease('minor'),
  }
  await runChain({ ...base, dryRun: true })
  assert.equal(pinnedVersion(s.pinFile), '1.135.0')
  await runChain(base)
  assert.deepEqual(JSON.parse(readFileSync(s.pinFile, 'utf8')), {
    version: '1.136.0',
    integrity: integrityOf(s.tarball),
    fingerprint: 'sha256:new',
  })
  assert.equal(
    readFileSync(s.versionFile, 'utf8'),
    "export const BUNDLED_PAQAD_VERSION = '1.136.0'\n",
  )
})
