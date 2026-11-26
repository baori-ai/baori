/**
 * The release folders under .baori/ship/: <n>/ holds release n. The next number is one more than the highest written
 * folder, and a folder appears only when every file of its release is written and checked: the files go into a
 * temporary folder that is renamed to <n>/ at the end, or removed when anything fails, so the number is reused.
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
export interface LastRelease {
  readonly folder: string
  readonly digest: string
  readonly release: Release
}

/** Where the next release goes: its number and the release before it, if any. */
export interface ShipState {
  readonly sequence: number
  readonly last?: LastRelease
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

/** Reads the ship folder: the next release number and the release before it. */
export function shipStateOf(dir: string): ShipState {
  const highest = Math.max(0, ...numbered(dir))
  if (highest === 0) return { sequence: 1 }
  const sequence = highest + 1
  return { sequence, last: lastOf(join(dir, String(highest)), sequence) }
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
