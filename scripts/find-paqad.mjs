import { existsSync, readFileSync, realpathSync } from 'node:fs'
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

/** Loads paqad's rule-scripts module from the PATH, then the framework pointer; null with neither. */
export const loadRuleScripts = async (root) => {
  for (const start of [...onPath(), ...fromFrameworkPath(root)]) {
    const dir = packageAbove(start)
    if (dir === null) continue
    const entry = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).exports?.[
      './rule-scripts'
    ]?.import
    if (entry !== undefined) return import(pathToFileURL(join(dir, entry)).href)
  }
  return null
}
