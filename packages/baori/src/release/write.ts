/**
 * The release folders under .baori/ship/: <n>/ holds release n. The next number is one more than the head of the
 * release chain: the committed record .baori/last-release.json (the number and digest of the last release, kept in
 * git so every clone continues the same chain) or the highest written folder, whichever is higher. A folder appears
 * only when every file of its release is written and checked: the files go into a temporary folder that is renamed
 * to <n>/ at the end, or removed when anything fails, so the number is reused.
 */
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'

import { readRelease, type Release } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { releaseC8Previous } from '../seams/errors.js'
import { releaseInputBroken } from './release-errors.js'
import { releaseFiles } from './sign.js'

/** The last written release: its folder, its exact bytes and what they say. */
interface LastRelease {
  readonly folder: string
  readonly digest: string
  readonly release: Release
}

/**
 * Where the next release goes: its number, the digest of the release before it, and that release's folder when this
 * laptop holds it.
 */
export interface ShipState {
  readonly sequence: number
  readonly previous: string | null
  readonly last?: LastRelease
}

/** The committed record of the last release, relative to the project folder. */
const lastReleasePath = '.baori/last-release.json'

/** The head of the release chain as the committed record names it. */
interface ChainHead {
  readonly sequence: number
  readonly digest: string
}

const numbered = (dir: string): number[] => {
  try {
    return readdirSync(dir)
      .filter((name) => /^[1-9][0-9]{0,15}$/u.test(name))
      .map(Number)
  } catch {
    return []
  }
}

const bytesOf = (folder: string, sequence: number): Buffer => {
  try {
    return readFileSync(join(folder, releaseFiles.release))
  } catch {
    throw releaseC8Previous(sequence)
  }
}

const parsed = (bytes: Buffer): unknown => {
  try {
    return JSON.parse(bytes.toString('utf8'))
  } catch {
    return undefined
  }
}

const lastOf = (folder: string, sequence: number): LastRelease => {
  const bytes = bytesOf(folder, sequence)
  const read = readRelease(parsed(bytes))
  if (!read.ok)
    throw releaseInputBroken(`.baori/ship/${String(sequence - 1)}/release.json`, 'it is not C8')
  return { folder, digest: digestOf(bytes), release: read.value }
}

const isHead = (value: unknown): value is ChainHead => {
  const head = value as Partial<ChainHead> | null
  return (
    typeof head === 'object' &&
    head !== null &&
    Number.isSafeInteger(head.sequence) &&
    (head.sequence ?? 0) > 0 &&
    typeof head.digest === 'string' &&
    /^sha256:[0-9a-f]{64}$/u.test(head.digest)
  )
}

/** Reads the committed record of the last release; none when the project has not released yet. */
function headOf(file: string): ChainHead | undefined {
  if (!existsSync(file)) return undefined
  const value = parsed(readFileSync(file))
  if (!isHead(value))
    throw releaseInputBroken(lastReleasePath, 'it is not a sequence and sha256 digest')
  return { sequence: value.sequence, digest: value.digest }
}

/** Writes the committed record of the last release, so the next release on any clone continues from it. */
export function writeLastRelease(root: string, head: ChainHead): void {
  const file = join(root, lastReleasePath)
  mkdirSync(join(file, '..'), { recursive: true })
  writeFileSync(file, `${JSON.stringify({ sequence: head.sequence, digest: head.digest })}\n`)
}

/** The local state alone: the highest folder and the release in it. */
function localState(dir: string): ShipState {
  const highest = Math.max(0, ...numbered(dir))
  if (highest === 0) return { sequence: 1, previous: null }
  const sequence = highest + 1
  const last = lastOf(join(dir, String(highest)), sequence)
  return { sequence, previous: last.digest, last }
}

/**
 * Reads the head of the release chain: the next number and the release before it. The committed record wins when it
 * is ahead of this laptop's folders (a teammate released since), and a record and folder of the same number with
 * different digests is a fork, refused.
 */
export function shipStateOf(dir: string, root: string): ShipState {
  const local = localState(dir)
  const head = headOf(join(root, lastReleasePath))
  if (head === undefined || head.sequence < local.sequence - 1) return local
  if (head.sequence > local.sequence - 1)
    return { sequence: head.sequence + 1, previous: head.digest }
  if (head.digest !== local.previous)
    throw releaseInputBroken(
      lastReleasePath,
      `it names release ${String(head.sequence)} with another digest than .baori/ship/${String(head.sequence)} holds, so two releases share that number; keep the one Egret has and remove the other folder`,
    )
  return local
}

/** The files of one release, by name, and the check they pass before the folder takes its number. */
export interface Writing {
  readonly sequence: number
  readonly files: Readonly<Record<string, Uint8Array>>
  readonly check: (folder: string) => Promise<void>
}

/** Writes the files into a temporary folder, checks them, and renames the folder to its number. */
export async function writeRelease(dir: string, writing: Writing): Promise<string> {
  mkdirSync(dir, { recursive: true })
  const temp = mkdtempSync(join(dir, '.writing-'))
  try {
    for (const [name, bytes] of Object.entries(writing.files)) {
      writeFileSync(join(temp, name), bytes, { flag: 'wx' })
    }
    await writing.check(temp)
    const folder = join(dir, String(writing.sequence))
    if (existsSync(folder)) throw releaseC8Previous(writing.sequence + 1)
    renameSync(temp, folder)
    return folder
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
}
