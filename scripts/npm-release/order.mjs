// Reads the workspace packages under packages/ and puts them in dependency order.
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'

const DEPENDENCY_FIELDS = [
  'dependencies',
  'optionalDependencies',
  'peerDependencies',
  'devDependencies',
]

/** Every package under packages/, sorted by directory name. */
export const readPackages = (root) =>
  readdirSync(join(root, 'packages'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort()
    .flatMap((name) => {
      let text
      try {
        text = readFileSync(join(root, 'packages', name, 'package.json'), 'utf8')
      } catch (error) {
        if (error.code === 'ENOENT') return []
        throw error
      }
      return [{ dir: `packages/${name}`, manifest: JSON.parse(text) }]
    })

/** Orders packages so every package comes after the workspace packages it depends on. */
export const dependencyOrder = (packages) => {
  const byName = new Map(packages.map((one) => [one.manifest.name, one]))
  const ordered = []
  const state = new Map()
  const visit = (one, path) => {
    const name = one.manifest.name
    if (state.get(name) === 'done') return
    if (state.get(name) === 'visiting') {
      throw new Error(
        `${[...path, name].join(' -> ')} is a dependency cycle: remove one of the dependencies so the packages can be published in order.`,
      )
    }
    state.set(name, 'visiting')
    const wanted = DEPENDENCY_FIELDS.flatMap((field) => Object.keys(one.manifest[field] ?? {}))
    for (const dependency of [...new Set(wanted)].sort()) {
      const inner = byName.get(dependency)
      if (inner !== undefined) visit(inner, [...path, name])
    }
    state.set(name, 'done')
    ordered.push(one)
  }
  for (const one of [...packages].sort((a, b) => a.manifest.name.localeCompare(b.manifest.name))) {
    visit(one, [])
  }
  return ordered
}
