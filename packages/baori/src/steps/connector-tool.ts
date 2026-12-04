import type { StandardJSONSchemaV1, StandardSchemaV1 } from '@standard-schema/spec'

import { checkValue, explain } from '@baori/contract'

import { connectorTool } from '../connectors/tool-table.js'
import { camelCase, sentenceCase } from '../names.js'
import { Tool } from './Tool.js'
import type { Access } from './types.js'

/**
 * The connector tools of the project, augmented by the .baori/tools.d.ts the build writes: each
 * name, <connection>/<tool>, with the types of its input and its output.
 */
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- augmented by tools.d.ts
export interface ConnectorToolTypes {}

/** A connector tool name: any string until the build writes tools.d.ts, then only the known ones. */
export type ConnectorToolName = [keyof ConnectorToolTypes] extends [never]
  ? string
  : Extract<keyof ConnectorToolTypes, string>

type Part<N extends string> = N extends `${string}/${infer T}` ? T : N

type Camel<S extends string> = S extends `${infer H}-${infer T}` ? `${H}${Capitalize<Camel<T>>}` : S

type Side<N extends string, F extends 'input' | 'output'> = N extends keyof ConnectorToolTypes
  ? ConnectorToolTypes[N] extends Readonly<Record<F, infer V>>
    ? V
    : unknown
  : unknown

/** The class tool() gives for one name: a Tool whose key is the tool's name in camel case. */
export type ConnectorToolClass<N extends string> = new () => Tool & {
  readonly key: Camel<Part<N>>
  readonly input: StandardSchemaV1<unknown, Side<N, 'input'>>
  readonly output: StandardSchemaV1<unknown, Side<N, 'output'>>
}

type Convert = (options: StandardJSONSchemaV1.Options) => object

type Standard = StandardSchemaV1 & {
  readonly '~standard': { readonly jsonSchema: Readonly<Record<'input' | 'output', Convert>> }
}

/**
 * The one target a connector tool's schema converts to. The schema is handed over unchanged: a pin written in draft-07
 * (its $schema says so) is checked as draft-07 and stays draft-07.
 */
const TARGET = 'draft-2020-12'

/**
 * A JSON Schema as a Standard Schema: it validates by the contract and converts to itself. The schema is only ever
 * handed over in its own dialect: any other target is refused, naming it (RL-d60b).
 */
function standardOf(schema: object): Standard {
  const validate = (value: unknown): StandardSchemaV1.Result<unknown> => {
    const result = checkValue(schema, value)
    return result.ok ? { value } : { issues: [{ message: explain(result.problems) }] }
  }
  const same: Convert = ({ target }) => {
    if (target !== TARGET) {
      throw new Error(`a connector tool schema converts only to ${TARGET}, not to ${target}`)
    }
    return schema
  }
  const jsonSchema = { input: same, output: same }
  return { '~standard': { version: 1, vendor: 'baori', validate, jsonSchema } }
}

const classes = new Map<string, new () => Tool>()

function classOf(name: string): new () => Tool {
  const [connection = '', part = ''] = name.split('/')
  class Connector extends Tool {
    static override readonly connection: string | undefined = connection
    static readonly connectorTool = name
    override readonly key: string = camelCase(part)
    override readonly title: string = sentenceCase(part)
    override readonly access: Access
    override readonly input: Standard
    override readonly output: Standard

    constructor() {
      super()
      const known = connectorTool(name)
      this.access = known.access
      this.input = standardOf(known.input)
      this.output = standardOf(known.output)
    }
  }
  Reflect.defineProperty(Connector, 'name', { value: name })
  return Connector
}

/**
 * A tool of a connection by its name, <connection>/<tool>: a pinned tool of an MCP server, an
 * operation of an API description or a tool of a connector package. Use it as a step,
 * .step(tool('desk/create-ticket')), and in Tool.fake. The same name always gives the same class.
 * Its access and schemas come from the build, never from the flow.
 */
export function tool<N extends ConnectorToolName>(name: N): ConnectorToolClass<N> {
  const made = classes.get(name) ?? classOf(name)
  classes.set(name, made)
  return made as ConnectorToolClass<N>
}

/** The grant name of a connector tool class, or nothing for a tool a project wrote. */
export function connectorToolName(cls: object): string | undefined {
  const name: unknown = Reflect.get(cls, 'connectorTool')
  return typeof name === 'string' ? name : undefined
}
