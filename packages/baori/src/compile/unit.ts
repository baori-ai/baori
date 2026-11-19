import type { AgentManifest } from '@baori/contract'

import { evaluatorStopped, denied, impureMapping } from '../errors/flow.js'
import type { Where } from '../errors/where.js'
import type { FlowNode } from '../flow/nodes.js'
import type { Project } from '../project/load-project.js'
import type { Evaluation, Outcomes } from './evaluate/outcome.js'

/** One agent being compiled, top level or inline. */
export interface Unit {
  readonly name: string
  readonly cls: string
  readonly manifest: AgentManifest
  readonly project: Project
  readonly outcomes: Outcomes
  readonly prefix: string
  readonly sub: boolean
  /** The class file of the top agent, relative to the project root. */
  readonly file: string
}

/** One line of the flow, named: its id, title and the class it uses. */
export interface Line {
  readonly node: FlowNode
  readonly ref: string
  readonly instance: object | undefined
  readonly where: Where
  readonly entries: readonly Line[]
}

/** A slot of a line: the mapping, the condition, the show or the message. */
export type SlotName = 'with' | 'when' | 'show' | 'message' | 'about' | 'for' | 'list'

/** The evaluation of a slot, or the sentence that says why it failed. */
export function evaluationOf(unit: Unit, ref: string, where: Where): Evaluation {
  const outcome = unit.outcomes.get(ref)
  if (outcome === undefined) throw evaluatorStopped(unit.cls, `it gave no result for ${ref}`)
  if (!('problem' in outcome)) return outcome
  if (outcome.problem === 'denied') throw denied(where)
  throw impureMapping(where, outcome.problem)
}

/** The evaluation of a line's slot, when the line has one. */
export function slotOf(unit: Unit, line: Line, slot: SlotName): Evaluation {
  return evaluationOf(unit, `${line.ref}/${slot}`, line.where)
}
