import { existsSync, readdirSync, readFileSync, realpathSync } from 'node:fs'
import { homedir } from 'node:os'
import { delimiter, dirname, join } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

const packageAbove = (start) => {
  let dir = start
  for (;;) {
    const manifest = join(dir, 'package.json')
    if (existsSync(manifest) && JSON.parse(readFileSync(manifest, 'utf8')).name === 'paqad-ai') {
      return dir
    }
    if (dirname(dir) === dir) return null
    dir = dirname(dir)
  }
}

const onPath = () =>
  (process.env.PATH ?? '')
    .split(delimiter)
    .filter(Boolean)
    .map((dir) => join(dir, 'paqad-ai'))
    .filter((bin) => existsSync(bin))
    .map((bin) => dirname(realpathSync(bin)))

const fromFrameworkPath = (root) => {
  const pointer = join(root, '.paqad/framework-path.txt')
  if (!existsSync(pointer)) return []
  const path = readFileSync(pointer, 'utf8').trim().replace(/^~/, homedir())
  return existsSync(path) ? [realpathSync(path)] : []
}

const entryOf = (dir) =>
  JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).exports?.['./rule-scripts']?.import

const packageWithEntry = (root) => {
  for (const start of [...onPath(), ...fromFrameworkPath(root)]) {
    const dir = packageAbove(start)
    if (dir !== null && entryOf(dir) !== undefined) return dir
  }
  return null
}

/** Loads paqad's rule-scripts module from the PATH, then the framework pointer; null with neither. */
export const loadRuleScripts = async (root) => {
  const dir = packageWithEntry(root)
  return dir === null ? null : import(pathToFileURL(join(dir, entryOf(dir))).href)
}

const DIGEST = 'computeRuleScriptsDigest'
const DEFINES_DIGEST = new RegExp(`\\b(?:function|const|let|var)\\s+${DIGEST}\\b`)

/**
 * paqad's own digest, the one its compile writes to the lock. Its package does not export the
 * function, so this takes it from the chunk that defines it; null when no chunk does.
 */
export const loadPaqadDigest = async (root) => {
  const dir = packageWithEntry(root)
  if (dir === null || !existsSync(join(dir, 'dist'))) return null
  const chunks = readdirSync(join(dir, 'dist')).filter((name) => /^chunk-.*\.js$/.test(name))
  const home = chunks.find((name) =>
    DEFINES_DIGEST.test(readFileSync(join(dir, 'dist', name), 'utf8')),
  )
  if (home === undefined) return null
  const chunk = await import(pathToFileURL(join(dir, 'dist', home)).href)
  return typeof chunk[DIGEST] === 'function' ? chunk[DIGEST] : null
}
