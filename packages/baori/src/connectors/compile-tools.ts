import {
  outsideSchemaRefusal,
  toolsFormat,
  withoutUnsafePatterns,
  type Connections,
  type ConnectorTool,
  type ConnectorTools,
  type PinnedTools,
} from '@baori/contract'

import {
  outsidePatternUnchecked,
  outsideToolSkipped,
  readUnknown,
} from '../errors/connectors/tools.js'
import { grantName } from './tool-name.js'

/** The answer of an MCP tool that states no output schema: the text the server gave. */
export const plainOutput = {
  type: 'object',
  required: ['text'],
  additionalProperties: false,
  properties: { text: { type: 'string' } },
} as const

/** Connector tools by grant name, before they are sorted into the one table. */
export type ToolEntries = readonly (readonly [string, ConnectorTool])[]

function readMarks(connections: Connections, pin: PinnedTools): ReadonlySet<string> {
  const stated = connections.connections[pin.connection]?.settings.read
  const read = Array.isArray(stated) ? (stated as string[]) : []
  const pinned = pin.tools.map(({ tool }) => tool)
  const stray = read.find((tool) => !pinned.includes(tool))
  if (stray !== undefined) throw readUnknown(pin.connection, stray, pinned)
  return new Set(read)
}

/**
 * The tools of the mcp connections, from their pins alone: each is write unless the connection's
 * read list names it, and a read name the pin does not hold stops the build.
 */
export function mcpTools(connections: Connections, pins: Iterable<PinnedTools>): ToolEntries {
  return [...pins].flatMap((pin) => {
    const read = readMarks(connections, pin)
    return pin.tools.map((tool): readonly [string, ConnectorTool] => [
      grantName(pin.connection, tool.tool),
      {
        connection: pin.connection,
        source: 'mcp',
        access: read.has(tool.tool) ? 'read' : 'write',
        name: tool.name,
        description: tool.description,
        input: tool.input,
        output: tool.output ?? plainOutput,
        hash: tool.hash,
      },
    ])
  })
}

/**
 * The outside tools whose schemas are within the caps (RL-c433). A tool whose input or output schema is over the byte
 * or depth cap is left out and named with the cap it hit; the other tools of its connection stay. A pattern that is
 * not linear-time safe keeps its tool: only that pattern is taken out of the schema and left unenforced, and a
 * warning names the tool and the pattern (D-01M7J7YYSCJX7DBZTGQPEZXW1P).
 */
export function capped(entries: ToolEntries, warn: (line: string) => void = quiet): ToolEntries {
  return entries.flatMap(([name, tool]): ToolEntries => {
    for (const side of sides) {
      const refusal = outsideSchemaRefusal(tool[side])
      if (refusal === undefined) continue
      warn(outsideToolSkipped(name, side, refusal.reason))
      return []
    }
    const kept = { ...tool }
    for (const side of sides) {
      const { schema, patterns } = withoutUnsafePatterns(tool[side])
      for (const pattern of patterns) warn(outsidePatternUnchecked(name, side, pattern))
      kept[side] = schema as ConnectorTool[typeof side]
    }
    return [[name, kept]]
  })
}

const sides = ['input', 'output'] as const

const quiet = (): void => undefined

/** The one table of connector tools, sorted by grant name, so equal sources give equal bytes. */
export function toolsTable(...parts: readonly ToolEntries[]): ConnectorTools {
  const entries = parts.flat().sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
  return { format: toolsFormat, tools: Object.fromEntries(entries) }
}

/** The stable text of the table on disk. */
export function toolsText(tools: ConnectorTools): string {
  return `${JSON.stringify(tools, null, 2)}\n`
}
