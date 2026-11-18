import { relative } from 'node:path'

import type { Connections, ConnectorTools } from '@baori/contract'

import { evaluatorStopped } from '../../errors/flow.js'
import { besideEvaluate, runSealed } from '../sealed/sealed-node.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { problemError } from '../recheck/answered-problem.js'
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

/** What the child built: the plan, and the notices the build prints for it. */
export interface ChildAnswer {
  readonly plan: unknown
  readonly notices: readonly string[]
}

const NOTICES = 50
const NOTICE_LENGTH = 400

/** The notices beside a plan: a list of lines, each capped, and only so many. */
function noticesOf(value: unknown): readonly string[] | undefined {
  if (value === undefined) return []
  if (!Array.isArray(value) || !value.every((line) => typeof line === 'string')) return undefined
  return value.slice(0, NOTICES).map((line: string) => line.slice(0, NOTICE_LENGTH))
}

/** The child's one answer with its notices, or undefined when it holds more or other than that. */
function shapeOf(answer: unknown): [Record<string, unknown>, readonly string[]] | undefined {
  if (!isObject(answer)) return undefined
  const notices = noticesOf(answer.notices)
  const size = 'notices' in answer ? 2 : 1
  return notices === undefined || Object.keys(answer).length !== size
    ? undefined
    : [answer, notices]
}

function answerOf(stdout: string, subject: string): ChildAnswer {
  const shaped = shapeOf(parsedOnce(stdout))
  if (shaped === undefined) {
    throw evaluatorStopped(subject, 'it did not answer one plan or one problem')
  }
  const [answer, notices] = shaped
  if ('plan' in answer && isObject(answer.plan)) return { plan: answer.plan, notices }
  const problem = answer.problem
  if (!isObject(problem) || typeof problem.message !== 'string') {
    throw evaluatorStopped(subject, 'it did not answer one plan or one problem')
  }
  throw problemError(problem as { code?: unknown; message: string }, subject)
}

/**
 * Builds an agent's plan in a sealed child node process, which alone imports the agent file. The
 * child's stdout is read as untrusted: exactly one JSON value holding a plan or a problem. A problem
 * keeps its code only when the child could honestly give it, and its message is cleaned and capped;
 * the caller checks a plan again against the declarations it holds itself.
 */
export async function buildInChild(target: ChildTarget): Promise<ChildAnswer> {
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
