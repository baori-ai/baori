import type { Knowledge } from '../../../knowledge/Knowledge.js'
import { Source, type SourceLine } from '../../../knowledge/sources.js'
import { tool } from '../../../steps/connector-tool.js'
import type { Tool } from '../../../steps/Tool.js'
import type { Fields } from '../../messages.js'
import { messageOf, Stated } from '../failures.js'

/** One source tool a fakes sync asks a set's knowledge step to run, and the request to run it with. */
export interface SourceCall {
  readonly tool: Tool
  readonly request: Fields
}

/** The connections a set's sources read, by name. */
function connectionsOf(set: Knowledge): ReadonlySet<string> {
  const lines = ([] as SourceLine[]).concat(set.from ?? [])
  const named = lines.flatMap((line) =>
    line instanceof Source && line.spec.connection !== undefined ? [line.spec.connection] : [],
  )
  return new Set(named)
}

function refused(sentence: string): Stated {
  return new Stated(sentence, false)
}

function made(name: string): Tool {
  try {
    return new (tool(name))()
  } catch (error) {
    throw refused(messageOf(error))
  }
}

/**
 * The read tool of a set's connection source a guard on fakes syncs through, as the guard asks for it on the set's
 * knowledge step: { tool: '<connection>/<tool>', input }. It runs as a tool step does on fakes, the project's
 * Tool.fake first, then the fake of the connector package. A tool of a connection the set does not read, or a tool
 * that writes, is refused.
 */
export function sourceCallOf(set: Knowledge, request: Fields): SourceCall {
  const asked: unknown = request.input
  const name: unknown = Reflect.get(Object(asked), 'tool')
  const setName = set.constructor.name
  if (typeof name !== 'string') {
    throw refused(`A sync of ${setName} named no source tool. Run baori build again, then sync.`)
  }
  const connection = name.replace(/\/.*$/su, '')
  if (!connectionsOf(set).has(connection)) {
    throw refused(
      `${setName} reads no source of connection ${connection}, so a sync of it cannot call ${name}. ` +
        `Add source('${connection}', ...) to its from, or sync the set that reads it.`,
    )
  }
  const sourceTool = made(name)
  if (sourceTool.access !== 'read') {
    throw refused(`${name} is not a read tool, so a sync of ${setName} cannot call it.`)
  }
  return { tool: sourceTool, request: { ...request, input: Reflect.get(Object(asked), 'input') } }
}
