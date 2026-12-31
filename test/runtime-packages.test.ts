// The ready guard and deploy program of a release: how they are built, how each platform's package looks once packed
// and the digest list baori carries. Small fake programs stand in for the real ones; CI builds and starts those.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { pathToFileURL } from 'node:url'

import { listFor, LISTS } from './release-kit/lists.js'

interface Platform {
  os: string
  cpu: string
  goos: string
  goarch: string
}
interface Packed {
  name: string
  file: string
  sha256: string
}
interface PackOptions {
  root: string
  out: string
  binaries: string
  tag?: string
  built?: string
  io: { lockfileCurrent: () => boolean; pinProblems: () => string[] }
}

const repoRoot = join(import.meta.dirname, '..')
const load = async <T>(path: string): Promise<T> =>
  (await import(pathToFileURL(join(repoRoot, path)).href)) as T
const { platformId, platformsOf, runtimePackage } = await load<{
  platformId: (one: Platform) => string
  platformsOf: (root: string) => Platform[]
  runtimePackage: (one: Platform) => string
}>('scripts/npm-release/platforms.mjs')
const { refuseOtherPins } = await load<{ refuseOtherPins: (root: string) => void }>(
  'scripts/npm-release/runtime-packages.mjs',
)
const { tarballFiles } = await load<{
  tarballFiles: (bytes: Buffer) => Map<string, { mode: number; body: Buffer }>
}>('scripts/npm-release/pack.mjs')
const { pack } = await load<{ pack: (options: PackOptions) => Packed[] }>('scripts/npm-release.mjs')
const { buildArgs, buildEnvironment, refuseOtherGo, wantedGo } = await load<{
  buildArgs: (program: string, output: string) => string[]
  buildEnvironment: (one: Platform, env: NodeJS.ProcessEnv) => NodeJS.ProcessEnv
  refuseOtherGo: (root: string, said: string) => void
  wantedGo: (root: string) => string
}>('scripts/runtime-binaries.mjs')

const sha256 = (bytes: Buffer): string => createHash('sha256').update(bytes).digest('hex')
const readJson = (file: string): unknown => JSON.parse(readFileSync(file, 'utf8'))
const platforms = platformsOf(repoRoot)
const { version } = readJson(join(repoRoot, 'packages/baori/package.json')) as { version: string }

const scratch = mkdtempSync(join(tmpdir(), 'baori-runtime-packages-'))
const binaries = join(scratch, 'binaries')
const out = join(scratch, 'out')
const io = { lockfileCurrent: () => true, pinProblems: () => [] }
let packed: Packed[] = []

const filesOf = (name: string) => {
  const file = packed.find((one) => one.name === name)?.file
  assert.ok(file !== undefined, `${name} was not packed`)
  return tarballFiles(readFileSync(join(out, file)))
}

// A tagged pack needs the sha256 of both programs of each platform and of their lists, as the build jobs give them.
before(() => {
  for (const platform of platforms) {
    const folder = join(binaries, platformId(platform))
    mkdirSync(folder, { recursive: true })
    for (const program of ['guard', 'deploy']) {
      writeFileSync(join(folder, program), `${program} for ${platformId(platform)}\n`)
      listFor(join(folder, program))
    }
  }
  const built = platforms.map((one) => {
    const all = ['guard', 'deploy', ...LISTS].map((file) =>
      sha256(readFileSync(join(binaries, platformId(one), file))),
    )
    return [platformId(one), all.join(' ')]
  })
  packed = pack({
    root: repoRoot,
    out,
    binaries,
    tag: `v${version}`,
    built: JSON.stringify(Object.fromEntries(built)),
    io,
  })
})
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

void test('AC-29: a runtime package holds the two programs with mode 755 and a manifest with no script or dependency', () => {
  assert.equal(platforms.length, 4)
  for (const platform of platforms) {
    const files = filesOf(runtimePackage(platform))
    assert.deepEqual(
      [...files.keys()].sort(),
      ['README.md', 'deploy', 'guard', 'package.json', ...LISTS].sort(),
    )
    for (const program of ['guard', 'deploy']) {
      assert.equal(files.get(program)?.mode, 0o755)
      assert.equal(files.get(program)?.body.toString(), `${program} for ${platformId(platform)}\n`)
    }
    const manifest = JSON.parse(files.get('package.json')?.body.toString() ?? '') as Record<
      string,
      unknown
    >
    assert.deepEqual(Object.keys(manifest).sort(), [
      'cpu',
      'description',
      'files',
      'license',
      'name',
      'os',
      'preferUnplugged',
      'repository',
      'version',
    ])
    assert.equal(manifest.version, version)
    assert.deepEqual([manifest.os, manifest.cpu], [[platform.os], [platform.cpu]])
  }
})

