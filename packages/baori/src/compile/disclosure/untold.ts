import type { ConnectorTool } from '@baori/contract'

import { connectorTool } from '../../connectors/tool-table.js'
import type { Fields } from '../scope.js'

const BUILT_IN = 'baori/'

/** Every tool step at any depth, in the order of the plan: inside groups, loops, fallbacks and sub-agents. */
function toolSteps(value: unknown): Fields[] {
  if (Array.isArray(value)) return value.flatMap(toolSteps)
  if (typeof value !== 'object' || value === null) return []
  const fields = value as Fields
  const inside = [fields.steps, fields.branches, fields.orUse, fields.plan].flatMap(toolSteps)
  return fields.kind === 'tool' ? [fields, ...inside] : inside
}

/** A package says who each write addresses, where its words are and which may reach a person; another source says none. */
const hidden = ({ source, says, maySay, addresses }: ConnectorTool): boolean =>
  says === undefined &&
  (source !== 'package' || maySay !== undefined || Object.keys(addresses ?? {}).length > 0)

function cannotTell({ tool, access }: Fields): boolean {
  const name = String(tool)
  if (access !== 'write' || name.startsWith(BUILT_IN)) return false
  return !name.includes('/') || hidden(connectorTool(name))
}

/** The one line that names the write steps whose message the guard cannot reach, with the sentence to put there. */
export function untoldNote(name: string, steps: unknown, sentence: string): string | undefined {
  const ids = [
    ...new Set(
      toolSteps(steps)
        .filter(cannotTell)
        .map(({ id }) => String(id)),
    ),
  ]
  if (ids.length === 0) return undefined
  return `${name}: baori cannot tell which input of ${ids.join(', ')} is a message, so it adds nothing there. If it writes to a person, start its first message with "${sentence}"`
}
