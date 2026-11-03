import type { FlowRecord } from '../flow/nodes.js'
import { checkReads } from './reads.js'
import type { JsonSchema, Scope } from './scope.js'
import { evaluationOf, type Unit } from './unit.js'
import { checkFields, wire } from './wire.js'

/** The end of the flow: the context there and the output to fill. */
export interface FlowEnd {
  readonly scope: Scope
  readonly schema: JsonSchema
  readonly line: number
}

/** What the agent's output reads: from .output, or wired by name. */
export function outputReadsOf(unit: Unit, record: FlowRecord, end: FlowEnd): readonly string[] {
  const { scope, schema, line } = end
  const where = { cls: unit.cls, title: 'the output', key: 'output', line, flow: unit.cls }
  if (record.output === undefined) return wire({ where, schema, scope, mapping: undefined }).reads
  const evaluation = evaluationOf(unit, `${unit.prefix}output`, where)
  checkReads(where, evaluation.reads, scope)
  checkFields(where, schema, evaluation.keys)
  return evaluation.reads
}
