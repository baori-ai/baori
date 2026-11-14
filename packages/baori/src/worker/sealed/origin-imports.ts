import { registerHooks, type ResolveFnOutput, type ResolveHookContext } from 'node:module'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const inside = (folder: string, path: string): boolean =>
  path === folder || path.startsWith(`${folder}${sep}`)

type Next = (specifier: string, context?: Partial<ResolveHookContext>) => ResolveFnOutput

/** Resolves the file, or its .ts twin when a .js import names a TypeScript file. */
function resolveFile(path: string, context: ResolveHookContext, next: Next): ResolveFnOutput {
  try {
    return next(pathToFileURL(path).href, context)
  } catch (error) {
    if (!path.endsWith('.js')) throw error
    return next(pathToFileURL(`${path.slice(0, -3)}.ts`).href, context)
  }
}

/**
 * Lets the project's code run from its snapshot: a relative import that leaves the snapshot is
 * resolved as it would be from the same file in the project, so an import reaching past the
 * project, as a fixture's import of the framework does, still finds its file. Imports inside the
 * snapshot stay inside it.
 */
export function importFromSnapshot(snapshot: string, origin: string): void {
  registerHooks({
    resolve(specifier, context, next) {
      const parent = context.parentURL
      if (!specifier.startsWith('.') || parent?.startsWith('file:') !== true) {
        return next(specifier, context)
      }
      const from = fileURLToPath(parent)
      if (!inside(snapshot, from) || inside(snapshot, resolve(dirname(from), specifier))) {
        return next(specifier, context)
      }
      const twin = join(origin, relative(snapshot, from))
      return resolveFile(resolve(dirname(twin), specifier), context, next)
    },
  })
}
