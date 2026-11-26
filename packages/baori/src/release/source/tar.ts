/**
 * A deterministic ustar archive: entries in the order given, every time stamp 0, owner and group 0 with no names, so
 * the same files always give the same bytes and the same digest.
 */
import { releaseInputBroken } from '../release-errors.js'

/** One archive entry: a regular file with its bytes, or a symbolic link with its target. */
export interface TarEntry {
  readonly path: string
  readonly mode: number
  readonly bytes?: Uint8Array
  readonly link?: string
}

const BLOCK = 512
const NAME = 100
const PREFIX = 155

const octal = (value: number, width: number): string =>
  `${value.toString(8).padStart(width - 1, '0')}\0`

const fits = (text: string, most: number): boolean => Buffer.byteLength(text) <= most

const tooLong = (path: string): Error =>
  releaseInputBroken(path, 'its path or link is longer than a source archive holds')

/** Splits a path into the ustar prefix and name, or refuses a path no split fits. */
const namesOf = (path: string): { name: string; prefix: string } => {
  if (fits(path, NAME)) return { name: path, prefix: '' }
  for (let at = path.indexOf('/'); at > 0; at = path.indexOf('/', at + 1)) {
    const prefix = path.slice(0, at)
    const name = path.slice(at + 1)
    if (fits(prefix, PREFIX) && fits(name, NAME)) return { name, prefix }
  }
  throw tooLong(path)
}

const headerOf = (entry: TarEntry, size: number): Buffer => {
  const header = Buffer.alloc(BLOCK)
  const { name, prefix } = namesOf(entry.path)
  if (entry.link !== undefined && !fits(entry.link, NAME)) throw tooLong(entry.path)
  header.write(name, 0)
  header.write(octal(entry.mode, 8), 100)
  header.write(octal(0, 8), 108)
  header.write(octal(0, 8), 116)
  header.write(octal(size, 12), 124)
  header.write(octal(0, 12), 136)
  header.write(' '.repeat(8), 148)
  header.write(entry.link === undefined ? '0' : '2', 156)
  if (entry.link !== undefined) header.write(entry.link, 157)
  header.write('ustar\u000000', 257)
  header.write(prefix, 345)
  const sum = header.reduce((total, byte) => total + byte, 0)
  header.write(`${sum.toString(8).padStart(6, '0')}\0 `, 148)
  return header
}

const padding = (size: number): Buffer => Buffer.alloc((BLOCK - (size % BLOCK)) % BLOCK)

/** Writes the entries as one ustar archive ending in two empty blocks. */
export function tarOf(entries: readonly TarEntry[]): Buffer {
  const parts = entries.flatMap((entry) => {
    const bytes =
      entry.link === undefined ? Buffer.from(entry.bytes ?? new Uint8Array()) : undefined
    const size = bytes?.length ?? 0
    return [headerOf(entry, size), ...(bytes === undefined ? [] : [bytes, padding(size)])]
  })
  return Buffer.concat([...parts, Buffer.alloc(BLOCK * 2)])
}
