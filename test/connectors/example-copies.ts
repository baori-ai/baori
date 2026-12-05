import { cpSync, mkdirSync, mkdtempSync, readdirSync, rmSync } from 'node:fs'
import { join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const examples = fileURLToPath(new URL('../../examples/', import.meta.url))

/**
 * Where a copy of a project goes: the ignored storage/ folder of the example app it came from
 * (examples/<name>/agents/storage), never examples/tmp-* (AC-82). A copy keeps the repository's
 * installed packages above it, which a sealed build needs, so the OS temp folder does not fit.
 */
function storageOf(from: string): string {
  const [name] = relative(examples, from).split(sep)
  if (name === undefined || name === '' || name.startsWith('..'))
    throw new Error(`${from} is not inside examples/. Copy an example app or a fixture inside one.`)
  const storage = join(examples, name, 'agents', 'storage')
  mkdirSync(storage, { recursive: true })
  return storage
}

/** What a build or a run wrote in a project, never copied: the built files and the store folder. */
const written = /^(?:\.baori|storage|node_modules)(?:\/|$)/u

/**
 * Every copy this test process made and has not yet removed. A removal retries, since a dev server's child may still
 * be writing into its copy while the process exits.
 */
const made = new Set<string>()

const removeAll = (): void => {
  for (const root of made)
    rmSync(root, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 })
  made.clear()
}

process.once('exit', removeAll)
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const)
  process.once(signal, () => {
    removeAll()
    process.exit(128 + (signal === 'SIGHUP' ? 1 : signal === 'SIGINT' ? 2 : 15))
  })

/** A copy of an example that a test keeps, removed by drop or when its process ends. */
export interface ExampleCopy {
  readonly root: string
  readonly drop: () => void
}

/**
 * A fresh copy of a project, as examples/<name>/agents/storage/<prefix>-*, with no build output and
 * no store. The copy is removed by drop, when the test process exits, or when it is stopped by a signal.
 * It copies entry by entry: the copy may sit inside the project it copies (its own storage/), which
 * cpSync of the whole folder refuses even when a filter leaves storage/ out.
 */
export function exampleCopy(project: string, prefix: string): ExampleCopy {
  const from = resolve(project)
  const root = mkdtempSync(join(storageOf(from), `${prefix}-`))
  made.add(root)
  for (const name of readdirSync(from).filter((one) => !written.test(one)))
    cpSync(join(from, name), join(root, name), {
      recursive: true,
      filter: (path) => !written.test(relative(from, path)),
    })
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 })
      made.delete(root)
    },
  }
}
