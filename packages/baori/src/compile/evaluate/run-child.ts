import { execFile } from 'node:child_process'
import { extname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { evaluatorStopped } from '../../errors/flow.js'
import { readAllowance } from '../../project/allowance.js'
import { coverageFlags, keepCoverage } from '../../project/coverage.js'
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

function stderrOf(error: unknown): string {
  const stderr: unknown =
    typeof error === 'object' && error !== null ? Reflect.get(error, 'stderr') : ''
  return typeof stderr === 'string' ? stderr : ''
}

function reasonOf(error: unknown): string {
  const killed =
    typeof error === 'object' && error !== null && 'killed' in error && error.killed === true
  if (killed) return 'it ran longer than the time limit'
  return 'the evaluator stopped before it finished'
}

/** Evaluates every mapping of an agent in a child node process under the permission model. */
export async function evaluateInChild(target: ChildTarget): Promise<Outcomes> {
  const args = [
    '--permission',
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
    throw evaluatorStopped(target.agent, reasonOf(error))
  }
}
