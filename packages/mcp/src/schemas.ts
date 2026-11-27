/** The tools' names, descriptions and closed argument schemas, and the check of a call's arguments. */
import type { TOOL_NAMES } from './index.js'
import { errorCodes, RpcError } from './jsonrpc.js'

export type ToolName = (typeof TOOL_NAMES)[number]

export interface ToolDefinition {
  readonly name: ToolName
  readonly description: string
  readonly inputSchema: Readonly<Record<string, unknown>>
}

const environmentSchema = {
  type: 'string',
  pattern: '^[a-z][a-z0-9-]{0,62}$',
  description: 'The environment name, for example staging or production.',
} as const
const closed = (properties: Record<string, unknown>): Record<string, unknown> => ({
  type: 'object',
  properties,
  additionalProperties: false,
})

export const toolDefinitions: readonly ToolDefinition[] = [
  {
    name: 'status',
    description:
      'Says whether this project is connected to a server and how many tries have failed in a row.',
    inputSchema: closed({}),
  },
  {
    name: 'release',
    description:
      'Releases this project to the connected server. Staging uses the silent test key and stops after three failed tries. Production needs a person at the keyboard.',
    inputSchema: closed({
      environment: environmentSchema,
      image: { type: 'boolean', description: 'Release a built image instead of the source.' },
    }),
  },
  {
    name: 'rollback',
    description:
      'Goes back to an earlier approved release on the connected server, with no rebuild. A person confirms it at the keyboard.',
    inputSchema: closed({
      environment: environmentSchema,
      to: {
        type: 'string',
        pattern: '^sha256:[0-9a-f]{64}$',
        description:
          'The release to go back to. The newest earlier approved release when left out.',
      },
    }),
  },
  {
    name: 'fix_it',
    description:
      'Releases to staging with the silent test key so you can fix what failed and try again. Stops after three failed tries in a row.',
    inputSchema: closed({}),
  },
  {
    name: 'fix_it_tries',
    description:
      'Says how many tries have failed in a row on an environment, and whether fix_it has stopped.',
    inputSchema: closed({ environment: environmentSchema }),
  },
]

export type Args = Readonly<Record<string, unknown>>

const bad = (message: string): RpcError => new RpcError(errorCodes.invalidParams, message)

/** The arguments of a call, checked against the tool's closed schema. */
export function checked(definition: ToolDefinition, given: unknown): Args {
  const args = given ?? {}
  if (typeof args !== 'object' || Array.isArray(args)) throw bad('The arguments must be an object.')
  const properties = definition.inputSchema.properties as Record<
    string,
    { type: string; pattern?: string } | undefined
  >
  for (const [key, value] of Object.entries(args)) {
    const rule = properties[key]
    if (rule === undefined) throw bad(`${key} is not an argument of ${definition.name}.`)
    if (typeof value !== rule.type) throw bad(`${key} must be a ${rule.type}.`)
    if (rule.pattern !== undefined && !new RegExp(rule.pattern, 'u').test(value as string))
      throw bad(`${key} is not in the right form.`)
  }
  return args as Args
}
