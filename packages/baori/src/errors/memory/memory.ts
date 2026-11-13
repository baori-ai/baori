import { BuildError } from '../BuildError.js'
import type { Declared } from '../declarations.js'
import { place, type Where } from '../where.js'

/** A memory or knowledge line and the grant it needs. */
export interface Needed {
  readonly where: Where
  readonly verb: string
  readonly name: string
  readonly grant: string
  readonly writeOnly: boolean
}

export function notGranted(declared: Declared, needed: Needed): BuildError {
  const { where, verb, name, grant, writeOnly } = needed
  const section = verb === 'search' ? 'knowledge' : 'memory'
  return new BuildError(
    section === 'memory' ? 'memory-not-granted' : 'knowledge-not-granted',
    `${declared.agent} uses .${verb}(${where.cls}) ${place(where)}, but ${declared.manifest} does ` +
      `not grant ${name} for it${writeOnly ? '; a write grant reads nothing' : ''}. Add ${grant} ` +
      `under ${section}:`,
  )
}

/** A grant of an agent on a memory or knowledge class kept in another agent's own folder. */
export interface OthersOwn {
  readonly agent: string
  readonly manifest: string
  readonly grant: string
  readonly file: string
  readonly owner: string
}

export function othersOwn(own: OthersOwn): BuildError {
  return new BuildError(
    'store-other-agent',
    `${own.manifest} grants ${own.agent} ${own.grant}, but ${own.file} is the own class of agent ` +
      `${own.owner}, and an agent's own memory or knowledge is never granted to another agent. ` +
      'Move the class to app/<module>/ or app/ to share it, or remove the grant.',
  )
}

export function storeClash(id: string, files: readonly string[]): BuildError {
  const [kind, name] = id.split(':')
  const [first, second] = [...files].sort()
  return new BuildError(
    'store-name-clash',
    `Two ${String(kind)} classes are named ${String(name)}: ${String(first)} and ${String(second)}. ` +
      'A grant names one class across every layer. Rename one class and its file together.',
  )
}
