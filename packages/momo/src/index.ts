import { createHash } from 'node:crypto'

/** The module name baori.config.ts lists in modules to load Momo's agent read only. */
export const moduleName = '@baori/momo'

/** A tool of the built-in baori connection Momo's flow calls. */
export interface MomoTool {
  readonly tool: string
  readonly access: 'read' | 'write'
  readonly description: string
}

/**
 * The tools Momo's flow calls on the baori connection, by their name in a grant (<connection>/<tool>),
 * each registered in the guard by the package that owns it. The build reads them to type the flow.
 */
export const momoTools: readonly MomoTool[] = [
  {
    tool: 'momo-ready',
    access: 'read',
    description: 'Says whether Momo may run now, and for which agents.',
  },
  {
    tool: 'runs-signals',
    access: 'read',
    description: 'Reads the surprises in the runs finished since the last scan.',
  },
  { tool: 'runs-cases', access: 'read', description: 'Keeps the cases a lesson is replayed on.' },
  {
    tool: 'fleet-map',
    access: 'read',
    description: 'Maps what the agents use, for the fleet review.',
  },
  { tool: 'agent-numbers', access: 'read', description: 'Gives an agent its weekly numbers.' },
  {
    tool: 'lessons-propose',
    access: 'write',
    description: 'Proposes lessons for a person to approve.',
  },
  {
    tool: 'lessons-apply',
    access: 'write',
    description: 'Writes the approved knowledge and memory lessons.',
  },
  { tool: 'lessons-replay', access: 'read', description: 'Replays the cases of a lesson.' },
  {
    tool: 'lessons-brief',
    access: 'read',
    description: 'Makes the brief of an agent change lesson.',
  },
  {
    tool: 'lessons-ticket',
    access: 'write',
    description: 'Sends the one ticket of an agent change lesson.',
  },
  { tool: 'lessons-answered', access: 'write', description: 'Settles a lesson from its approval.' },
  {
    tool: 'report-weekly',
    access: 'read',
    description: 'Makes and keeps the weekly health report.',
  },
]

const open = { type: 'object', additionalProperties: true } as const

const hashOf = (tool: MomoTool): string =>
  `sha256:${createHash('sha256')
    .update([tool.tool, tool.access, tool.description].map((part) => `${part}\0`).join(''))
    .digest('hex')}`

/** The tools of the built-in baori connection as the build's tools table holds them, which is what baori-tools.json keeps. */
export const momoBuiltinTools = (): Record<string, object> =>
  Object.fromEntries(
    momoTools.map((one) => [
      one.tool,
      {
        source: 'package',
        access: one.access,
        name: one.tool,
        description: one.description,
        input: open,
        output: open,
        hash: hashOf(one),
      },
    ]),
  )
