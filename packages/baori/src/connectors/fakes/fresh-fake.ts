import { registerHooks } from 'node:module'
import { pathToFileURL } from 'node:url'

export const FRESH_SCHEME = 'baori-fake:'

let hooked = false
let runs = 0

const realOf = (url: string): string => {
  const end = url.indexOf('?')
  return `file:${url.slice(FRESH_SCHEME.length, end === -1 ? undefined : end)}`
}

function hook(): void {
  if (hooked) return
  hooked = true
  registerHooks({
    resolve(specifier, context, next) {
      if (specifier.startsWith(FRESH_SCHEME)) {
        const real = next(realOf(specifier), context)
        return { ...real, url: specifier, shortCircuit: true }
      }
      const parent = context.parentURL
      if (parent?.startsWith(FRESH_SCHEME) !== true) return next(specifier, context)
      return next(specifier, { ...context, parentURL: realOf(parent) })
    },
    load(url, context, next) {
      if (!url.startsWith(FRESH_SCHEME)) return next(url, context)
      return { ...next(realOf(url), context), shortCircuit: true }
    },
  })
}

/**
 * Loads a fresh instance of a package's fake for one suite run, so no run sees state another run
 * or the package's own tests left behind. Each instance has its own URL outside file:, so test
 * coverage, which counts only file: URLs, credits the fake to its one real file and never counts a
 * suite copy as separate uncovered code. Imports inside the fake resolve from its real file.
 */
export async function importFreshFake(path: string): Promise<Record<string, unknown>> {
  hook()
  runs += 1
  const real = pathToFileURL(path).href
  const url = `${FRESH_SCHEME}${real.slice('file:'.length)}?run=${String(runs)}`
  return (await import(url)) as Record<string, unknown>
}
