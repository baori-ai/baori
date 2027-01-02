/**
 * What a tool is under the standard: a name, a title from the rename table, a description, a strict input shape, an
 * output shape, all four hints from its action word, and a run that gives data or a stable error with a next step.
 */
import {
  checkOf,
  namedTool,
  outputShapeOf,
  RULES,
  type Hints,
  type Shape,
} from '@baori/contract/mcp-standard'
import type * as BaoriApi from 'baori/api'

import type { DocsSource } from '../docs/search.ts'

/**
 * The CLI's functions the tools may call. baori/api's release and rollback are left out: no tool reaches the signer
 * (AF-D90, INV-3); a release or a roll back is proposed and a person signs.
 */
type ToolApi = Omit<typeof BaoriApi, 'release' | 'rollback'>

type CaseAddSeams = Parameters<typeof BaoriApi.caseAddCommand>[2]

/** The seams the commands run with: the CLI's own plus the scanner, the clock, the browser opener and create's. */
interface ToolSeams extends BaoriApi.CliSeams {
  readonly scanner?: CaseAddSeams['scanner']
  readonly clock?: () => Date
  readonly open?: BaoriApi.PreviewSeams['open']
  readonly create?: BaoriApi.CreateSeams
  readonly switches?: CaseAddSeams['switches']
}

/** What every tool runs with; a test gives its own of each. */
export interface ToolDeps {
  readonly projectRoot: string
  readonly api: ToolApi
  readonly seams: ToolSeams
  /** Where a command's progress lines go: stderr, never the protocol stream. */
  readonly log: (line: string) => void
  /** The docs bundle, key and serial store; the real files unless a test gives a per-test key pair. */
  readonly docs?: DocsSource | undefined
  /** What the host said of itself beside this call; the arguments of a tool cannot set it. */
  readonly caller?: CaseAddSeams['caller']
}

/** A tool error: a code from the standard's table, a plain message and the next step. */
interface ToolError {
  readonly code: string
  readonly message: string
  readonly next_step: string
}

/** What a run gives: the data its output shape describes, or a stable error. */
export type Outcome =
  | { readonly ok: true; readonly data: Readonly<Record<string, unknown>> }
  | { readonly ok: false; readonly error: ToolError }

export type Args = Readonly<Record<string, unknown>>

/** A tool the server lists and runs. */
export interface Tool {
  readonly name: string
  readonly title: string
  readonly description: string
  readonly inputSchema: Shape
  readonly outputSchema: Shape
  readonly annotations: Hints
  readonly run: (deps: ToolDeps, args: Args) => Promise<Outcome>
}

export const done = (data: Readonly<Record<string, unknown>>): Outcome => ({ ok: true, data })

/** A stable error; the next step is the standard's unless the call has a more exact one. */
export function failed(code: string, message: string, nextStep?: string): Outcome {
  const standard = RULES.errors[code]
  if (standard === undefined) throw new Error(`${code} is not in the standard's error table.`)
  return { ok: false, error: { code, message, next_step: nextStep ?? standard } }
}

/** A strict input shape: only the named fields, nothing else. */
const closed = (
  properties: Readonly<Record<string, Shape>> = {},
  required: readonly string[] = [],
): Shape => ({
  type: 'object',
  properties,
  ...(required.length === 0 ? {} : { required }),
  additionalProperties: false,
})

/** The optional cursor of a paged tool. */
export const cursorField: Shape = { type: 'string', minLength: 1, maxLength: 512 }

const destructiveTools = (checkOf('four-hints').destructive_tools ?? []) as readonly string[]

/**
 * The four hints of a tool from its action word, the last word of its name. openWorldHint is the tool's own value
 * unless the action word fixes it (submit is always open world).
 */
export function hintsOf(name: string, openWorld = false): Hints {
  const word = RULES.actions[name.slice(name.lastIndexOf('_') + 1)]
  if (word === undefined) throw new Error(`${name} does not end in an action word.`)
  return {
    readOnlyHint: word.readOnlyHint,
    destructiveHint: word.destructiveHint ?? destructiveTools.includes(name),
    idempotentHint: word.idempotentHint,
    openWorldHint: word.openWorldHint ?? openWorld,
  }
}

/** What a tool file gives: the name, the description, the input fields and the run. */
export interface ToolSpec {
  readonly name: string
  readonly description: string
  readonly input?: Readonly<Record<string, Shape>>
  readonly required?: readonly string[]
  readonly run: Tool['run']
}

/** A tool with its title and output shape from tool-names.json and its hints from its action word. */
export function defineTool(spec: ToolSpec): Tool {
  const named = namedTool(spec.name)
  if (named === undefined) throw new Error(`${spec.name} is not in tool-names.json.`)
  return {
    name: spec.name,
    title: named.title,
    description: spec.description,
    inputSchema: closed(spec.input, spec.required),
    outputSchema: outputShapeOf(named.output_schema),
    annotations: hintsOf(spec.name),
    run: spec.run,
  }
}
