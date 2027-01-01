// The guard and deploy programs on their way from the build jobs to the pack job: each build gives the sha256 of its two
// programs and of the list of each as an output of its own, and the pack refuses any other file, or a build that gave
// none, before it packs.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import type { Workflow } from './ci/checks.js'
import { folder, load, releaseRepo, repoRoot } from './release-kit/kit.js'
import { listFor } from './release-kit/lists.js'

const { outputLines } = await load<{ outputLines: (files: readonly string[]) => string }>(
  'scripts/runtime-binaries.mjs',
)
const { pack } = await load<{
  pack: (options: {
    root: string
    out: string
    binaries: string
    tag?: string
    built?: string | undefined
    io: object
  }) => { name: string }[]
}>('scripts/npm-release.mjs')

const PLATFORMS = ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64']
const PROGRAMS = ['guard', 'deploy']
const io = { lockfileCurrent: () => true, pinProblems: () => [] }
const root = releaseRepo()

/** The programs as the four build jobs hand them on, with the outputs those jobs give, as toJSON writes them. */
const builds = (): { binaries: string; outputs: Record<string, string> } => {
  const binaries = folder('programs')
  const files = PLATFORMS.flatMap((platform) => {
    mkdirSync(join(binaries, platform))
    const programs = PROGRAMS.map((program) => {
      const file = join(binaries, platform, program)
      writeFileSync(file, `${program} of ${platform}`)
      return file
    })
    return [...programs, ...programs.map(listFor)]
  })
  const lines = outputLines(files).trim().split('\n')
  const outputs: Record<string, string> = {}
  for (const line of lines) outputs[line.split('=')[0] ?? ''] = line.split('=')[1] ?? ''
  return { binaries, outputs }
}

const packed = (binaries: string, built: string | undefined, tag?: string) => {
  const out = join(folder('packed'), 'release')
  const run = () => pack({ root, out, binaries, built, io, ...(tag === undefined ? {} : { tag }) })
  return { out, run }
}

void test('AC-25: each platform gives one output, the sha256 of its guard and of its deploy program', () => {
  const { outputs } = builds()
  assert.deepEqual(Object.keys(outputs), PLATFORMS)
  const sha256 = (text: string): string => createHash('sha256').update(text).digest('hex')
  const [guard, deploy, ...lists] = outputs['linux-x64']?.split(' ') ?? []
  assert.deepEqual([guard, deploy], [sha256('guard of linux-x64'), sha256('deploy of linux-x64')])
  assert.equal(lists.length, 2, 'the list of each program has its sha256 too')
})

void test('AC-25: the programs the builds made are packed, with and without a tag', () => {
  const { binaries, outputs } = builds()
  for (const tag of ['v1.2.0', undefined])
    assert.equal(packed(binaries, JSON.stringify(outputs), tag).run().length, 8)
})

void test('AC-25: a program swapped, cut out or exchanged with its neighbour stops the pack and names the platform', () => {
  const changes: [RegExp, (binaries: string) => void][] = [
    [
      /the guard has another sha256 for linux-arm64/,
      (at) => {
        writeFileSync(join(at, 'linux-arm64/guard'), 'planted')
      },
    ],
    [
      /the deploy has another sha256 for darwin-x64/,
      (at) => {
        writeFileSync(join(at, 'darwin-x64/deploy'), readFileSync(join(at, 'linux-x64/deploy')))
      },
    ],
    [
      /the deploy is missing for linux-x64/,
      (at) => {
        rmSync(join(at, 'linux-x64/deploy'))
      },
    ],
  ]
  for (const [want, change] of changes) {
    const { binaries, outputs } = builds()
    change(binaries)
    const { out, run } = packed(binaries, JSON.stringify(outputs))
    assert.throws(run, want)
    assert.equal(existsSync(out), false, 'nothing may be packed')
  }
})

void test('AC-25: a build that gave no sha256, or half of one, stops the pack, and a release never packs without', () => {
  const { binaries, outputs } = builds()
  const half = outputs['linux-x64']?.split(' ')[0] ?? ''
  for (const given of [undefined, '', half, 'x'.repeat(129)]) {
    const { out, run } = packed(binaries, JSON.stringify({ ...outputs, 'linux-x64': given }))
    assert.throws(run, /the build job gave no sha256 of both programs .* for linux-x64/, given)
    assert.equal(existsSync(out), false)
  }
  for (const built of [undefined, '', '{}'])
    assert.throws(packed(binaries, built, 'v1.2.0').run, /gave no sha256 .* for darwin-arm64/)
})

void test('AC-25: the pack command takes the outputs from its environment', () => {
  const args = ['--pack', '--binaries', builds().binaries, '--out', join(folder('cli'), 'out')]
  const ran = spawnSync(process.execPath, [join(repoRoot, 'scripts/npm-release.mjs'), ...args], {
    cwd: repoRoot,
    encoding: 'utf8',
    env: { ...process.env, BAORI_RUNTIME_SHA256: '{}' },
  })
  assert.equal(ran.status, 1)
  assert.match(ran.stderr, /npm-release: the build job gave no sha256 .* for darwin-arm64/)
})

for (const file of ['npm-release.yml', 'checks.yml'])
  void test(`AC-25: in ${file} each build leg has its own output and the pack takes them all`, () => {
    const text = readFileSync(join(repoRoot, '.github/workflows', file), 'utf8')
    const { jobs } = parse(text) as Workflow
    const { 'runtime-binaries': build, pack: taker } = jobs
    assert.ok(build !== undefined && taker !== undefined)
    assert.deepEqual(build.strategy?.matrix?.platform, PLATFORMS)
    assert.deepEqual(
      build.outputs,
      Object.fromEntries(PLATFORMS.map((one) => [one, `\${{ steps.build.outputs.${one} }}`])),
    )
    const built = build.steps.filter((step) => step.id === 'build').map((step) => step.run)
    assert.match(built.join(), /runtime-binaries/)
    const step = taker.steps.find((one) => /--pack|--only pack /.test(String(one.run)))
    assert.deepEqual(step?.env, {
      BAORI_RUNTIME_SHA256: '${{ toJSON(needs.runtime-binaries.outputs) }}',
    })
    assert.ok([taker.needs].flat().includes('runtime-binaries'))
  })
