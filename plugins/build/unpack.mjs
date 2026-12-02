// Unpacks and inspects the Paqad npm tarball for the plugin build: its integrity, its entries and the engines it
// may not carry. Every entry is listed and checked first, in Node, from the tar headers themselves; only a tarball
// of plain files and folders under package/ is handed to the system tar. Unpacking runs nothing in the package and
// installs nothing; the one package module the build runs later is the Codex hooks builder (codex-builder.mjs), in a child
// process with a minimal environment.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, join } from 'node:path'
import { gunzipSync } from 'node:zlib'
import { readJson, refuse } from './common.mjs'

const BLOCK = 512
const FILE_TYPES = new Set(['0', '\0', '7'])
const FOLDER = '5'
const LINK_TYPES = { 1: 'a hard link', 2: 'a symlink' }

const text = (block, start, length) => {
  const field = block.subarray(start, start + length)
  const end = field.indexOf(0)
  return field.subarray(0, end === -1 ? length : end).toString('utf8')
}

function sizeOf(block) {
  const field = block.subarray(124, 136)
  if ((field[0] & 0x80) === 0) return Number.parseInt(text(block, 124, 12).trim() || '0', 8)
  return field.subarray(1).reduce((total, byte) => total * 256 + byte, field[0] & 0x7f)
}

/** The records of a pax header: "<length> <key>=<value>\n" each. */
function paxRecords(body) {
  const records = {}
  let at = 0
  while (at < body.length) {
    const space = body.indexOf(0x20, at)
    const length = Number.parseInt(body.subarray(at, space).toString('utf8'), 10)
    if (space === -1 || !Number.isInteger(length) || length <= 0) break
    const record = body.subarray(space + 1, at + length - 1).toString('utf8')
    const equals = record.indexOf('=')
    if (equals > 0) records[record.slice(0, equals)] = record.slice(equals + 1)
    at += length
  }
  return records
}

function nameOf(block) {
  const name = text(block, 0, 100)
  const prefix = text(block, 257, 6).startsWith('ustar') ? text(block, 345, 155) : ''
  return prefix === '' ? name : `${prefix}/${name}`
}

/** Every entry of an uncompressed tar: its path as tar will write it and its type flag. */
export function tarEntries(bytes) {
  const entries = []
  let global = {}
  let next = {}
  let at = 0
  while (at + BLOCK <= bytes.length) {
    const block = bytes.subarray(at, at + BLOCK)
    if (block.every((byte) => byte === 0)) break
    const type = String.fromCharCode(block[156])
    const size = sizeOf(block)
    const body = bytes.subarray(at + BLOCK, at + BLOCK + size)
    at += BLOCK + Math.ceil(size / BLOCK) * BLOCK
    if (type === 'x') next = { ...next, ...paxRecords(body) }
    else if (type === 'g') global = { ...global, ...paxRecords(body) }
    else if (type === 'L') next = { ...next, path: text(body, 0, body.length) }
    else {
      const path = next.path ?? global.path ?? nameOf(block)
      entries.push({ path, type })
      next = {}
    }
  }
  return entries
}

const absolute = (path) => path.startsWith('/') || /^[A-Za-z]:/.test(path) || path.includes('\\')

/** Why one entry may not be unpacked, or undefined when it is a plain file or folder inside package/. */
export function entryProblem({ path, type }) {
  if (absolute(path)) return `${path} has an absolute path`
  if (path.split('/').includes('..')) return `${path} has a ".." segment`
  if (LINK_TYPES[type] !== undefined) return `${path} is ${LINK_TYPES[type]}`
  if (!FILE_TYPES.has(type) && type !== FOLDER) return `${path} is not a plain file or folder`
  if (path !== 'package/' && path !== 'package' && !path.startsWith('package/'))
    return `${path} is outside the package folder`
  return undefined
}

/**
 * Unpacks a Paqad npm tarball into destDir and gives the path of its package folder. Lists every entry first and
 * refuses absolute paths, ".." segments, symlinks, hard links and anything outside package/. Runs no script.
 */
export async function unpackTarball(tarballPath, destDir) {
  if (!existsSync(tarballPath) || !statSync(tarballPath).isFile())
    refuse(`${tarballPath} is not a file. Give the path of the pinned paqad-ai .tgz.`)
  let bytes
  try {
    bytes = gunzipSync(readFileSync(tarballPath))
  } catch {
    refuse(`${tarballPath} is not a gzipped tarball. Fetch the pinned paqad-ai .tgz again.`)
  }
  const problems = tarEntries(bytes).flatMap((entry) => entryProblem(entry) ?? [])
  if (problems.length > 0)
    refuse(
      `The Paqad tarball holds entries the build will not unpack: ${problems.join('; ')}. Fetch the pinned paqad-ai tarball from npm again.`,
    )
  mkdirSync(destDir, { recursive: true })
  const done = spawnSync('tar', ['-xzf', tarballPath, '-C', destDir, '--no-same-owner'], {
    encoding: 'utf8',
  })
  if (done.status !== 0)
    refuse(
      `tar could not unpack ${tarballPath}: ${(done.stderr ?? '').trim() || 'no reason given'}. Fetch the pinned tarball again.`,
    )
  const packageDir = join(destDir, 'package')
  if (!existsSync(packageDir) || !statSync(packageDir).isDirectory())
    refuse('The Paqad tarball has no package folder. Give the paqad-ai tarball npm pack makes.')
  return packageDir
}

/** The npm integrity of a tarball: sha512 of its bytes in base64 behind sha512-. Never asks the registry. */
export const integrityOf = (tarball) =>
  `sha512-${createHash('sha512').update(readFileSync(tarball)).digest('base64')}`

/** The optional engines the bundle never ships: Paqad installs them on demand. */
export const ENGINES = ['@huggingface/transformers', 'openai']

const folders = (dir) =>
  readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => join(dir, entry.name))

/** Every node_modules folder under dir, at any depth. */
const moduleFolders = (dir) =>
  folders(dir).flatMap((path) =>
    basename(path) === 'node_modules' ? [path, ...moduleFolders(path)] : moduleFolders(path),
  )

/** The engines a package or a built output carries, in node_modules or in package.json's bundled dependencies. */
export function engineProblems(dir) {
  const manifest = join(dir, 'package.json')
  const declared = existsSync(manifest) ? readJson(manifest) : {}
  const bundled = [...(declared.bundledDependencies ?? []), ...(declared.bundleDependencies ?? [])]
  const shipped = moduleFolders(dir).flatMap((modules) =>
    ENGINES.filter((engine) => existsSync(join(modules, engine))),
  )
  return ENGINES.filter((engine) => bundled.includes(engine) || shipped.includes(engine))
}

export function refuseEngines(dir) {
  const found = engineProblems(dir)
  if (found.length > 0)
    refuse(
      `The Paqad package carries ${found.join(' and ')}. Baori ships neither engine: Paqad installs it on demand, so build from the pinned paqad-ai tarball as npm publishes it.`,
    )
}
