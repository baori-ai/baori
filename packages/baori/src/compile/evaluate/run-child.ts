import { relative } from 'node:path'

import type { Connections, ConnectorTools } from '@baori/contract'

import { BuildError } from '../../errors/BuildError.js'
import { catalogCodes, type CatalogCode } from '../../errors/codes.js'
import { evaluatorStopped } from '../../errors/flow.js'
import { besideEvaluate, runSealed } from '../sealed/sealed-node.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { reasonOf } from './child-failure.js'

/** What the child process loads, where it may read, and how long it may take. */
export interface ChildTarget {
  readonly root: string
  readonly file: string
  readonly name: string
  readonly agent: string
  readonly limitMs: number
  readonly connections: Connections
  readonly config: BaoriConfig
  readonly tools: ConnectorTools
}

const UNSAFE_KEYS = new Set(['__proto__', 'constructor'])

const isCatalog = (code: unknown): code is CatalogCode =>
  (catalogCodes as readonly unknown[]).includes(code)

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

function parsedOnce(stdout: string): unknown {
  const lines = stdout.split('\n').filter((line) => line !== '')
  if (lines.length !== 1) return undefined
  try {
    return JSON.parse(lines[0] ?? '', (key, value: unknown) =>
      UNSAFE_KEYS.has(key) ? undefined : value,
    )
  } catch {
    return undefined
  }
}

function answerOf(stdout: string, subject: string): unknown {
  const answer = parsedOnce(stdout)
  const keys = isObject(answer) ? Object.keys(answer) : []
  if (!isObject(answer) || keys.length !== 1) {
    throw evaluatorStopped(subject, 'it did not answer one plan or one problem')
  }
  if ('plan' in answer && isObject(answer.plan)) return answer.plan
  const problem = answer.problem
  if (!isObject(problem) || typeof problem.message !== 'string') {
    throw evaluatorStopped(subject, 'it did not answer one plan or one problem')
  }
  if (isCatalog(problem.code)) throw new BuildError(problem.code, problem.message)
  throw new Error(problem.message)
}

/**
 * Builds an agent's plan in a sealed child node process, which alone imports the agent file. The
 * child's stdout is read as untrusted: exactly one JSON value holding a plan or a problem.
 */
export async function buildInChild(target: ChildTarget): Promise<unknown> {
  const subject = `${target.agent} in ${relative(target.root, target.file)}`
  let stdout: string
  try {
    stdout = await runSealed({
      root: target.root,
      entry: besideEvaluate('child-entry'),
      request: {
        root: target.root,
        file: target.file,
        name: target.name,
        agent: target.agent,
        connections: target.connections,
        config: target.config,
        tools: target.tools,
      },
      limitMs: target.limitMs,
    })
  } catch (error) {
    throw evaluatorStopped(subject, reasonOf(error, target.root))
  }
  return answerOf(stdout, subject)
}
