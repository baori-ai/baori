import { execFile } from 'node:child_process'
import { extname, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { evaluatorStopped } from '../../errors/flow.js'
import { readAllowance } from '../../project/allowance.js'
import { coverageFlags, keepCoverage } from '../../project/coverage.js'
import { reasonOf, stderrOf } from './child-failure.js'
import type { Outcome, Outcomes } from './outcome.js'

const run = promisify(execFile)
const extension = extname(fileURLToPath(import.meta.url))
const sibling = (name: string): string =>
  fileURLToPath(new URL(`./${name}${extension}`, import.meta.url))

/** What the child process loads, where it may read, and how long it may take. */
export interface ChildTarget {
  readonly root: string
  readonly file: string
  readonly name: string
  readonly agent: string
  readonly limitMs: number
}

/**
 * Evaluates every mapping of an agent in a child node process under the permission model. It has
 * no node:sqlite, which writes past that model.
 */
export async function evaluateInChild(target: ChildTarget): Promise<Outcomes> {
  const args = [
    '--permission',
    '--no-experimental-sqlite',
    ...coverageFlags(sibling('coverage-hook')),
    ...readAllowance(target.root).map((dir) => `--allow-fs-read=${dir}`),
    '--import',
    sibling('resolve-hook'),
    sibling('child-entry'),
    JSON.stringify({ file: target.file, name: target.name }),
  ]
  try {
    const options = { env: { NODE_V8_COVERAGE: '' }, timeout: target.limitMs, maxBuffer: 1 << 24 }
    const { stdout, stderr } = await run(process.execPath, args, options)
    keepCoverage(stderr)
    return new Map(Object.entries(JSON.parse(stdout) as Record<string, Outcome>))
  } catch (error) {
    keepCoverage(stderrOf(error))
    const subject = `${target.agent} in ${relative(target.root, target.file)}`
    throw evaluatorStopped(subject, reasonOf(error, target.root))
  }
}
