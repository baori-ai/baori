import { execFileSync, spawnSync } from 'node:child_process'
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

/** The root of this repository. */
export const repository = join(import.meta.dirname, '..', '..')

const fixtures = join(repository, 'test', '__fixtures__')

/** What a command run in a folder gave: its exit status and everything it printed. */
export interface Ran {
  readonly status: number
  readonly text: string
}

/** Runs a command with no key, token or secret in its environment, only a path and a home. */
export function run(command: string, args: readonly string[], cwd: string): Ran {
  const env = { PATH: process.env.PATH ?? '', HOME: cwd, npm_config_cache: join(cwd, '.npm') }
  const done = spawnSync(command, args, { cwd, env, encoding: 'utf8' })
  return { status: done.status ?? 1, text: `${done.stdout}${done.stderr}` }
}

/** Packs a package folder into a folder and gives the tarball's path. */
export function packed(folder: string, into: string): string {
  mkdirSync(into, { recursive: true })
  const args = ['pack', '--ignore-scripts', '--pack-destination', into]
  const out = execFileSync('npm', args, { cwd: folder, encoding: 'utf8', stdio: 'pipe' })
  return join(into, out.trim().split('\n').at(-1) ?? '')
}

const readJson = (path: string): Record<string, Record<string, string> | undefined> =>
  JSON.parse(readFileSync(path, 'utf8')) as Record<string, Record<string, string> | undefined>

function unpackInto(tarball: string, folder: string): void {
  mkdirSync(folder, { recursive: true })
  execFileSync('tar', ['-xzf', tarball, '-C', folder, '--strip-components=1'])
}

function linkDependencies(folder: string, modules: string): void {
  const { dependencies = {} } = readJson(join(folder, 'package.json'))
  for (const name of Object.keys(dependencies).filter((one) => !one.startsWith('@baori/'))) {
    const target = join(modules, name)
    mkdirSync(dirname(target), { recursive: true })
    symlinkSync(realpathSync(join(repository, 'node_modules', name)), target)
  }
}

/**
 * A package as a stranger keeps it: the fixture copied to a fresh folder outside this repository,
 * with baori and @baori/contract installed from tarballs packed from this repository's builds and
 * their third-party dependencies linked in, so nothing resolves through the npm workspaces.
 */
export interface OutsideRepo {
  readonly root: string
  readonly folder: string
  readonly scratch: string
  readonly drop: () => void
}

/** Copies the outside fixture, its broken twin when asked, and installs baori from a packed tarball. */
export function outsideRepo(broken = false): OutsideRepo {
  const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-outside-')))
  const folder = join(scratch, 'baori-connector-notes')
  cpSync(join(fixtures, 'outside-repo'), folder, { recursive: true })
  if (broken) cpSync(join(fixtures, 'outside-repo-broken'), folder, { recursive: true })
  const modules = join(folder, 'node_modules')
  for (const [name, source] of [
    ['baori', 'packages/baori'],
    ['@baori/contract', 'packages/contract'],
  ] as const) {
    const tarball = packed(join(repository, source), join(scratch, 'packs'))
    unpackInto(tarball, join(modules, name))
    linkDependencies(join(modules, name), modules)
  }
  return {
    root: scratch,
    folder,
    scratch,
    drop: () => {
      rmSync(scratch, { recursive: true, force: true })
    },
  }
}
