import { relative } from 'node:path'

import { evaluatorStopped } from '../../errors/flow.js'
import { reasonOf } from './child-failure.js'
import type { Outcome, Outcomes } from './outcome.js'
import { besideEvaluate, runSealed } from '../sealed/sealed-node.js'

/** What the child process loads, where it may read, and how long it may take. */
export interface ChildTarget {
  readonly root: string
  readonly file: string
  readonly name: string
  readonly agent: string
  readonly limitMs: number
}

/** Evaluates every mapping of an agent in a sealed child node process. */
export async function evaluateInChild(target: ChildTarget): Promise<Outcomes> {
  try {
    const stdout = await runSealed({
      root: target.root,
      entry: besideEvaluate('child-entry'),
      request: { file: target.file, name: target.name },
      limitMs: target.limitMs,
    })
    return new Map(Object.entries(JSON.parse(stdout) as Record<string, Outcome>))
  } catch (error) {
    const subject = `${target.agent} in ${relative(target.root, target.file)}`
    throw evaluatorStopped(subject, reasonOf(error, target.root))
  }
}
