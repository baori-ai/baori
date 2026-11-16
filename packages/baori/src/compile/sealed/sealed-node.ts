import { execFile } from 'node:child_process'
import { extname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { readAllowance } from '../../project/allowance.js'
import { coverageFlags, keepCoverage } from '../../project/coverage.js'
import { stderrOf } from '../evaluate/child-failure.js'

const run = promisify(execFile)
const extension = extname(fileURLToPath(import.meta.url))

/** A file beside this one, in the build's own extension. */
export const besideEvaluate = (name: string): string =>
  fileURLToPath(new URL(`../evaluate/${name}${extension}`, import.meta.url))

/** What one sealed child runs: its entry file, the request it reads, and how long it may take. */
export interface SealedRun {
  readonly root: string
  readonly entry: string
  readonly request: unknown
  readonly limitMs: number
  /** The folders it may read, when narrower than the project, the framework and the packages. */
  readonly allowance?: readonly string[]
  /** False for a child that runs code from outside, which gets no inspector and reports no coverage. */
  readonly measured?: boolean
}

/**
 * Runs a child node process under the permission model, reading only the project, the framework
 * and the installed packages, with no node:sqlite, which writes past that model. Gives its stdout.
 */
export async function runSealed(sealed: SealedRun): Promise<string> {
  const args = [
    '--permission',
    '--no-experimental-sqlite',
    ...(sealed.measured === false ? [] : coverageFlags(besideEvaluate('coverage-hook'))),
    ...(sealed.allowance ?? readAllowance(sealed.root)).map((dir) => `--allow-fs-read=${dir}`),
    '--import',
    besideEvaluate('resolve-hook'),
    sealed.entry,
    JSON.stringify(sealed.request),
  ]
  try {
    const options = { env: { NODE_V8_COVERAGE: '' }, timeout: sealed.limitMs, maxBuffer: 1 << 24 }
    const { stdout, stderr } = await run(process.execPath, args, options)
    keepCoverage(stderr)
    return stdout
  } catch (error) {
    keepCoverage(stderrOf(error))
    throw error
  }
}
