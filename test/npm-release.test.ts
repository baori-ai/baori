import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { pathToFileURL } from 'node:url'

interface Io {
  git: (args: string[]) => string
  tagCommit: (tag: string) => string
  lockfileCurrent: () => boolean
  isPublished: (name: string, version: string) => boolean
  publish: (dir: string) => void
}
interface Release {
  releasePackages: (root: string) => { manifest: { version: string } }[]
  refusePackages: (packages: unknown[], tag: string, preLaunch: boolean) => void
  dryRun: (options: {
    root: string
    io: { dryRun: (dir: string) => void; packedFiles: (dir: string) => string[] }
  }) => { packed: string[] }
  release: (options: { root: string; tag: string; verified: boolean; io: Io }) => {
    published: string[]
    skipped: string[]
  }
}

const repoRoot = join(import.meta.dirname, '..')
const { release, dryRun, releasePackages, refusePackages } = (await import(
  pathToFileURL(join(repoRoot, 'scripts/npm-release.mjs')).href
)) as Release

const made: string[] = []
after(() => {
  for (const dir of made) rmSync(dir, { recursive: true, force: true })
})

const git = (root: string, args: string[]): string =>
  execFileSync('git', ['-C', root, ...args], { encoding: 'utf8' }).trim()

/** A real git repository with three public packages: core, mid (needs core) and leaf (needs mid and core). */
const repo = (overrides: Record<string, Record<string, unknown>> = {}): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-release-'))
  made.push(root)
  const manifests: Record<string, Record<string, unknown>> = {
    leaf: { name: '@x/leaf', version: '1.2.0', dependencies: { '@x/mid': '*', '@x/core': '*' } },
    mid: { name: '@x/mid', version: '1.2.0', dependencies: { '@x/core': '*' } },
    core: { name: '@x/core', version: '1.2.0' },
  }
  for (const [dir, manifest] of Object.entries(manifests)) {
    mkdirSync(join(root, 'packages', dir), { recursive: true })
    writeFileSync(
      join(root, 'packages', dir, 'package.json'),
      JSON.stringify({ ...manifest, ...overrides[dir] }),
    )
  }
  git(root, ['init', '-q'])
  git(root, ['-c', 'user.name=t', '-c', 'user.email=t@t', 'add', '.'])
  git(root, ['-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-q', '-m', 'release'])
  git(root, ['tag', 'v1.2.0'])
  return root
}

const fake = (root: string, options: { published?: string[]; lock?: boolean } = {}) => {
  const calls: string[] = []
  const registry = new Set(options.published ?? [])
  const io: Io = {
    git: (args) => git(root, args),
    tagCommit: (tag) => {
      try {
        return git(root, ['rev-list', '-n', '1', `refs/tags/${tag}`])
      } catch {
        return ''
      }
    },
    lockfileCurrent: () => options.lock ?? true,
    isPublished: (name, version) => registry.has(`${name}@${version}`),
    publish: (dir) => {
      calls.push(dir)
      const manifest = JSON.parse(readFileSync(join(root, dir, 'package.json'), 'utf8')) as {
        name: string
        version: string
      }
      registry.add(`${manifest.name}@${manifest.version}`)
    },
  }
  return { io, calls }
}

// @obligation AC-59 N-a
void test('N-a AC-59: every refusal publishes nothing', () => {
  const dirty = repo()
  writeFileSync(join(dirty, 'stray.txt'), 'x')

  const moved = repo()
  writeFileSync(join(moved, 'next.txt'), 'x')
  git(moved, ['add', '.'])
  git(moved, ['-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-q', '-m', 'after the tag'])

  const cases: {
    name: string
    root: string
    tag: string
    verified: boolean
    lock: boolean
    message: RegExp
  }[] = [
    {
      name: 'dirty tree',
      root: dirty,
      tag: 'v1.2.0',
      verified: true,
      lock: true,
      message: /uncommitted changes/,
    },
    {
      name: 'tag not at HEAD',
      root: moved,
      tag: 'v1.2.0',
      verified: true,
      lock: true,
      message: /not at HEAD/,
    },
    {
      name: 'tag not matching',
      root: repo({ mid: { version: '1.3.0' } }),
      tag: 'v1.2.0',
      verified: true,
      lock: true,
      message: /does not match the version of @x\/mid@1\.3\.0/,
    },
    {
      name: 'still private',
      root: repo({ core: { private: true } }),
      tag: 'v1.2.0',
      verified: true,
      lock: true,
      message: /@x\/core is still private/,
    },
    {
      name: 'stale lockfile',
      root: repo(),
      tag: 'v1.2.0',
      verified: true,
      lock: false,
      message: /package-lock\.json is out of date/,
    },
    {
      name: 'verify not passed',
      root: repo(),
      tag: 'v1.2.0',
      verified: false,
      lock: true,
      message: /verify job has not passed/,
    },
    {
      name: 'tag is not a version',
      root: repo(),
      tag: 'release-1',
      verified: true,
      lock: true,
      message: /not v<version>/,
    },
  ]
  for (const one of cases) {
    const { io, calls } = fake(one.root, { lock: one.lock })
    assert.throws(
      () => release({ root: one.root, tag: one.tag, verified: one.verified, io }),
      one.message,
      one.name,
    )
    assert.deepEqual(calls, [], `${one.name} published something`)
  }
})

