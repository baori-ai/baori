import {
  filed,
  group,
  happening,
  measures,
  nothing,
  stuckRow,
  text,
  unhandledRow,
} from './shapes.ts'

/** A tool of the built-in baori connection as the build needs to know it: its access, its words and its schemas. */
export interface BrainTool {
  readonly connection: 'baori'
  readonly source: 'package'
  readonly access: 'read' | 'write'
  readonly description: string
  readonly input: object
  readonly output: object
  readonly hash: string
  readonly pages?: {
    readonly bookmark: string
    readonly next: string
    readonly items: string
    readonly id: string
    readonly size: string
  }
}

interface Declared {
  readonly access: 'read' | 'write'
  readonly description: string
  readonly input: object
  readonly output: object
  readonly agents: readonly string[]
  readonly pages?: BrainTool['pages']
}

const everyone = ['intake', 'watch', 'brief'] as const

const declared: Readonly<Record<string, Declared>> = {
  'picture-take': {
    access: 'read',
    description:
      'Takes one page of the happenings queued to be filed, oldest first, up to the intake limit.',
    input: {
      type: 'object',
      additionalProperties: false,
      properties: { cursor: text, limit: { type: 'integer', minimum: 1, maximum: 500 } },
    },
    output: {
      type: 'object',
      required: ['happenings', 'next'],
      additionalProperties: false,
      properties: { happenings: { type: 'array', items: happening }, next: { type: 'string' } },
    },
    agents: ['intake'],
    pages: { bookmark: 'cursor', next: 'next', items: 'happenings', id: 'id', size: 'limit' },
  },
  'picture-file': {
    access: 'write',
    description:
      'Files one happening into the picture once per tool and source id; a happening that cannot be filed is parked with its error.',
    input: {
      type: 'object',
      required: ['happening'],
      additionalProperties: false,
      properties: { happening },
    },
    output: filed,
    agents: ['intake'],
  },
  'picture-read': {
    access: 'read',
    description: 'Reads one page of things of the picture, by group, kind and state.',
    input: {
      type: 'object',
      additionalProperties: false,
      properties: { group, kind: text, state: text, cursor: text },
    },
    output: {
      type: 'object',
      required: ['things', 'next'],
      properties: {
        things: { type: 'array', items: { type: 'object' } },
        next: { type: 'string' },
      },
    },
    agents: everyone,
  },
  'picture-stuck': {
    access: 'read',
    description:
      'Gives the held things that have waited at least their kind stuck age, with their age in days.',
    input: nothing,
    output: {
      type: 'object',
      required: ['stuck'],
      additionalProperties: false,
      properties: { stuck: { type: 'array', items: stuckRow } },
    },
    agents: everyone,
  },
  'picture-unhandled': {
    access: 'read',
    description: 'Gives the happenings no agent handles, counted by kind and what.',
    input: nothing,
    output: {
      type: 'object',
      required: ['unhandled'],
      additionalProperties: false,
      properties: { unhandled: { type: 'array', items: unhandledRow } },
    },
    agents: everyone,
  },
  'picture-measures': {
    access: 'read',
    description:
      'Gives the picture in counts by group, kind and state, with the stuck, unhandled, queued and join flag counts.',
    input: nothing,
    output: measures,
    agents: everyone,
  },
}

/** The agents each built-in tool is offered to, by tool name: the Go registry offers a tool to these agents alone. */
export const offeredTo: Readonly<Record<string, readonly string[]>> = Object.fromEntries(
  Object.entries(declared).map(([name, tool]) => [`baori/${name}`, tool.agents]),
)

/** Every tool of the built-in baori connection the Brain's agents use, by grant name, with its schemas and hash. */
export function brainTools(
  hashOf: (parts: readonly string[]) => string,
): Readonly<Record<string, BrainTool>> {
  return Object.fromEntries(
    Object.entries(declared).map(([name, tool]): [string, BrainTool] => {
      const { access, description, input, output, pages } = tool
      const hash = hashOf([name, access, JSON.stringify(input), JSON.stringify(output)])
      return [
        `baori/${name}`,
        {
          connection: 'baori',
          source: 'package',
          access,
          description,
          input,
          output,
          hash,
          ...(pages && { pages }),
        },
      ]
    }),
  )
}
