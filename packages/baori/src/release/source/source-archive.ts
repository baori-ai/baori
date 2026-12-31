/**
 * The source target of a release: source.tar.zst, a deterministic ustar of the files git tracks, compressed with zstd
 * from node:zlib, and the digest of the exact lockfile. The real case, every .env file and everything under .baori/
 * except the pinned folder never enter the archive, even when git tracks them.
 */
import { lstatSync, readFileSync, readlinkSync, type Stats } from 'node:fs'
import { basename, join } from 'node:path'
import { zstdCompressSync } from 'node:zlib'

import { digestOf } from '@baori/contract/signing'

import { BuildError } from '../../errors/BuildError.js'
import { releaseNoLockfile } from '../release-errors.js'
import type { Git } from './git.js'
import { tarOf, type TarEntry } from './tar.js'

/** The lockfiles a source release may name, in the order they are looked for. */
const lockfiles: readonly string[] = [
  'package-lock.json',
  'npm-shrinkwrap.json',
  'pnpm-lock.yaml',
  'yarn.lock',
  'bun.lock',
]

/** The archive bytes and what source_build says of them. */
export interface SourceArchive {
  readonly bytes: Uint8Array
  readonly digest: string
  readonly lockfileDigest: string
}

/** Whether a tracked path stays out of the archive: the real cases, .env files and .baori/ outside pinned/. */
export function isKeptOut(path: string): boolean {
  const name = basename(path)
  if (name === '.env' || name.startsWith('.env.')) return true
  return path.startsWith('.baori/') && !path.startsWith('.baori/pinned/')
}

const statOf = (file: string): Stats | undefined => {
  try {
    return lstatSync(file)
  } catch {
    return undefined
  }
}

const entryOf = (root: string, path: string): TarEntry | undefined => {
  const file = join(root, path)
  const stat = statOf(file)
  if (stat === undefined) return undefined
  if (stat.isSymbolicLink()) return { path, mode: 0o777, link: readlinkSync(file) }
  if (!stat.isFile()) return undefined
  return { path, mode: (stat.mode & 0o111) === 0 ? 0o644 : 0o755, bytes: readFileSync(file) }
}

const byBytes = (a: string, b: string): number => Buffer.compare(Buffer.from(a), Buffer.from(b))

/** The refusal of a build, a release or a deploy while git tracks a real case: the path and the fix, in plain words. */
function casesTracked(path: string): BuildError {
  return new BuildError(
    'release-input-broken',
    `${path} is tracked by git, and the real cases under .baori/cases/ never leave your machine. Run git rm --cached ${path}, commit, then run the command again.`,
  )
}

/** Refuses a project whose git tracks a path under .baori/cases/. A build, a release and a deploy all stop here (AC-1806). */
export function refuseTrackedCases(git: Git): void {
  const tracked = git.files().find((path) => path.startsWith('.baori/cases/'))
  if (tracked !== undefined) throw casesTracked(tracked)
}

/** Archives the tracked files of the project and digests its lockfile. Refuses a project with no lockfile. */
export function sourceArchiveOf(root: string, git: Git): SourceArchive {
  refuseTrackedCases(git)
  const paths = git
    .files()
    .filter((path) => !isKeptOut(path))
    .sort(byBytes)
  const lockfile = lockfiles.find((name) => paths.includes(name))
  const entries = paths.flatMap((path) => entryOf(root, path) ?? [])
  const locked = entries.find((entry) => entry.path === lockfile && entry.bytes !== undefined)
  if (locked?.bytes === undefined) throw releaseNoLockfile()
  const bytes = new Uint8Array(zstdCompressSync(tarOf(entries)))
  return { bytes, digest: digestOf(bytes), lockfileDigest: digestOf(locked.bytes) }
}
