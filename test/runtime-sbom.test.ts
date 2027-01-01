// The list of what is compiled into each shipped program: made from the program itself, the same each time, in the
// package of its platform and on the release, and a release refuses a program without it.
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { chmodSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import type { Workflow } from './ci/checks.js'
import { folder, load, packed, releaseRepo, repoRoot } from './release-kit/kit.js'
import { listFor, LISTS } from './release-kit/lists.js'

const { writeList } = await load<{ writeList: (program: string) => string }>(
  'scripts/runtime-sbom.mjs',
)
const { buildArgs, buildEnvironment } = await load<{
  buildArgs: (program: string, output: string) => string[]
  buildEnvironment: (platform: { goos: string; goarch: string }) => NodeJS.ProcessEnv
}>('scripts/runtime-binaries.mjs')
const { pack } = await load<{
  pack: (options: { root: string; out: string; binaries: string; io: object }) => unknown
}>('scripts/npm-release.mjs')
const { tarballFiles } = await load<{
  tarballFiles: (bytes: Buffer) => Map<string, { mode: number; body: Buffer }>
}>('scripts/npm-release/pack.mjs')

const PLATFORMS = ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64']

interface List {
  readonly bomFormat: string
  readonly specVersion: string
  readonly metadata: { readonly component: { readonly hashes: { readonly content: string }[] } }
  readonly components: { readonly name: string; readonly version: string; readonly purl: string }[]
}

void test('AC-148: the list of a built program is the same bytes twice and holds the modules go version -m gives', () => {
  const at = folder('built')
  for (const name of ['guard', 'deploy']) {
    const program = join(at, name)
    execFileSync('go', buildArgs(name, program), {
      cwd: join(repoRoot, 'runtime'),
      env: buildEnvironment({ goos: 'linux', goarch: 'arm64' }),
    })
    const first = readFileSync(writeList(program), 'utf8')
    assert.equal(readFileSync(writeList(program), 'utf8'), first)
    assert.doesNotMatch(first, /timestamp|serialNumber/u)
    const list = JSON.parse(first) as List
    assert.deepEqual([list.bomFormat, list.specVersion], ['CycloneDX', '1.6'])
    const own = createHash('sha256').update(readFileSync(program)).digest('hex')
    assert.equal(list.metadata.component.hashes[0]?.content, own)
    const said = execFileSync('go', ['version', '-m', program], { encoding: 'utf8' })
    const modules = [...said.matchAll(/^\tdep\t(\S+)\t(\S+)/gmu)].map(
      ([, path, version]) => `${String(path)}@${String(version)}`,
    )
    const go = /: go(\d\S+)$/mu.exec(said)?.[1] ?? 'none'
    assert.ok(name === 'deploy' || modules.length > 0, 'the guard is built from modules')
    assert.deepEqual(
      list.components.map((one) => `${one.name}@${one.version}`),
      [...modules, `stdlib@${go}`],
    )
    for (const one of list.components)
      assert.equal(one.purl, `pkg:golang/${one.name}@${one.version}`)
  }
})

const programs = (): string => {
  const binaries = folder('programs')
  for (const platform of PLATFORMS) {
    mkdirSync(join(binaries, platform))
    for (const program of ['guard', 'deploy']) {
      const file = join(binaries, platform, program)
      writeFileSync(file, `${program} of ${platform}`)
      listFor(file)
    }
  }
  return binaries
}

void test('AC-148: packaging fails when a program has no list, a broken one or the list of another program', () => {
  const io = { lockfileCurrent: () => true, pinProblems: () => [] }
  const cases: [RegExp, (binaries: string) => void][] = [
    [
      /linux-x64\/deploy\.cdx\.json is missing: build the programs again/u,
      (at) => {
        rmSync(join(at, 'linux-x64/deploy.cdx.json'))
      },
    ],
    [
      /darwin-x64\/guard\.cdx\.json is not a CycloneDX 1\.6 list/u,
      (at) => {
        writeFileSync(join(at, 'darwin-x64/guard.cdx.json'), '{"bomFormat":"CycloneDX"}')
      },
    ],
    [
      /linux-arm64\/guard\.cdx\.json is not a CycloneDX 1\.6 list/u,
      (at) => {
        writeFileSync(join(at, 'linux-arm64/guard.cdx.json'), 'half a li')
      },
    ],
    [
      /darwin-arm64\/guard\.cdx\.json is the list of another program/u,
      (at) => {
        writeFileSync(join(at, 'darwin-arm64/guard'), 'other bytes')
      },
    ],
  ]
  const root = releaseRepo()
  for (const [want, change] of cases) {
    const binaries = programs()
    change(binaries)
    const out = join(folder('out'), 'release')
    assert.throws(() => pack({ root, out, binaries, io }), want)
    assert.equal(existsSync(join(out, 'release.json')), false, 'nothing may be recorded')
  }
})

void test('AC-148: the package of each platform ships both lists, which are no programs', () => {
  const { dir, packages } = packed(releaseRepo())
  for (const platform of PLATFORMS) {
    const file = packages.find((one) => one.name === `@baori/runtime-${platform}`)?.file ?? ''
    const files = tarballFiles(readFileSync(join(dir, file)))
    for (const list of LISTS) assert.equal(files.get(list)?.mode, 0o644, `${platform} ${list}`)
  }
})

const fakes = {
  curl: `#!/bin/bash
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift ;; https:*) url="$1" ;; esac; shift; done
echo "$url" >> "$KEPT/asked.txt"
mkdir -p package
[ "$BARE" = yes ] || echo "list of $url" > package/guard.cdx.json
[ "$BARE" = yes ] || echo "list of $url" > package/deploy.cdx.json
echo '{}' > package/package.json
tar -czf "$out" package
rm -r package
`,
  gh: `#!/bin/bash
printf "%s\\n" "$@" >> "$KEPT/sent.txt"
`,
}

void test('AC-148: the release of a tag gets every list from the packages npm serves, and v0.1.1 has none', () => {
  const flow = parse(
    readFileSync(join(repoRoot, '.github/workflows/release-notes.yml'), 'utf8'),
  ) as Workflow
  const run = String(flow.jobs.notes?.steps.at(-1)?.run)
  const released = (tag: string, bare = 'no'): { kept: string; status: number | null } => {
    const kept = folder('release')
    for (const [name, text] of Object.entries(fakes)) {
      writeFileSync(join(kept, name), text)
      chmodSync(join(kept, name), 0o755)
    }
    const env = { PATH: `${kept}:/usr/bin:/bin`, KEPT: kept, BARE: bare, TAG: tag, TMPDIR: kept }
    const { status } = spawnSync('bash', ['-eo', 'pipefail', '-c', run], { env })
    return { kept, status }
  }
  const { kept, status } = released('v1.2.0')
  assert.equal(status, 0)
  assert.deepEqual(
    readFileSync(join(kept, 'asked.txt'), 'utf8').trim().split('\n'),
    PLATFORMS.map(
      (one) => `https://registry.npmjs.org/@baori/runtime-${one}/-/runtime-${one}-1.2.0.tgz`,
    ),
  )
  const lists = PLATFORMS.flatMap((one) =>
    ['deploy', 'guard'].map((program) => `./${program}-${one}.cdx.json`),
  )
  assert.deepEqual(
    readFileSync(join(kept, 'sent.txt'), 'utf8').trim().split('\n').sort(),
    ['release', 'upload', 'v1.2.0', ...lists, '--clobber'].sort(),
  )
  const older = released('v0.1.1')
  assert.equal(older.status, 0)
  assert.equal(existsSync(join(older.kept, 'asked.txt')), false)
  const bare = released('v1.2.0', 'yes')
  assert.notEqual(bare.status, 0)
  assert.equal(existsSync(join(bare.kept, 'sent.txt')), false)
})
