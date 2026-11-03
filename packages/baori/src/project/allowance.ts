import { existsSync, lstatSync, readdirSync, realpathSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const framework = fileURLToPath(new URL('../..', import.meta.url))

function linked(modules: string): string[] {
  const names = readdirSync(modules).flatMap((name) =>
    name.startsWith('@')
      ? readdirSync(join(modules, name)).map((inner) => join(name, inner))
      : [name],
  )
  return names
    .map((name) => join(modules, name))
    .filter((path) => lstatSync(path).isSymbolicLink())
    .map((path) => realpathSync(path))
}

function modulesAbove(start: string): string[] {
  const found: string[] = []
  for (let dir = start; ; dir = dirname(dir)) {
    const modules = join(dir, 'node_modules')
    if (existsSync(modules)) found.push(modules, ...linked(modules))
    if (dirname(dir) === dir) return found
  }
}

/** The folders the evaluator may read: the project, the framework and the installed packages. */
export function readAllowance(root: string): string[] {
  const project = realpathSync(root)
  return [...new Set([project, realpathSync(framework), ...modulesAbove(project)])]
}
