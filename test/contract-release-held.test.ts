// The guard that keeps contract-v1.0.0-rc.<N> cuttable by pushing the tag: before launch the paqad chain bump and
// npm-release leave the held pin-path packages (contract, view, tokens) at 1.0.0, through the same tagFor and
// preLaunchOf path contract-pack.yml uses. Temp directories and in-memory inputs only: no registry, no network.
// @obligation AC-3
// @obligation AC-4
// @obligation AC-5
// @obligation AC-6
// @obligation AC-7
// @obligation AC-8
// @obligation AC-9
// @obligation AC-10
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { pathToFileURL } from 'node:url'

interface Manifest {
  name: string
  version: string
  private?: boolean
}
interface Pkg {
  dir: string
  manifest: Manifest
}
interface Outcome {
  action: string
  publish: string[]
  plan: { next: string }
}
interface Io {
  git: (args: string[]) => string
  tagCommit: (tag: string) => string
  lockfileCurrent: () => boolean
  isPublished: (name: string, version: string) => boolean
  publish: (dir: string) => void
}

const repoRoot = join(import.meta.dirname, '..')
const load = async <T>(path: string): Promise<T> =>
  (await import(pathToFileURL(join(repoRoot, path)).href)) as T

const { HELD_PACKAGES, preLaunchOf, tagFor } = await load<{
  HELD_PACKAGES: readonly string[]
  preLaunchOf: (root: string) => boolean
  tagFor: (args: { version: string; wanted?: string; preLaunch: boolean }) => string
}>('scripts/contract-pack/tag.mjs')
const { PUBLISH, publishList, runChain, bumpPackages, changedFiles } = await load<{
  PUBLISH: string[]
  publishList: (list?: string[]) => string[]
  runChain: (args: Record<string, unknown>) => Promise<Outcome>
  bumpPackages: (result: Outcome, at: string) => string[]
  changedFiles: (result: Outcome) => string[]
}>('scripts/paqad-chain/chain.mjs')
const { refusePackages, releasePackages, dryRun, release } = await load<{
  refusePackages: (packages: Pkg[], tag: string, preLaunch: boolean) => void
  releasePackages: (root: string, preLaunch?: boolean) => Pkg[]
  dryRun: (options: {
    root: string
    io: { dryRun: (dir: string) => void; packedFiles: (dir: string) => string[] }
  }) => { packed: string[] }
  release: (options: { root: string; tag: string; verified: boolean; io: Io }) => {
    published: string[]
  }
}>('scripts/npm-release.mjs')

const RC4 = 'contract-v1.0.0-rc.4'
const GUARD = 'packages/contract/src/pinning/schema-versions.ts'

const made: string[] = []
after(() => {
  for (const dir of made) rmSync(dir, { recursive: true, force: true })
})
const tempDir = (prefix: string): string => {
  const dir = mkdtempSync(join(tmpdir(), prefix))
  made.push(dir)
  return dir
}

const readJson = (file: string): unknown => JSON.parse(readFileSync(file, 'utf8'))
const versionAt = (root: string, dir: string): string =>
  (readJson(join(root, dir, 'package.json')) as Manifest).version
const write = (root: string, path: string, text: string): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), text)
}

/** A temp copy of every real chain publish manifest and the real version guard, PRE_LAUNCH switched as asked. */
const publishTree = (preLaunch: boolean): string => {
  const root = tempDir('baori-held-')
  for (const dir of PUBLISH) {
    write(root, `${dir}/package.json`, readFileSync(join(repoRoot, dir, 'package.json'), 'utf8'))
  }
  const guard = readFileSync(join(repoRoot, GUARD), 'utf8')
  write(
    root,
    GUARD,
    preLaunch
      ? guard
      : guard.replace(/export const PRE_LAUNCH = true\b/, 'export const PRE_LAUNCH = false'),
  )
  return root
}

