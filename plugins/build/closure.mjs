// Copies the packages a plugin package needs at run time into runtime/node_modules, so the copy resolves its imports
// (@baori/contract, baori/api, ajv, yaml ...) without an install step. Each package is copied by its npm files list, the
// way npm pack would ship it, so the plugin holds what a user's install would hold.
import { cpSync, existsSync, mkdirSync, readFileSync, realpathSync } from 'node:fs'
import { dirname, join, sep } from 'node:path'
import { shipExamples } from '../../packages/baori/scripts/ship-examples.mjs'
import { refuse } from './common.mjs'

const manifestOf = (dir) => JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))

/** The folder of a package that dir can import: the nearest node_modules above it, as Node resolves it. */
function findPackage(name, from) {
  for (let dir = from; ; dir = dirname(dir)) {
    const hit = join(dir, 'node_modules', name)
    if (existsSync(join(hit, 'package.json'))) return realpathSync(hit)
    if (dirname(dir) === dir) return undefined
  }
}

/** What to copy of one package: its npm files list when it has one, and every part for a package that has none. */
export function partsOf(dir, fallback) {
  const files = manifestOf(dir).files
  return ['package.json', ...(Array.isArray(files) ? files : fallback)]
}

/**
 * Copies one part of a package. The examples of baori are made at pack time and git does not hold them, so they are made
 * again from their sources: a clone where nothing was packed has them too, and what an earlier pack left stays out.
 */
export function copyPart({ dir, target, part, missing }) {
  const { name, version } = manifestOf(dir)
  if (name === 'baori' && part === 'examples')
    return shipExamples(undefined, { out: join(target, part), version })
  if (!existsSync(join(dir, part))) refuse(missing)
  return cpSync(join(dir, part), join(target, part), { recursive: true })
}

function copyParts(dir, target, parts) {
  for (const part of parts)
    copyPart({
      dir,
      target,
      part,
      missing: `${dir} has no ${part}, which its package.json lists. Build it or fix the list.`,
    })
}

/** Copies the production dependencies of the packages in dirs, and theirs, to <nodeModules>/<name>. */
export function copyDependencies(dirs, nodeModules) {
  const placed = new Map()
  const done = new Set()
  const visit = (from, here) => {
    for (const name of Object.keys(manifestOf(from).dependencies ?? {})) {
      const source = findPackage(name, from)
      if (source === undefined)
        refuse(`${from} needs ${name}, and it is not installed. Run npm ci, then npm run build.`)
      if (placed.get(name) === source) continue
      const target =
        placed.has(name) && here !== undefined
          ? join(here, 'node_modules', name)
          : join(nodeModules, name)
      if (done.has(target)) continue
      done.add(target)
      if (!placed.has(name)) placed.set(name, source)
      mkdirSync(target, { recursive: true })
      if (source.split(/[/\\]/u).includes('node_modules'))
        cpSync(source, target, {
          recursive: true,
          filter: (path) => !path.endsWith(`${sep}node_modules`),
        })
      else copyParts(source, target, partsOf(source, []))
      visit(source, target)
    }
  }
  for (const dir of dirs) visit(realpathSync(dir), undefined)
}
