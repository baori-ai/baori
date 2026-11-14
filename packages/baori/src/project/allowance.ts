import { existsSync, lstatSync, readdirSync, realpathSync } from 'node:fs'
import { dirname, join, sep } from 'node:path'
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

/** What loading a project looks for by name, whether it is there or not. */
const lookedFor = ['app', 'entries', 'baori.config.ts', 'package.json']

const holds = (folder: string, inside: string): boolean =>
  inside === folder || inside.startsWith(`${folder}${sep}`)

/**
 * What the sealed worker process may read: the project's entries less the dot entries, so no tool
 * reads .env, .npmrc, .git/config or .baori, the framework's own code and the installed packages.
 * Node follows symbolic links, so a link in the project exposes its target.
 */
export function sealedReadAllowance(root: string): string[] {
  const project = realpathSync(root)
  const names = readdirSync(project).filter((name) => !name.startsWith('.'))
  const entries = [...names, ...lookedFor].map((name) => join(project, name))
  const own = ['src', 'dist', 'package.json'].map((name) => join(realpathSync(framework), name))
  const packages = modulesAbove(project).filter((path) => !holds(path, project))
  return [...new Set([...entries, ...own.filter((path) => existsSync(path)), ...packages])]
}

/** The installed packages a project at root reaches, its own node_modules included. */
export const packageAllowance = (root: string): string[] => modulesAbove(realpathSync(root))

/** The folders the evaluator may read: the project, the framework and the installed packages. */
export function readAllowance(root: string): string[] {
  const project = realpathSync(root)
  return [...new Set([project, realpathSync(framework), ...modulesAbove(project)])]
}
