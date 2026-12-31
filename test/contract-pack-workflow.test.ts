// @obligation AC-45
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { parse } from 'yaml'

const root = fileURLToPath(new URL('..', import.meta.url))
const FILE = '.github/workflows/contract-pack.yml'
const RULE = '.paqad/scripts/rules/baori/contract/011-no-npm-publish.mjs'

interface Step {
  readonly name?: string
  readonly uses?: string
  readonly run?: string
  readonly with?: Record<string, unknown>
}

interface Workflow {
  readonly on: Record<string, { tags?: string[]; branches?: string[] }>
  readonly permissions: Record<string, string>
  readonly jobs: Record<string, { steps: Step[]; permissions?: Record<string, string> }>
}

const workflow = (): Workflow => parse(readFileSync(join(root, FILE), 'utf8')) as Workflow

const tracked = (): string[] =>
  execFileSync('git', ['ls-files', '-co', '--exclude-standard', '-z'], {
    cwd: root,
    encoding: 'utf8',
  })
    .split('\0')
    .filter((file) => file !== '' && !file.includes('/__fixtures__/'))

const findingsOf = (projectRoot: string, files: string[]): { file: string; message: string }[] => {
  const result = spawnSync(process.execPath, [join(root, RULE)], {
    input: JSON.stringify({ projectRoot, files }),
    encoding: 'utf8',
  })
  assert.equal(result.status, 0, result.stderr)
  return (JSON.parse(result.stdout) as { findings: { file: string; message: string }[] }).findings
}

// @obligation AC-45
// @obligation UE-02
void test('AC-45 UE-02: only a contract-v1.0.0-rc.<N> or contract-v<version> tag push runs the job that attaches the tarballs', () => {
  const { on, permissions, jobs } = workflow()
  assert.deepEqual(on, { push: { tags: ['contract-v1.0.0-rc.*', 'contract-v*.*.*'] } })
  for (const job of Object.values(jobs)) {
    const checkout = job.steps.find((step) => step.uses?.startsWith('actions/checkout@') === true)
    assert.equal(
      checkout?.with?.['fetch-depth'],
      0,
      'origin/main is fetched for the ancestor check',
    )
  }
  assert.deepEqual(permissions, { contents: 'read' })
  const runs = Object.values(jobs).flatMap(({ steps }) => steps.flatMap((step) => step.run ?? []))
  const order = [
    'npm ci --ignore-scripts',
    'npm run build',
    'npm run contract:pack -- --tag "$GITHUB_REF_NAME"',
  ].map((command) => runs.indexOf(command))
  assert.ok(
    order.every((at, i) => at >= 0 && (i === 0 || at > (order[i - 1] ?? 0))),
    runs.join('\n'),
  )
  const attach = 'gh release create "$GITHUB_REF_NAME" dist/contract-pack/* --verify-tag'
  const attachRun = jobs['contract-pack']?.steps.flatMap((step) => step.run ?? []).at(-1)
  assert.equal(attachRun?.startsWith(attach), true)
})

const RELEASE_NOTES = '.github/workflows/release-notes.yml'

/** The release notes of issue 155 part B (D-01MB0PV65ESTQ8ZTWKWAMR6A1Q): one job that writes releases, and nothing else. */
const releaseNotesIsPinned = (): string => {
  const flow = parse(readFileSync(join(root, RELEASE_NOTES), 'utf8')) as Workflow
  assert.deepEqual(Object.keys(flow.jobs), ['notes'])
  assert.deepEqual(flow.jobs.notes?.permissions, { contents: 'write' })
  assert.deepEqual(flow.permissions, { contents: 'read' })
  assert.deepEqual(
    Object.values(flow.jobs).flatMap(({ steps }) => steps.flatMap((step) => step.uses ?? [])),
    [],
    `${RELEASE_NOTES} uses an action`,
  )
  return RELEASE_NOTES
}

const PRESENCE = '.github/workflows/presence-helpers.yml'

interface PresenceFlow {
  readonly on: Record<string, unknown>
  readonly permissions: unknown
  readonly jobs: Record<string, Record<string, unknown>>
}

/**
 * The release of the presence helpers: one job that publishes a draft a person made and signed. It runs by hand only,
 * on main of this repository, behind an environment a person approves, once both helpers were built, and holds this
 * one right and no identity.
 */
const presencePublishIsPinned = (text: string): void => {
  const { on, permissions, jobs } = parse(text) as PresenceFlow
  assert.deepEqual(Object.keys(on), ['push', 'pull_request', 'workflow_dispatch'])
  assert.deepEqual(permissions, { contents: 'read' })
  assert.deepEqual(Object.keys(jobs), ['mac', 'linux', 'publish'])
  assert.equal(jobs.mac?.permissions, undefined)
  assert.equal(jobs.linux?.permissions, undefined)
  const { steps, ...shape } = jobs.publish ?? {}
  assert.ok(Array.isArray(steps))
  assert.deepEqual(shape, {
    if: "github.event_name == 'workflow_dispatch' && github.repository == 'baori-ai/baori' && github.ref == 'refs/heads/main'",
    needs: ['mac', 'linux'],
    'runs-on': 'macos-15',
    'timeout-minutes': 15,
    environment: 'presence-release',
    permissions: { contents: 'write' },
  })
  assert.doesNotMatch(text, /id-token/)
}

