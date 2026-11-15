import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

import { environmentWith } from '../../config.js'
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

/** The environment key the guard binary reads an operator key from, never a flag other processes can list. */
const keyEnv = 'BAORI_SIGN_IN_KEY'

/** Where a running guard that holds the project's store answers, and the operator key it takes. */
export interface RunningGuard {
  readonly url?: string
  readonly key?: string
}

/** The flags that send a verb to a running guard when it holds the store. */
const reachOf = (running: RunningGuard): string[] => [
  ...(running.url === undefined ? [] : ['--url', running.url]),
  ...(running.key === undefined ? [] : ['--key-env', keyEnv]),
]

/**
 * Asks a built guard binary, never the store itself, so TypeScript never reads a sealed value. When a running guard
 * holds the store, the binary asks that guard's owner's routes instead.
 */
export const signInGuard =
  (binary: string, root: string, running: RunningGuard = {}): SignInGuard =>
  (verb, extra) => {
    const env = environmentWith(running.key === undefined ? {} : { [keyEnv]: running.key })
    const args = [...signInArgs(root, verb, extra), ...reachOf(running)]
    const run = spawnSync(binary, args, { cwd: root, encoding: 'utf8', env })
    if (run.status !== 0) {
      const first = run.stderr.trim().split('\n')[0] ?? ''
      throw new Error(
        first === '' ? `guard store stopped with status ${String(run.status)}` : first,
      )
    }
    return JSON.parse(run.stdout) as unknown
  }
