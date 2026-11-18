import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const examples = fileURLToPath(new URL('../../examples/', import.meta.url))

/** What a build or a run wrote in a project, never copied: the built files and the store folder. */
const written = /^(?:\.baori|storage|node_modules)(?:\/|$)/u

/** Every copy this test process made beside the examples and has not yet removed. */
const made = new Set<string>()

const removeAll = (): void => {
  for (const root of made) rmSync(root, { recursive: true, force: true })
  made.clear()
}

process.once('exit', removeAll)
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const)
  process.once(signal, () => {
    removeAll()
    process.exit(128 + (signal === 'SIGHUP' ? 1 : signal === 'SIGINT' ? 2 : 15))
  })

/** A copy beside the examples that a test keeps, removed by drop or when its process ends. */
export interface ExampleCopy {
  readonly root: string
  readonly drop: () => void
}

/**
 * A fresh copy of a project, as examples/tmp-<prefix>-*, with no build output and no store.
 * The copy is removed by drop, when the test process exits, or when it is stopped by a signal.
 */
export function exampleCopy(from: string, prefix: string): ExampleCopy {
  const root = mkdtempSync(join(examples, `tmp-${prefix}-`))
  made.add(root)
  cpSync(from, root, { recursive: true, filter: (path) => !written.test(relative(from, path)) })
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
      made.delete(root)
    },
  }
}
