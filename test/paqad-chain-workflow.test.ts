// @obligation AC-17
// @obligation AC-19
// @obligation AC-21
// The manual dry-run trigger, the files the release pull request adds and the safe unpack of a fetched tarball.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

interface Release {
  tarball?: string
  fingerprint?: string
  notes?: string
}
interface Step {
  readonly run?: string
  readonly env?: Record<string, string>
}
interface Workflow {
  readonly on: {
    workflow_dispatch?: { inputs: Partial<Record<string, { type?: string; options?: string[] }>> }
  }
  readonly concurrency?: { group?: string; 'cancel-in-progress'?: boolean }
  readonly jobs: Record<string, { readonly if?: string; readonly steps: Step[] }>
}

const chainPath = '../scripts/paqad-chain/chain.mjs'
const notesPath = '../scripts/paqad-chain/notes.mjs'
const pinPath = '../scripts/paqad-chain/pin.mjs'
const { chainInput, changedFiles, runChain } = (await import(chainPath)) as {
  chainInput: (env: Record<string, string>) => { version: string; notes: string; dryRun: boolean }
  changedFiles: (result: { publish: string[] }) => string[]
  runChain: (args: Record<string, unknown>) => Promise<unknown>
}
const { planRelease } = (await import(notesPath)) as {
  planRelease: (args: Record<string, string>) => { next: string }
}
const { releaseFromTarball } = (await import(pinPath)) as {
  releaseFromTarball: (
    tarball: string,
    options: { notes: string; fingerprintOf: (dir: string) => string },
  ) => Promise<Release>
}

const root = join(import.meta.dirname, '..')
const workflow = parse(
  readFileSync(join(root, '.github/workflows/paqad-chain.yml'), 'utf8'),
) as Workflow

const pinnedVersion = (file: string): string =>
  (JSON.parse(readFileSync(file, 'utf8')) as { version: string }).version

/** A temp pin file and version constant at 1.135.0. */
function setup(): { pinFile: string; versionFile: string } {
  const dir = mkdtempSync(join(tmpdir(), 'baori-chain-workflow-'))
  const pinFile = join(dir, 'paqad-pin.json')
  const versionFile = join(dir, 'paqad-version.ts')
  writeFileSync(
    pinFile,
    JSON.stringify({ version: '1.135.0', integrity: 'sha512-old', fingerprint: 'sha256:old' }),
  )
  writeFileSync(versionFile, "export const BUNDLED_PAQAD_VERSION = '1.135.0'\n")
  return { pinFile, versionFile }
}

void test('AC-19: a manual run is a dry run only, with version and release_type inputs', () => {
  const inputs = workflow.on.workflow_dispatch?.inputs ?? {}
  assert.deepEqual(Object.keys(inputs).sort(), ['release_type', 'version'])
  const releaseType = inputs.release_type
  assert.ok(releaseType !== undefined)
  assert.equal(releaseType.type, 'choice')
  assert.deepEqual(releaseType.options, ['major', 'minor', 'patch'])
  assert.match(workflow.jobs.release?.if ?? '', /github\.event_name == 'repository_dispatch'/)
  assert.doesNotMatch(JSON.stringify(workflow.jobs.release), /inputs\./)
  assert.deepEqual(workflow.concurrency, { group: 'paqad-chain', 'cancel-in-progress': false })
})

void test('AC-17: the manual release_type becomes the notes a dispatch sends, and DRY_RUN=false cannot release', () => {
  const manual = { PAQAD_VERSION: '1.136.0', RELEASE_TYPE: 'minor', DRY_RUN: 'false' }
  for (const event of ['workflow_dispatch', 'push', ''])
    assert.equal(chainInput({ ...manual, GITHUB_EVENT_NAME: event }).dryRun, true, event)
  const input = chainInput({ ...manual, GITHUB_EVENT_NAME: 'workflow_dispatch' })
  assert.equal(input.notes, 'Release type: minor\n')
  const plan = planRelease({ baoriVersion: '1.2.3', paqadVersion: '1.136.0', notes: input.notes })
  assert.equal(plan.next, '1.3.0')
  const dispatched = chainInput({
    PAQAD_VERSION: '1.136.0',
    PAQAD_NOTES: 'Release type: patch',
    DRY_RUN: 'false',
    GITHUB_EVENT_NAME: 'repository_dispatch',
  })
  assert.deepEqual(dispatched, {
    version: '1.136.0',
    notes: 'Release type: patch',
    dryRun: false,
  })
})

void test('AC-19: the pull request adds only the files the chain changed, never git add -A', () => {
  const step = workflow.jobs.release?.steps.find((one) => (one.run ?? '').includes('gh pr create'))
  assert.ok(step !== undefined)
  assert.doesNotMatch(step.run ?? '', /git add -A|git add \./)
  assert.match(step.run ?? '', /git add -- "\$\{files\[@\]\}"/)
  assert.equal(step.env?.FILES, '${{ steps.chain.outputs.files }}')
  const files = changedFiles({ publish: ['packages/baori', 'packages/view'] })
  assert.deepEqual(files, [
    'plugins/baori/paqad-pin.json',
    'packages/baori/src/create/paqad-version.ts',
    'packages/baori/package.json',
    'packages/view/package.json',
  ])
})

void test('AC-21: a hostile fetched tarball with a symlink is refused before any pin file changes', async () => {
  const s = setup()
  const parent = mkdtempSync(join(tmpdir(), 'baori-chain-hostile-'))
  mkdirSync(join(parent, 'package'))
  writeFileSync(join(parent, 'package', 'package.json'), '{"name":"paqad-ai"}')
  symlinkSync('/etc/hosts', join(parent, 'package', 'link'))
  const tarball = join(parent, 'paqad-ai.tgz')
  execFileSync('tar', ['-czf', tarball, '-C', parent, 'package'], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  const fingerprinted: string[] = []
  await assert.rejects(
    runChain({
      version: '1.136.0',
      pinFile: s.pinFile,
      versionFile: s.versionFile,
      baoriVersion: '1.2.3',
      fetchRelease: () =>
        releaseFromTarball(tarball, {
          notes: 'Release type: patch',
          fingerprintOf: (dir) => {
            fingerprinted.push(dir)
            return 'sha256:x'
          },
        }),
    }),
    /could not be fetched .*is a symlink/,
  )
  assert.deepEqual(fingerprinted, [])
  assert.equal(pinnedVersion(s.pinFile), '1.135.0')
  assert.match(readFileSync(s.versionFile, 'utf8'), /'1\.135\.0'/)
})