/** The chain's real plan and bump for one Paqad release of `type`, applied to the tree at `root`. */
const chainBump = async (root: string, type: string, preLaunch: boolean): Promise<Outcome> => {
  const dir = tempDir('baori-held-chain-')
  const pinFile = join(dir, 'paqad-pin.json')
  const versionFile = join(dir, 'paqad-version.ts')
  const tarball = join(dir, 'paqad-ai.tgz')
  writeFileSync(
    pinFile,
    JSON.stringify({ version: '1.135.0', integrity: 'sha512-old', fingerprint: 'sha256:old' }),
  )
  writeFileSync(versionFile, "export const BUNDLED_PAQAD_VERSION = '1.135.0'\n")
  writeFileSync(tarball, 'tarball bytes')
  const result = await runChain({
    version: '1.136.0',
    fetchRelease: () =>
      Promise.resolve({ tarball, fingerprint: 'sha256:new', notes: `Release type: ${type}\n` }),
    pinFile,
    versionFile,
    baoriVersion: versionAt(root, 'packages/baori'),
    preLaunch,
  })
  assert.equal(result.action, 'apply')
  bumpPackages(result, root)
  return result
}

const packTagAccepts = (root: string): string =>
  tagFor({
    version: versionAt(root, 'packages/contract'),
    wanted: RC4,
    preLaunch: preLaunchOf(root),
  })

void test('AC-8: the held list is the real pin-path set and every held package is in the real chain NAMES list', () => {
  assert.deepEqual([...HELD_PACKAGES], ['packages/contract', 'packages/view', 'packages/tokens'])
  for (const dir of HELD_PACKAGES) assert.ok(PUBLISH.includes(dir), dir)
})

void test('AC-3 AC-9: the checked-in held manifests and lockfile entries read 1.0.0 and the pack accepts contract-v1.0.0-rc.4', () => {
  const lock = readJson(join(repoRoot, 'package-lock.json')) as {
    packages: Record<string, { version?: string }>
  }
  for (const dir of HELD_PACKAGES) {
    assert.equal(versionAt(repoRoot, dir), '1.0.0', `${dir}/package.json`)
    assert.equal(lock.packages[dir]?.version, '1.0.0', `package-lock.json ${dir}`)
  }
  assert.equal(preLaunchOf(repoRoot), true)
  assert.equal(packTagAccepts(repoRoot), RC4)
})

for (const type of ['patch', 'minor', 'major']) {
  void test(`AC-4 AC-5 AC-8: a ${type} chain release pre-launch leaves the held packages at 1.0.0 and npm-release passes`, async () => {
    const root = publishTree(true)
    const before = versionAt(root, 'packages/baori')
    const result = await chainBump(root, type, preLaunchOf(root))
    for (const dir of HELD_PACKAGES) {
      assert.ok(!result.publish.includes(dir), `${dir} re-entered the bump list`)
      assert.ok(
        !changedFiles(result).includes(`${dir}/package.json`),
        `${dir} in the changed files`,
      )
      assert.equal(versionAt(root, dir), '1.0.0', dir)
    }
    assert.notEqual(versionAt(root, 'packages/baori'), before)
    assert.equal(versionAt(root, 'packages/baori'), result.plan.next)
    assert.equal(packTagAccepts(root), RC4)
    const packages = releasePackages(root)
    assert.ok(packages.every((one) => !HELD_PACKAGES.includes(one.dir)))
    assert.doesNotThrow(() => {
      refusePackages(packages, `v${result.plan.next}`, true)
    })
  })
}

void test('AC-9: the pre-change bump of every NAMES package, held ones too, moves a held package and makes the pack refuse the tag through tagFor and preLaunchOf', async () => {
  const root = publishTree(true)
  await chainBump(root, 'patch', false)
  assert.notEqual(versionAt(root, 'packages/contract'), '1.0.0')
  assert.equal(preLaunchOf(root), true)
  assert.throws(() => packTagAccepts(root), /before launch every contract stays at 1\.0\.0/)
})

void test('AC-7 AC-8: with PRE_LAUNCH off the held packages are bumped and held to the equal-version rule again', async () => {
  const root = publishTree(false)
  assert.equal(preLaunchOf(root), false)
  const result = await chainBump(root, 'minor', preLaunchOf(root))
  for (const dir of HELD_PACKAGES) {
    assert.ok(result.publish.includes(dir), dir)
    assert.equal(versionAt(root, dir), result.plan.next, dir)
  }
  const packages = releasePackages(root)
  for (const dir of HELD_PACKAGES)
    assert.ok(
      packages.some((one) => one.dir === dir),
      dir,
    )
  const stale = packages.map((one) =>
    one.dir === 'packages/contract'
      ? { ...one, manifest: { ...one.manifest, version: '1.0.0' } }
      : one,
  )
  assert.throws(() => {
    refusePackages(stale, `v${result.plan.next}`, false)
  }, /@baori\/contract@1\.0\.0/)
})

