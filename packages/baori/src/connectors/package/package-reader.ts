import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'

/** A package.json as far as the build reads it: what it depends on and its baori block. */
export interface Manifest {
  readonly dependencies?: Readonly<Record<string, string>>
  readonly devDependencies?: Readonly<Record<string, string>>
  readonly baori?: unknown
}

/** A package.json read as data. One that is missing or broken is an empty one. */
export function manifestAt(file: string): Manifest {
  try {
    const manifest: unknown = JSON.parse(readFileSync(file, 'utf8'))
    return typeof manifest === 'object' && manifest !== null ? manifest : {}
  } catch {
    return {}
  }
}

/** The names of the packages a project depends on, sorted. */
export function dependencyNames(root: string): string[] {
  const own = manifestAt(join(root, 'package.json'))
  return Object.keys({ ...own.dependencies, ...own.devDependencies }).sort()
}

/** A dependency of a project as found on disk: its folder and its package.json, read as data. */
export interface Installed {
  readonly name: string
  readonly folder: string
  readonly manifest: Manifest
}

/**
 * One dependency of a project, found the way Node finds it and read from its package.json only.
 * Nothing in the package is imported or run. A dependency that is not installed is nothing.
 */
export function installed(root: string, name: string): Installed | undefined {
  try {
    const file = createRequire(join(root, 'package.json')).resolve(`${name}/package.json`)
    return { name, folder: dirname(file), manifest: manifestAt(file) }
  } catch {
    return undefined
  }
}
