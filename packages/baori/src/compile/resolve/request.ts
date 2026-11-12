import type { Agent } from '../../steps/Agent.js'
import type { Declared } from '../../errors/declarations.js'
import { unreadableCondition } from '../../errors/flow.js'
import { conditionWords, givenWords } from '../condition/words.js'
import { checkReads } from '../reads.js'
import type { Fields, JsonSchema, Scope } from '../scope.js'
import { slotOf, type Line, type Unit } from '../unit.js'
import { wire, type Wiring } from '../wire.js'

/** Compiles a sub-agent inline for the line that uses it. */
export type Inline = (agent: Agent, line: Line) => Fields

/** One line to resolve, with the context it sees. */
export interface Request {
  readonly unit: Unit
  readonly line: Line
  readonly scope: Scope
  readonly inline: Inline
}

/** A key a resolved line adds to the context, with its schema. */
export type KeyEntry = readonly [string, JsonSchema | undefined]

/** A resolved line: its plan fields, the keys it adds and how it was wired. */
export interface Resolved {
  readonly step: Fields
  readonly keys: readonly KeyEntry[]
  readonly wiring?: Wiring
  /** A memory and what its .about() reads, for the memory lines after it. */
  readonly subject?: readonly [string, readonly string[]]
}

/** The words of a line's condition: its given label, else read from its source, else refused. */
export function wordsOf(request: Request): string {
  const { unit, line, scope } = request
  const words = givenWords(line.node) ?? conditionWords(slotOf(unit, line, 'when').source, scope)
  if (words !== undefined) return words
  throw unreadableCondition(line.where, line.node.kind === 'gate' ? 'stopUnless' : 'when')
}

/** The condition of a .when or stopUnless line, with its reads checked. */
export function conditionOf(request: Request, lead: string): Fields | undefined {
  const { line, scope } = request
  if (line.node.condition === undefined) return undefined
  const { reads } = slotOf(request.unit, line, 'when')
  checkReads(line.where, reads, scope)
  const words = wordsOf(request)
  return { reads, label: givenWords(line.node) ?? `${lead} ${words}` }
}

/** The wiring of a line's schema: from its .with mapping, or by name. */
export function wiringOf(request: Request, schema: JsonSchema | undefined): Wiring {
  const { unit, line, scope } = request
  const mapping = line.node.map === undefined ? undefined : slotOf(unit, line, 'with')
  return wire({ where: line.where, schema, scope, mapping })
}

/** The fields every step line shares. */
export function common(line: Line): Fields {
  const { node, where } = line
  return {
    id: where.key,
    title: where.title,
    optional: node.optional,
    after: node.after?.code,
    otherwise: node.otherwise,
  }
}

/** The class and agent a declaration sentence names. */
export function declared(request: Request, cls: string): Declared {
  const { name, project } = request.unit
  return { cls, agent: name, manifest: project.manifestFile(name) }
}