// @obligation AC-45
void test('AC-45: a presence release job that may do more, or runs without a person, is refused', () => {
  const text = readFileSync(join(root, PRESENCE), 'utf8')
  presencePublishIsPinned(text)
  const wider: [string, string][] = [
    ['      contents: write\n', '      contents: write\n      id-token: write\n'],
    ['      contents: write\n', '      contents: write\n      packages: write\n'],
    ['permissions:\n  contents: read', 'permissions:\n  contents: write'],
    ['    environment: presence-release\n', ''],
    ['    needs: [mac, linux]\n', '    needs: [mac]\n'],
    ["    if: github.event_name == 'workflow_dispatch' && ", '    if: '],
    [" && github.ref == 'refs/heads/main'\n    needs:", '\n    needs:'],
    ['  linux:\n', '  linux:\n    permissions:\n      contents: write\n'],
    ['  workflow_dispatch:\n', '  schedule:\n    - cron: "0 0 * * *"\n  workflow_dispatch:\n'],
  ]
  for (const [from, to] of wider) {
    const changed = text.replace(from, () => to)
    assert.notEqual(changed, text, from)
    assert.throws(
      () => {
        presencePublishIsPinned(changed)
      },
      assert.AssertionError,
      to,
    )
  }
})

// @obligation AC-45
void test('AC-45: contents: write is granted on the contract-pack job, the paqad-chain release job, the release-notes job and the presence release job only', () => {
  const { jobs } = workflow()
  assert.deepEqual(Object.keys(jobs), ['contract-pack', 'contract-oci'])
  assert.deepEqual(jobs['contract-pack']?.permissions, { contents: 'write' })
  assert.deepEqual(jobs['contract-oci']?.permissions, { contents: 'read', packages: 'write' })
  const chain = '.github/workflows/paqad-chain.yml'
  const chainJobs = (parse(readFileSync(join(root, chain), 'utf8')) as Workflow).jobs
  assert.deepEqual(chainJobs.release?.permissions, { contents: 'write', 'pull-requests': 'write' })
  for (const [name, job] of Object.entries(chainJobs)) {
    if (name === 'release') continue
    assert.ok(!Object.values(job.permissions ?? {}).includes('write'), name)
  }
  const notes = releaseNotesIsPinned()
  presencePublishIsPinned(readFileSync(join(root, PRESENCE), 'utf8'))
  const allowed = new Set([FILE, chain, notes, PRESENCE])
  for (const file of tracked().filter((path) => path.startsWith('.github/workflows/'))) {
    if (allowed.has(file)) continue
    assert.doesNotMatch(readFileSync(join(root, file), 'utf8'), /contents:\s*write/, file)
  }
})

// @obligation AC-45
void test('AC-45: the rule script fails the build when an npm publish step appears', () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-publish-'))
  try {
    const plant = (path: string, text: string): void => {
      mkdirSync(dirname(join(dir, path)), { recursive: true })
      writeFileSync(join(dir, path), text)
    }
    plant(
      FILE,
      readFileSync(join(root, FILE), 'utf8') + '      - run: npm publish --access public\n',
    )
    plant('packages/contract/package.json', '{"scripts":{"release":"pnpm publish"}}')
    plant('scripts/tag.sh', 'npm dist-tag add @baori/contract@1.0.0 latest\n')
    plant('test/notes.ts', 'npm publish\n')
    plant('scripts/npm-release.mjs', "run('npm publish --provenance')\n")
    plant(
      '.github/workflows/npm-release.yml',
      'jobs:\n  publish:\n    steps:\n      - run: node scripts/npm-release.mjs\n        env:\n          NODE_AUTH_TOKEN: x\n',
    )
    const found = findingsOf(dir, [
      FILE,
      'packages/contract/package.json',
      'scripts/tag.sh',
      'test/notes.ts',
      'scripts/npm-release.mjs',
      '.github/workflows/npm-release.yml',
    ])
    assert.deepEqual(
      found.map((one) => one.file),
      [
        FILE,
        'packages/contract/package.json',
        'scripts/tag.sh',
        '.github/workflows/npm-release.yml',
      ],
    )
    assert.match(found[0]?.message ?? '', /only from \.github\/workflows\/npm-release\.yml/)
    assert.match(found[3]?.message ?? '', /environment: npm-publish, id-token: write/)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

// @obligation AC-47
void test('AC-47: no stray publish and no Egret write: nothing outside the npm release path publishes to npm or writes under ../egret', () => {
  const files = tracked()
  assert.deepEqual(findingsOf(root, files), [])
  const scanned = files.filter((file) =>
    /^(?:scripts\/|\.github\/workflows\/|\.githooks\/)/.test(file),
  )
  assert.ok(scanned.includes('scripts/contract-pack.mjs') && scanned.includes(FILE))
  for (const file of scanned) {
    assert.doesNotMatch(readFileSync(join(root, file), 'utf8'), /\.\.\/egret\b|['"`]egret\//, file)
  }
  const pack = readFileSync(join(root, 'scripts/contract-pack.mjs'), 'utf8')
  assert.match(pack, /DEFAULT_OUT = 'dist\/contract-pack'/)
  assert.doesNotMatch(pack, /registry\.npmjs\.org|npm publish/)
})
