import { cpSync, existsSync, mkdirSync, readdirSync, realpathSync, symlinkSync } from 'node:fs'
import { dirname, join } from 'node:path'

/** The compiled connector tools, kept as built. */
const toolsFile = '.baori/tools.json'
/** The committed answers, read live: a call recorded while the worker runs answers next play. */
const answersFolder = '.baori/pinned'

function namesIn(modules: string): string[] {
  return readdirSync(modules, { withFileTypes: true })
    .filter((entry) => !entry.name.startsWith('.'))
    .flatMap((entry) =>
      entry.name.startsWith('@') && entry.isDirectory()
        ? readdirSync(join(modules, entry.name)).map((inner) => join(entry.name, inner))
        : [entry.name],
    )
}

/**
 * Links every installed package the project reaches, nearest first, into the snapshot's own
 * node_modules, so its imports find the same packages they find from the project.
 */
function linkPackages(project: string, snapshot: string): void {
  const into = join(snapshot, 'node_modules')
  const linked = new Set<string>()
  for (let dir = project; ; dir = dirname(dir)) {
    const modules = join(dir, 'node_modules')
    const names = existsSync(modules) ? namesIn(modules) : []
    for (const name of names.filter((known) => !linked.has(known))) {
      linked.add(name)
      mkdirSync(dirname(join(into, name)), { recursive: true })
      symlinkSync(join(modules, name), join(into, name))
    }
    if (dirname(dir) === dir) return
  }
}

/** The top-level folders a snapshot leaves out: installed packages and the embedded store. */
const notCode = new Set(['node_modules', 'storage'])

/**
 * Copies the project's loadable files into the snapshot folder: every entry less the dot entries, node_modules and
 * storage/ (the embedded store a run writes, never code, and live while the guard writes it), plus the compiled
 * connector tools. The committed answers stay the project's own,
 * through a link. A worker forks its children from the snapshot, so a rebuild that changes the
 * project leaves a running worker on the code it started with.
 */
export function snapshotProject(root: string, snapshot: string): string {
  const project = realpathSync(root)
  mkdirSync(snapshot)
  const names = readdirSync(project).filter((name) => !name.startsWith('.'))
  for (const name of [...names.filter((name) => !notCode.has(name)), toolsFile]) {
    const from = join(project, name)
    if (existsSync(from)) cpSync(from, join(snapshot, name), { recursive: true })
  }
  mkdirSync(dirname(join(snapshot, answersFolder)), { recursive: true })
  symlinkSync(join(project, answersFolder), join(snapshot, answersFolder))
  linkPackages(project, snapshot)
  return snapshot
}
