import { cpSync, existsSync, mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const fixture = fileURLToPath(new URL('./__fixtures__/cli-project/', import.meta.url))
const nearby = fileURLToPath(new URL('./__fixtures__/', import.meta.url))

/** A throwaway project. */
export interface Project {
  readonly root: string
  readonly drop: () => void
}

/** Every copy not yet dropped; a test that stops before its drop still leaves nothing behind. */
const undropped = new Set<string>()

process.once('exit', () => {
  for (const root of undropped) rmSync(root, { recursive: true, force: true })
})

const held = (root: string): Project => {
  undropped.add(root)
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
      undropped.delete(root)
    },
  }
}

/**
 * A copy of a fixture project inside this repository, where baori dev finds the Go runtime: the
 * small project, or the one named. Nothing a build wrote in the fixture is copied but its pins.
 */
export function repoProject(name = 'cli-project'): Project {
  const root = mkdtempSync(join(nearby, 'tmp-'))
  const built = /\.baori\/(?!pinned(?:\/|$))/u
  cpSync(join(nearby, name), root, {
    recursive: true,
    filter: (from) => !built.test(from.slice(nearby.length)),
  })
  return held(root)
}

function dependenciesOf(folder: string): string[] {
  const text = readFileSync(join(folder, 'package.json'), 'utf8')
  const { dependencies } = JSON.parse(text) as { dependencies?: Record<string, string> }
  return Object.keys(dependencies ?? {})
}

/** The files a package publishes, as its package.json lists them, so an install holds what npm would put there. */
function publishedOf(folder: string): string[] {
  const text = readFileSync(join(folder, 'package.json'), 'utf8')
  const { files } = JSON.parse(text) as { files?: string[] }
  return (files ?? []).filter((part) => existsSync(join(folder, part)))
}

/** What an install of baori holds: itself, its contract, and every package they need, as real folders. */
function install(modules: string): void {
  const baori = join(repo, 'packages/baori')
  const contract = join(repo, 'packages/contract')
  for (const part of [
    'bin',
    'dist',
    'package.json',
    'presence-helpers.json',
    'runtime-platforms.json',
    'runtime-pin.json',
    'release-key.pub',
  ]) {
    cpSync(join(baori, part), join(modules, 'baori', part), { recursive: true })
  }
  for (const part of [...publishedOf(contract), 'package.json']) {
    cpSync(join(contract, part), join(modules, '@baori/contract', part), { recursive: true })
  }
  const wanted = [...dependenciesOf(baori), ...dependenciesOf(contract), 'zod']
  const seen = new Set<string>(['@baori/contract', 'baori'])
  while (wanted.length > 0) {
    const name = wanted.pop() ?? ''
    if (seen.has(name)) continue
    seen.add(name)
    const from = join(repo, 'node_modules', name)
    cpSync(from, join(modules, name), { recursive: true, dereference: true })
    wanted.push(...dependenciesOf(from))
  }
}

/** A project outside this repository with baori installed in it, and that install's own bin. */
export function outsideProject(): Project & { readonly bin: string } {
  const root = realpathSync(mkdtempSync(join(tmpdir(), 'baori-project-')))
  cpSync(fixture, root, { recursive: true })
  install(join(root, 'node_modules'))
  return { ...held(root), bin: join(root, 'node_modules/baori/bin/baori.js') }
}
