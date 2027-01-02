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
const pullRequestPath = '../scripts/paqad-chain/pull-request.mjs'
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
  const step = workflow.jobs.release?.steps.find((one) =>
    (one.run ?? '').includes('pull-request.mjs'),
  )
  assert.ok(step !== undefined)
  assert.equal(step.env?.FILES, '${{ steps.chain.outputs.files }}')
  const source = readFileSync(join(root, 'scripts/paqad-chain/pull-request.mjs'), 'utf8')
  assert.doesNotMatch(source, /'-A'|'\.'\]/)
  const files = changedFiles({ publish: ['packages/baori', 'packages/view'] })
  assert.deepEqual(files, [
    'plugins/baori/paqad-pin.json',
    'plugins/baori/paqad-pin.md',
    'packages/baori/src/create/paqad-version.ts',
    'packages/baori/package.json',
    'packages/view/package.json',
  ])
})

interface Call {
  readonly command: string
  readonly args: string[]
}
interface Reply {
  status: number
  stdout: string
  stderr: string
}
const { openPullRequest, main } = (await import(pullRequestPath)) as {
  openPullRequest: (args: Record<string, unknown>) => { outcome: string; url: string }
  main: (
    env: Record<string, string>,
    exec: (command: string, args: string[]) => Reply,
    log: { log: (m: string) => void; error: (m: string) => void },
  ) => number
}
const ok = (stdout = ''): Reply => ({ status: 0, stdout, stderr: '' })

/** A fake runner: `pulls` is what gh pr list says, `remote` what ls-remote says, `trees` [theirs, ours]. */
function fake(
  options: {
    pulls?: unknown[]
    remote?: string
    trees?: [string, string]
    failOn?: string
  } = {},
): { calls: Call[]; exec: (command: string, args: string[]) => Reply } {
  const calls: Call[] = []
  const [theirs = 't1', ours = 't1'] = options.trees ?? []
  const replies: [string, string][] = [
    ['gh pr list', JSON.stringify(options.pulls ?? [])],
    ['git ls-remote', options.remote ?? ''],
    ['git rev-parse FETCH_HEAD', `${theirs}\n`],
    ['git rev-parse HEAD', `${ours}\n`],
    ['gh pr create', 'https://example.test/pull/9\n'],
  ]
  const exec = (command: string, args: string[]): Reply => {
    calls.push({ command, args })
    const line = [command, ...args].join(' ')
    if (options.failOn !== undefined && line.startsWith(options.failOn))
      return { status: 1, stdout: '', stderr: 'network down' }
    return ok(replies.find(([start]) => line.startsWith(start))?.[1] ?? '')
  }
  return { calls, exec }
}
const base = { version: '1.136.0', next: '1.2.4', note: 'Notes', files: ['a.json', 'b.ts'] }
const pushes = (calls: Call[]): Call[] =>
  calls.filter((one) => one.command === 'git' && one.args[0] === 'push')

// @obligation AC-70
// @obligation EA-70
void test('AC-70: an open pull request holding the same tree ends green, names its address, pushes nothing', () => {
  const f = fake({
    pulls: [{ number: 5, url: 'https://example.test/pull/5', state: 'OPEN' }],
    trees: ['t1', 't1'],
  })
  const result = openPullRequest({ ...base, exec: f.exec })
  assert.deepEqual(result, { outcome: 'existing', url: 'https://example.test/pull/5' })
  assert.equal(pushes(f.calls).length, 0)
  const lines: string[] = []
  const code = main(
    { PAQAD_VERSION: '1.136.0', NEXT: 'n', NOTE: 'x', FILES: 'a b' },
    fake({
      pulls: [{ number: 5, url: 'https://example.test/pull/5', state: 'OPEN' }],
    }).exec,
    { log: (m) => lines.push(m), error: (m) => lines.push(m) },
  )
  assert.equal(code, 0)
  assert.match(lines.join(''), /https:\/\/example\.test\/pull\/5/)
})

// @obligation AC-70
// @obligation EA-70
void test('AC-70: an open pull request holding different files ends red and names it', () => {
  const f = fake({
    pulls: [{ number: 5, url: 'https://example.test/pull/5', state: 'OPEN' }],
    trees: ['t1', 't2'],
  })
  assert.throws(
    () => openPullRequest({ ...base, exec: f.exec }),
    /https:\/\/example\.test\/pull\/5 is open .*different files/,
  )
  assert.equal(pushes(f.calls).length, 0)
})