const git = (root: string, args: string[]): string =>
  execFileSync('git', ['-C', root, '-c', 'user.name=t', '-c', 'user.email=t@t', ...args], {
    encoding: 'utf8',
  }).trim()

/** A committed repository tagged v1.2.0: baori and brain at 1.2.0, the held packages at 1.0.0. */
const releaseRepo = (overrides: Record<string, string> = {}, preLaunch = true): string => {
  const root = tempDir('baori-held-release-')
  const versions: Record<string, string> = {
    baori: '1.2.0',
    brain: '1.2.0',
    contract: '1.0.0',
    view: '1.0.0',
    tokens: '1.0.0',
    ...overrides,
  }
  for (const [name, version] of Object.entries(versions)) {
    write(
      root,
      `packages/${name}/package.json`,
      JSON.stringify({ name: `@baori/${name}`, version }),
    )
  }
  write(root, GUARD, `export const PRE_LAUNCH = ${preLaunch ? 'true' : 'false'} as boolean\n`)
  git(root, ['init', '-q'])
  git(root, ['add', '.'])
  git(root, ['commit', '-q', '-m', 'release'])
  git(root, ['tag', 'v1.2.0'])
  return root
}

const fakeIo = (root: string) => {
  const calls: string[] = []
  const io: Io = {
    git: (args) => git(root, args),
    tagCommit: (tag) => git(root, ['rev-list', '-n', '1', `refs/tags/${tag}`]),
    lockfileCurrent: () => true,
    isPublished: () => false,
    publish: (dir) => calls.push(dir),
  }
  return { io, calls }
}

void test('AC-6 AC-10: pre-launch, v1.2.0 passes with the held packages at 1.0.0 and neither publish nor dry run holds one', () => {
  const root = releaseRepo()
  const { io, calls } = fakeIo(root)
  const { published } = release({ root, tag: 'v1.2.0', verified: true, io })
  assert.deepEqual(published.sort(), ['@baori/baori@1.2.0', '@baori/brain@1.2.0'])
  assert.deepEqual(calls.sort(), ['packages/baori', 'packages/brain'])
  const dryRunCalls: string[] = []
  const { packed } = dryRun({
    root,
    io: { dryRun: (dir) => dryRunCalls.push(dir), packedFiles: () => ['package.json'] },
  })
  assert.deepEqual(packed.sort(), ['@baori/baori@1.2.0', '@baori/brain@1.2.0'])
  assert.ok(dryRunCalls.every((dir) => !HELD_PACKAGES.includes(dir)))
})

void test('AC-6: pre-launch, a non-held package off the tag is still refused, naming the pre-launch exemption', () => {
  const root = releaseRepo({ baori: '1.1.0' })
  const { io, calls } = fakeIo(root)
  assert.throws(
    () => release({ root, tag: 'v1.2.0', verified: true, io }),
    (error: Error) =>
      error.message.includes('does not match the version of @baori/baori@1.1.0') &&
      error.message.includes(
        'Before launch packages/contract, packages/view, packages/tokens are exempt',
      ) &&
      !error.message.includes('@baori/contract'),
  )
  assert.deepEqual(calls, [])
})

void test('AC-7: after launch the same tree is refused because the held packages stay at 1.0.0', () => {
  const root = releaseRepo({}, false)
  const { io, calls } = fakeIo(root)
  assert.throws(
    () => release({ root, tag: 'v1.2.0', verified: true, io }),
    /@baori\/contract@1\.0\.0/,
  )
  assert.deepEqual(calls, [])
})

void test('AC-10: the chain publish list still refuses packages/signer', () => {
  assert.throws(() => publishList([...PUBLISH, 'packages/signer']), /released by hand/)
  assert.ok(PUBLISH.every((dir) => !dir.startsWith('packages/signer')))
})
