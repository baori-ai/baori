#!/usr/bin/env node
// Builds the guard and the deploy program for every platform of packages/baori/runtime-platforms.json, on one machine,
// into <out>/<os>-<cpu>/, with the list of what is compiled into each beside it. The same commit gives the same bytes
// in any folder (FR-35): no C library, no paths, no git stamp, no build tag, and exactly the Go version of the toolchain
// line in runtime/go.mod.
// Flags: --out <folder> (dist/runtime-binaries by default) and --only <os>-<cpu> for one platform. --twice builds that
// platform two times, in two new folders with an empty build cache each, and fails when the bytes differ. In a GitHub
// job the sha256 of each platform's programs and lists is also a step output named <os>-<cpu>, which the pack job checks.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  appendFileSync,
  chmodSync,
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { PLATFORMS_FILE, platformId, platformsOf, PROGRAMS } from './npm-release/platforms.mjs'
import { writeList } from './runtime-sbom.mjs'

/** The arguments of one release build. No test tag can be added here: the shipped programs have none. */
export const buildArgs = (program, output) => [
  'build',
  '-trimpath',
  '-buildvcs=false',
  '-ldflags',
  '-s -w',
  '-o',
  output,
  `./cmd/${program}`,
]

/** The environment of one release build: cgo off, the platform, and no flag taken from the machine. */
export const buildEnvironment = ({ goos, goarch }, env = process.env) => ({
  ...env,
  CGO_ENABLED: '0',
  GOOS: goos,
  GOARCH: goarch,
  GOFLAGS: '',
  GOEXPERIMENT: '',
  GOAMD64: 'v1',
  GOARM64: 'v8.0',
})

/** The exact Go version runtime/go.mod names in its toolchain line, such as go1.27.4. */
export const wantedGo = (root) => {
  const text = readFileSync(join(root, 'runtime/go.mod'), 'utf8')
  const wanted = /^toolchain (go\d+\.\d+\.\d+)$/m.exec(text)?.[1]
  if (wanted === undefined) {
    throw new Error(
      'runtime/go.mod has no exact toolchain line: add one such as "toolchain go1.27.4", so every build uses one Go.',
    )
  }
  return wanted
}

/** Refuses a Go that is not exactly the toolchain line's: another Go gives other bytes. */
export const refuseOtherGo = (root, said) => {
  const wanted = wantedGo(root)
  const found = /^go version (\S+) /.exec(said)?.[1] ?? 'an unknown version'
  if (found !== wanted) {
    throw new Error(
      `Go is ${found}, but the toolchain line of runtime/go.mod says ${wanted}: install ${wanted} and build again.`,
    )
  }
}

/** Builds both programs for each platform into `out`, makes the list of each and gives the files made, lists last. */
export const buildBinaries = ({ root, out, only, env = process.env }) => {
  const cwd = join(root, 'runtime')
  refuseOtherGo(root, execFileSync('go', ['version'], { cwd, encoding: 'utf8' }))
  const platforms = platformsOf(root).filter(
    (one) => only === undefined || platformId(one) === only,
  )
  if (platforms.length === 0) {
    throw new Error(`${only} is not a platform of packages/baori/runtime-platforms.json.`)
  }
  return platforms.flatMap((platform) => {
    const folder = join(out, platformId(platform))
    mkdirSync(folder, { recursive: true })
    const programs = PROGRAMS.map((program) => {
      const file = join(folder, program)
      execFileSync('go', buildArgs(program, file), {
        cwd,
        env: buildEnvironment(platform, env),
        stdio: ['ignore', 'inherit', 'inherit'],
      })
      chmodSync(file, 0o755)
      return file
    })
    return [...programs, ...programs.map(writeList)]
  })
}

const sha256 = (file) => createHash('sha256').update(readFileSync(file)).digest('hex')

/** The sha256 of each program, built from a copy of the source in a new folder with its own empty build cache. */
const builtElsewhere = ({ root, only, at }) => {
  const copy = join(at, 'source')
  cpSync(join(root, 'runtime'), join(copy, 'runtime'), { recursive: true })
  mkdirSync(join(copy, 'packages/baori'), { recursive: true })
  cpSync(join(root, PLATFORMS_FILE), join(copy, PLATFORMS_FILE))
  const env = { ...process.env, GOCACHE: join(at, 'cache') }
  return buildBinaries({ root: copy, out: join(at, 'out'), only, env }).map(sha256)
}

/** Builds one platform twice, each time in a new folder with an empty cache, and refuses two that differ. */
export const buildTwice = ({ root, only }) => {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-binaries-'))
  try {
    const [first, second] = ['one', 'the-other/deeper'].map((name) => {
      const at = join(scratch, name)
      mkdirSync(at, { recursive: true })
      return builtElsewhere({ root, only, at })
    })
    if (first.join() !== second.join()) {
      throw new Error(
        `two builds of ${only} gave other bytes (${first.join(' ')} and ${second.join(' ')}): a rerun of a release could not match the packages already on npm.`,
      )
    }
    return first
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}

/** One output line per platform: <os>-<cpu>=<the sha256 of the guard, of the deploy program and of the list of each>. */
export const outputLines = (files) => {
  const digests = new Map()
  for (const file of files) {
    const platform = basename(dirname(file))
    digests.set(platform, [...(digests.get(platform) ?? []), sha256(file)])
  }
  return [...digests].map(([platform, all]) => `${platform}=${all.join(' ')}\n`).join('')
}

const build = (options) => {
  const files = buildBinaries(options)
  const { GITHUB_OUTPUT } = process.env
  if (GITHUB_OUTPUT !== undefined) appendFileSync(GITHUB_OUTPUT, outputLines(files))
  return files
}

const option = (name) => {
  const at = process.argv.indexOf(name)
  return at === -1 ? undefined : process.argv[at + 1]
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  try {
    const root = join(import.meta.dirname, '..')
    const out = resolve(option('--out') ?? join(root, 'dist/runtime-binaries'))
    const only = option('--only')
    const said = process.argv.includes('--twice')
      ? buildTwice({ root, only: only ?? 'linux-x64' })
      : build({ root, out, only })
    process.stdout.write(`${said.join('\n')}\n`)
  } catch (error) {
    process.stderr.write(`runtime-binaries: ${error.message}\n`)
    process.exit(1)
  }
}