// @obligation AC-71
// @obligation EA-71
void test('AC-71: a branch left from a closed pull request is pushed with force-with-lease and a new pull request opens', () => {
  const f = fake({
    pulls: [{ number: 4, url: 'u', state: 'CLOSED' }],
    remote: 'abc123\trefs/heads/paqad-chain/1.136.0\n',
  })
  const result = openPullRequest({ ...base, exec: f.exec })
  assert.equal(result.outcome, 'opened')
  const [push] = pushes(f.calls)
  assert.deepEqual(push?.args, [
    'push',
    '--force-with-lease=refs/heads/paqad-chain/1.136.0:abc123',
    'origin',
    'paqad-chain/1.136.0',
  ])
  assert.ok(f.calls.some((one) => one.args.join(' ').startsWith('pr create')))
  const stray = fake({ pulls: [], remote: 'abc123\trefs/heads/paqad-chain/1.136.0\n' })
  assert.throws(() => openPullRequest({ ...base, exec: stray.exec }), /left alone/)
  assert.equal(pushes(stray.calls).length, 0)
})

// @obligation AC-72
// @obligation EA-72
void test('AC-72: the workflow runs the script with inputs through env only, and a fresh run adds only the chain files, pushes and opens', () => {
  const step = workflow.jobs.release?.steps.find((one) =>
    (one.run ?? '').includes('pull-request.mjs'),
  )
  assert.ok(step !== undefined)
  assert.equal(step.run, 'node scripts/paqad-chain/pull-request.mjs')
  assert.deepEqual(Object.keys(step.env ?? {}).sort(), [
    'FILES',
    'GH_TOKEN',
    'NEXT',
    'NOTE',
    'PAQAD_VERSION',
    'REFUSAL',
  ])
  assert.doesNotMatch(step.run ?? '', /\$\{\{/)
  const f = fake()
  const result = openPullRequest({ ...base, exec: f.exec })
  assert.equal(result.outcome, 'opened')
  assert.equal(result.url, 'https://example.test/pull/9')
  const add = f.calls.find((one) => one.args[0] === 'add')
  assert.deepEqual(add?.args, ['add', '--', 'a.json', 'b.ts'])
  assert.deepEqual(pushes(f.calls)[0]?.args, ['push', 'origin', 'paqad-chain/1.136.0'])
  assert.equal(f.calls.at(-1)?.command, 'gh')
})

// @obligation AC-73
// @obligation EA-73
void test('AC-73: a version that is not a plain semver is refused before any git or gh call', () => {
  for (const version of ['', '1.2', 'v1.2.3', '1.2.3-beta', '1.2.3; rm -rf /', '../x']) {
    const f = fake()
    assert.throws(() => openPullRequest({ ...base, version, exec: f.exec }), /not a plain version/)
    assert.equal(f.calls.length, 0, version)
  }
  const f = fake({
    pulls: [{ number: 4, url: 'u', state: 'CLOSED' }],
    remote: 'abc\trefs/heads/x\n',
  })
  openPullRequest({ ...base, exec: f.exec })
  for (const call of f.calls) assert.ok(Array.isArray(call.args))
  const leases = f.calls.flatMap((one) => one.args).filter((arg) => arg.includes('force'))
  assert.deepEqual(leases, ['--force-with-lease=refs/heads/paqad-chain/1.136.0:abc'])
  assert.equal(
    main({ PAQAD_VERSION: 'bad' }, f.exec, { log: () => undefined, error: () => undefined }),
    1,
  )
})

// @obligation AC-74
// @obligation EA-74
void test('AC-74: a failing gh pr list or git push ends red naming the command', () => {
  const lines: string[] = []
  const log = { log: (m: string) => lines.push(m), error: (m: string) => lines.push(m) }
  const env = { PAQAD_VERSION: '1.136.0', NEXT: 'n', NOTE: 'x', FILES: 'a' }
  assert.equal(main(env, fake({ failOn: 'gh pr list' }).exec, log), 1)
  assert.match(lines.join('\n'), /"gh pr list .*" failed: network down/)
  const push = fake({ failOn: 'git push' })
  assert.throws(() => openPullRequest({ ...base, exec: push.exec }), /"git push origin .*" failed/)
  const empty = (): Reply => ({ status: 1, stdout: '', stderr: '' })
  assert.throws(() => openPullRequest({ ...base, exec: empty }), /exit code 1/)
  const garbled = (): Reply => ok('not json')
  assert.throws(() => openPullRequest({ ...base, exec: garbled }), /could not be read/)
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
