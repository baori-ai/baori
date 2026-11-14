import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

import { connectionsFile, storeFile } from '../build/config-files.js'

/** The embedded store file, relative to the project root. */
const storeFilePath = 'storage/baori.db'

/** Runs one `guard store sign-in` verb and gives its JSON line, or throws the guard's first line. */
export type SignInGuard = (verb: string, extra: readonly string[]) => unknown

/** The arguments `guard store sign-in <verb>` reads a project's sign-ins with. */
export const signInArgs = (root: string, verb: string, extra: readonly string[]): string[] => [
  'store',
  'sign-in',
  verb,
  '--store',
  join(root, storeFilePath),
  '--store-config',
  join(root, storeFile),
  '--connections',
  join(root, connectionsFile),
  ...extra,
]

/** Asks a built guard binary, never the store itself, so TypeScript never reads a sealed value. */
export const signInGuard =
  (binary: string, root: string): SignInGuard =>
  (verb, extra) => {
    const run = spawnSync(binary, signInArgs(root, verb, extra), { cwd: root, encoding: 'utf8' })
    if (run.status !== 0) {
      const first = run.stderr.trim().split('\n')[0] ?? ''
      throw new Error(
        first === '' ? `guard store stopped with status ${String(run.status)}` : first,
      )
    }
    return JSON.parse(run.stdout) as unknown
  }