// @obligation AC-60 N-b
void test('N-b AC-60: publish in order, re-run is clean', () => {
  const root = repo()
  const { io, calls } = fake(root, { published: ['@x/mid@1.2.0'] })
  const first = release({ root, tag: 'v1.2.0', verified: true, io })
  assert.deepEqual(calls, ['packages/core', 'packages/leaf'])
  assert.deepEqual(first.published, ['@x/core@1.2.0', '@x/leaf@1.2.0'])
  assert.deepEqual(first.skipped, ['@x/mid@1.2.0'])
  const second = release({ root, tag: 'v1.2.0', verified: true, io })
  assert.deepEqual(second.published, [])
  assert.equal(calls.length, 2)
})

// @obligation AC-60 N-b
void test('AC-60: a package is published after every package it depends on', () => {
  const root = repo()
  const { io, calls } = fake(root)
  release({ root, tag: 'v1.2.0', verified: true, io })
  assert.deepEqual(calls, ['packages/core', 'packages/mid', 'packages/leaf'])
})

// @obligation AC-59 N-a
void test('AC-59: the real publish call asks for provenance and public access and the script reads no token', async () => {
  const { readFileSync } = await import('node:fs')
  const io = readFileSync(join(repoRoot, 'scripts/npm-release/io.mjs'), 'utf8')
  assert.match(io, /\['publish', '--provenance', '--access', 'public'\]/)
  for (const file of ['scripts/npm-release.mjs', 'scripts/npm-release/io.mjs']) {
    assert.doesNotMatch(
      readFileSync(join(repoRoot, file), 'utf8'),
      /NPM_TOKEN|NODE_AUTH_TOKEN|_authToken/,
    )
  }
})

// @obligation AC-801
void test('AC-801 (A-02): the root build builds create-baori after baori, and create-baori has a prepack', () => {
  const rootManifest = JSON.parse(readFileSync(join(repoRoot, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
  const steps = (rootManifest.scripts.build ?? '').split(' && ')
  const at = (name: string): number => steps.indexOf(`npm run build --workspace packages/${name}`)
  assert.ok(at('create-baori') > at('baori') && at('baori') >= 0, steps.join(' | '))
  const create = JSON.parse(
    readFileSync(join(repoRoot, 'packages/create-baori/package.json'), 'utf8'),
  ) as { scripts: Record<string, string> }
  assert.match(create.scripts.prepack ?? '', /tsc/)
})

// @obligation AC-801
void test('AC-801 (A-02): the dry run fails when a packed tarball lacks its main or bin target, and passes when both are there', () => {
  const root = repo({
    leaf: { main: './dist/index.js', bin: { leaf: './bin/leaf.js' } },
  })
  const files = (list: string[]) => ({
    dryRun: () => undefined,
    packedFiles: () => list,
  })
  assert.throws(
    () => dryRun({ root, io: files(['package.json', 'bin/leaf.js']) }),
    /@x\/leaf@1\.2\.0 would ship without dist\/index\.js/,
  )
  const core = repo({
    core: { main: './dist/index.js' },
    leaf: { bin: './bin/leaf.js' },
  })
  assert.throws(
    () => dryRun({ root: core, io: files(['package.json']) }),
    /would ship without dist\/index\.js/,
  )
  const both = dryRun({
    root,
    io: files(['package.json', 'dist/index.js', 'bin/leaf.js']),
  })
  assert.equal(both.packed.length, 3)
})

void test('every package the release publishes carries one version, so one tag can publish them all', () => {
  const packages = releasePackages(repoRoot)
  const versions = new Set(packages.map((one) => one.manifest.version))
  assert.equal(
    versions.size,
    1,
    `released packages carry ${[...versions].join(', ')}: set every one to the version you will tag`,
  )
  const version = [...versions].join('')
  assert.doesNotThrow(() => {
    refusePackages(packages, `v${version}`, true)
  })
})
