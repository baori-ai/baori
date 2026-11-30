import { lstat, readdir, readFile, realpath } from 'node:fs/promises'
import { join, sep } from 'node:path'

/** The biggest Paqad file the band reads. A bigger one reads as unknown, never as a stall. */
const MAX_BYTES: number = 2 * 1024 * 1024

export type FileRead =
  | { readonly status: 'ok'; readonly text: string }
  | { readonly status: 'none' }
  | { readonly status: 'unknown' }

const missing = (error: unknown): boolean => {
  const code = (error as { code?: unknown } | null)?.code
  return code === 'ENOENT' || code === 'ENOTDIR'
}

/** A name holding .tmp is a file Paqad is still writing: never read (READER-RULES 2). */
const isTemporary = (name: string): boolean => name.includes('.tmp')

/** The real folder of the project's .paqad, or null when there is none or it leads out of the project. */
async function paqadBase(root: string): Promise<string | null> {
  try {
    const base = await realpath(join(root, '.paqad'))
    return base.startsWith((await realpath(root)) + sep) ? base : null
  } catch {
    return null
  }
}

const within = (base: string, path: string): boolean => path.startsWith(base + sep)

/** Reads one file under the root .paqad/. A link that leaves .paqad/ or a file over the bound is unknown. */
export async function readPaqadFile(root: string, ...parts: string[]): Promise<FileRead> {
  const base = await paqadBase(root)
  if (base === null || parts.some(isTemporary)) return { status: 'none' }
  const path = join(root, '.paqad', ...parts)
  try {
    const real = await realpath(path)
    if (!within(base, real)) return { status: 'unknown' }
    const info = await lstat(real)
    if (!info.isFile() || info.size > MAX_BYTES) return { status: 'unknown' }
    return { status: 'ok', text: await readFile(real, 'utf8') }
  } catch (error) {
    return missing(error) ? { status: 'none' } : { status: 'unknown' }
  }
}

/** The names in one folder under .paqad/, with .tmp names left out. A folder that leaves .paqad/ lists nothing. */
export async function listPaqadNames(root: string, ...parts: string[]): Promise<readonly string[]> {
  const base = await paqadBase(root)
  if (base === null) return []
  try {
    const real = await realpath(join(root, '.paqad', ...parts))
    if (!within(base, real)) return []
    return (await readdir(real)).filter((name) => !isTemporary(name))
  } catch {
    return []
  }
}
