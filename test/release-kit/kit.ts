import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after } from 'node:test'
import { pathToFileURL } from 'node:url'

import { listFor } from './lists.js'

export const repoRoot = join(import.meta.dirname, '../..')
export const load = async <T>(path: string): Promise<T> =>
  (await import(pathToFileURL(join(repoRoot, path)).href)) as T

/** One packed package, as release.json names it. */
export interface Packed {
  readonly name: string
  readonly version: string
  readonly file: string
  readonly sha256: string
}
/** What a release needs of git, the registry and npm. */
export interface Io {
  readonly git: (args: string[]) => string
  readonly tagCommit: (tag: string) => string
  readonly onMain: () => boolean
  readonly registry: object
  readonly wait: (ms: number) => Promise<void>
  readonly publish: (args: string[]) => void
}
interface Run {
  readonly root: string
  readonly tag: string
  readonly verified: boolean
  readonly tarballs: string
  readonly record: string | undefined
  readonly io: Io
}

export const { release } = await load<{
  release: (run: Run) => Promise<{ published: string[]; skipped: string[] }>
}>('scripts/npm-release/publish.mjs')
const { pack } = await load<{
  pack: (options: { root: string; out: string; binaries: string; io: object }) => Packed[]
}>('scripts/npm-release.mjs')
const scratch = mkdtempSync(join(tmpdir(), 'baori-release-kit-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})
export const folder = (name: string): string => mkdtempSync(join(scratch, `${name}-`))

export const git = (root: string, args: string[]): string =>
  execFileSync('git', ['-C', root, '-c', 'user.name=t', '-c', 'user.email=t@t', ...args], {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  }).trim()

const ranges = (...names: string[]): object => ({
  dependencies: Object.fromEntries(names.map((name) => [name, '*'])),
})
const repository = { type: 'git', url: 'git+https://github.com/baori-ai/baori.git' }
/** The packages of a small Baori: a held contract, the signer, baori itself and create-baori. */
const manifests: Readonly<Record<string, object>> = {
  baori: {
    name: 'baori',
    license: 'MIT',
    repository,
    files: ['runtime-platforms.json'],
    ...ranges('@baori/contract', '@baori/signer'),
  },
  'create-baori': { name: 'create-baori', ...ranges('baori') },
  signer: { name: '@baori/signer', ...ranges('@baori/contract') },
  contract: { name: '@baori/contract' },
}

/** What a test changes in the small repository. */
export interface Shape {
  readonly version?: string
  readonly preLaunch?: boolean
  readonly change?: Readonly<Record<string, object>>
}

/** A git repository of the small Baori, committed on main and tagged v<version>, the contract held at 1.0.0. */
export function releaseRepo({
  version = '1.2.0',
  preLaunch = true,
  change = {},
}: Shape = {}): string {
  const root = folder('repo')
  const write = (path: string, text: string): void => {
    mkdirSync(dirname(join(root, path)), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  for (const [dir, manifest] of Object.entries(manifests)) {
    const own = dir === 'contract' && preLaunch ? '1.0.0' : version
    const all = { ...manifest, version: own, ...change[dir] }
    write(`packages/${dir}/package.json`, JSON.stringify(all))
  }
  cpSync(
    join(repoRoot, 'packages/baori/runtime-platforms.json'),
    join(root, 'packages/baori/runtime-platforms.json'),
  )
  for (const dir of ['packages/baori', 'runtime/cmd/deploy'])
    for (const file of ['runtime-pin.json', 'release-key.pub']) write(`${dir}/${file}`, '{}\n')
  write(
    'packages/contract/src/pinning/schema-versions.ts',
    `export const PRE_LAUNCH = ${String(preLaunch)} as boolean\n`,
  )
  git(root, ['init', '-q', '-b', 'main'])
  git(root, ['add', '.'])
  git(root, ['commit', '-q', '-m', 'release'])
  git(root, ['tag', `v${version}`])
  git(root, ['update-ref', 'refs/remotes/origin/main', 'HEAD'])
  return root
}

/** The sha256 of the record beside the tarballs, as the pack job gives it in its output. */
export const recordOf = (dir: string): string =>
  createHash('sha256')
    .update(readFileSync(join(dir, 'release.json')))
    .digest('hex')

/** Packs that repository as the pack job does, with small stand-ins for the programs, and gives the tarball folder. */
export function packed(root: string, word = 'program'): { dir: string; packages: Packed[] } {
  const binaries = folder('binaries')
  for (const platform of ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64']) {
    mkdirSync(join(binaries, platform))
    for (const program of ['guard', 'deploy']) {
      writeFileSync(join(binaries, platform, program), `${word} ${program} ${platform}\n`)
      listFor(join(binaries, platform, program))
    }
  }
  const dir = join(folder('out'), 'release')
  const io = { lockfileCurrent: () => true, pinProblems: () => [] }
  return { dir, packages: pack({ root, out: dir, binaries, io }) }
}