void test('AC-4 AC-29: the packed baori lists each runtime package at the exact version and carries the sha256 of both programs', () => {
  const files = filesOf('baori')
  const read = (file: string): unknown => JSON.parse(files.get(file)?.body.toString() ?? '')
  const manifest = read('package.json') as { optionalDependencies: Record<string, string> }
  assert.deepEqual(
    manifest.optionalDependencies,
    Object.fromEntries(platforms.map((one) => [runtimePackage(one), version])),
  )
  const digests = read('runtime-digests.json') as {
    version: string
    platforms: Record<string, Record<string, string>>
  }
  assert.equal(digests.version, version)
  for (const platform of platforms) {
    const programs = filesOf(runtimePackage(platform))
    assert.deepEqual(digests.platforms[platformId(platform)], {
      guard: sha256(programs.get('guard')?.body ?? Buffer.alloc(0)),
      deploy: sha256(programs.get('deploy')?.body ?? Buffer.alloc(0)),
    })
  }
  assert.deepEqual(read('runtime-platforms.json'), platforms)
  const own = readJson(join(repoRoot, 'packages/baori/package.json')) as Record<string, unknown>
  assert.equal(own.optionalDependencies, undefined, 'npm ci in a clone would ask npm for them')
})

void test('AC-18 AC-25: release.json names each tarball with its sha256 in publish order, runtime packages before baori and create-baori last', () => {
  const record = readJson(join(out, 'release.json')) as { version: string; packages: Packed[] }
  assert.equal(record.version, version)
  assert.deepEqual(record.packages, packed)
  assert.deepEqual(
    readdirSync(out).sort(),
    [...packed.map((one) => one.file), 'release.json'].sort(),
  )
  for (const one of packed) assert.equal(sha256(readFileSync(join(out, one.file))), one.sha256)
  const names = packed.map((one) => one.name)
  for (const platform of platforms)
    assert.ok(names.indexOf(runtimePackage(platform)) < names.indexOf('baori'))
  assert.equal(names.at(-1), 'create-baori')
})

void test('the pack refuses a folder with old tarballs, a stale lockfile and another tag, and names each', () => {
  const again = { root: repoRoot, out, binaries, io }
  assert.throws(() => pack(again), /is not empty: remove it/)
  const stale = { ...io, lockfileCurrent: () => false }
  assert.throws(() => pack({ ...again, io: stale }), /package-lock\.json is out of date/)
  assert.throws(() => pack({ ...again, tag: 'v99.0.0' }), /the tag v99\.0\.0 does not match/)
  const unfilled = { ...io, pinProblems: () => ['no key'] }
  assert.throws(
    () => pack({ ...again, tag: `v${version}`, io: unfilled }),
    /the deploy pins are not ready: no key/,
  )
})

void test('AC-32: a pin or release key that differs between baori and the deploy program stops the release and is named', () => {
  assert.doesNotThrow(() => {
    refuseOtherPins(repoRoot)
  })
  for (const file of ['runtime-pin.json', 'release-key.pub']) {
    const root = mkdtempSync(join(scratch, 'pins-'))
    for (const dir of ['packages/baori', 'runtime/cmd/deploy'])
      for (const one of ['runtime-pin.json', 'release-key.pub'])
        cpSync(join(repoRoot, dir, one), join(root, dir, one))
    writeFileSync(join(root, 'packages/baori', file), 'other\n')
    assert.throws(
      () => {
        refuseOtherPins(root)
      },
      new RegExp(`^Error: ${file} in packages/baori and in runtime/cmd/deploy are not the same`),
    )
  }
})

void test('AC-26: a release build has cgo off, no path, no git stamp, no build tag, and takes no flag from the machine', () => {
  assert.deepEqual(buildArgs('guard', '/out/guard'), [
    'build',
    '-trimpath',
    '-buildvcs=false',
    '-ldflags',
    '-s -w',
    '-o',
    '/out/guard',
    './cmd/guard',
  ])
  const machine = { PATH: '/bin', CGO_ENABLED: '1', GOFLAGS: '-tags=testclock', GOAMD64: 'v4' }
  for (const platform of platforms) {
    const env = buildEnvironment(platform, machine)
    assert.equal(env.CGO_ENABLED, '0')
    assert.equal(env.GOFLAGS, '')
    assert.equal(env.GOAMD64, 'v1')
    assert.deepEqual([env.GOOS, env.GOARCH], [platform.goos, platform.goarch])
  }
})

void test('AC-28: the build runs only on exactly the Go of the toolchain line in runtime/go.mod', () => {
  const wanted = wantedGo(repoRoot)
  assert.match(wanted, /^go\d+\.\d+\.\d+$/)
  assert.doesNotThrow(() => {
    refuseOtherGo(repoRoot, `go version ${wanted} linux/amd64\n`)
  })
  for (const said of [`go version ${wanted}1 linux/amd64`, 'go version go1.26.0 linux/amd64', ''])
    assert.throws(
      () => {
        refuseOtherGo(repoRoot, said)
      },
      new RegExp(`the toolchain line of runtime/go\\.mod says ${wanted}: install ${wanted}`),
    )
  const bare = mkdtempSync(join(scratch, 'go-'))
  mkdirSync(join(bare, 'runtime'))
  writeFileSync(join(bare, 'runtime/go.mod'), 'module x\n\ngo 1.27.0\n')
  assert.throws(() => wantedGo(bare), /has no exact toolchain line/)
  assert.ok(!existsSync(join(bare, 'dist')))
})
