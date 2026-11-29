/**
 * The machine copy of the MCP tool standard (docs/design/mcp-tool-standard.md, AF-D166, AF-D167): the rules, the
 * action words with their hints, the error codes with their next steps, the rename table and the output shapes. The
 * conformance check, the server and Egret (through @baori/mcp) all read these files, never the document.
 */
import { readFileSync } from 'node:fs'

import type { Shape } from './shape.js'

/** One data file of the standard, a fixed name in mcp-standard/ at the package root. From src/mcp-standard and dist/mcp-standard alike that is two folders up. */
const dataOf = (name: string): unknown =>
  JSON.parse(
    readFileSync(new URL(`../../mcp-standard/${name}`, import.meta.url), 'utf8'),
  ) as unknown

/** The four safety hints, all written out on every tool. */
export interface Hints {
  readonly readOnlyHint: boolean
  readonly destructiveHint: boolean
  readonly idempotentHint: boolean
  readonly openWorldHint: boolean
}

/**
 * One action word and the hints it gives. propose leaves destructiveHint to the tool; only a word that names
 * openWorldHint (today submit) fixes it, every other word leaves it to the tool.
 */
interface ActionWord {
  readonly kind: string
  readonly readOnlyHint: boolean
  readonly destructiveHint?: boolean
  readonly idempotentHint: boolean
  readonly openWorldHint?: boolean
}

/** One rule of the standard, with its check as data. */
interface Rule {
  readonly id: string
  readonly check: Readonly<Record<string, unknown>>
}

/** The whole of rules.json. */
export interface Rules {
  readonly standard: string
  readonly revision: string
  readonly rules: readonly Rule[]
  readonly actions: Readonly<Record<string, ActionWord>>
  readonly errors: Readonly<Record<string, string>>
}

/** One row of the rename table. */
export interface Rename {
  readonly old: string
  readonly new: string
  readonly title: string
  readonly output_schema: string
}

/** One tool named by the standard from the start. */
export interface NamedTool {
  readonly name: string
  readonly title: string
  readonly output_schema: string
}

/** The whole of tool-names.json. */
export interface ToolNames {
  readonly renamed_for: string
  readonly renames: readonly Rename[]
  readonly tools: readonly NamedTool[]
}

export const RULES: Rules = dataOf('rules.json') as Rules
export const NAMES: ToolNames = dataOf('tool-names.json') as ToolNames
const toolNames = NAMES

/** Every tool name the server lists: the six renamed tools, then the I10 tools. */
export const TOOL_NAMES: readonly string[] = [
  ...toolNames.renames.map((row) => row.new),
  ...toolNames.tools.map((row) => row.name),
]

/** Old name to new name, answered with tool_renamed for one npm release. */
export const TOOL_RENAMES: Readonly<Record<string, string>> = Object.fromEntries(
  toolNames.renames.map((row) => [row.old, row.new]),
)

const shapes = dataOf('output-schemas.json') as Readonly<Record<string, Shape>>

/** The output shape a reference such as output-schemas.json#/proposal names. */
export function outputShapeOf(reference: string): Shape {
  const shape = shapes[reference.replace(/^output-schemas\.json#\//u, '')]
  if (shape === undefined) throw new Error(`No output shape at ${reference}.`)
  return shape
}

/** The title and output shape reference of a tool, from the rename table or the I10 list. */
export function namedTool(name: string): NamedTool | undefined {
  const renamed = toolNames.renames.find((row) => row.new === name)
  if (renamed !== undefined)
    return { name, title: renamed.title, output_schema: renamed.output_schema }
  return toolNames.tools.find((row) => row.name === name)
}

/** The check data of one rule by its id. */
export function checkOf(id: string): Readonly<Record<string, unknown>> {
  return RULES.rules.find((rule) => rule.id === id)?.check ?? {}
}
