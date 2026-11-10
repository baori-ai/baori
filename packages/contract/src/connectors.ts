import { loadSchema, run, validator, type Checked } from './validate.js'
import type * as T from './types.js'

/** The raw JSON Schemas of the connector documents. */
export const toolSchemas = {
  tools: loadSchema('tools.json'),
} as const

/** The tools format version the build writes and the guard reads. */
export const toolsFormat = 1

const validators = {
  tools: validator<T.ConnectorTools>(toolSchemas.tools),
}

/** Checks a compiled .baori/tools.json. */
export function checkTools(value: unknown): Checked<T.ConnectorTools> {
  return run(validators.tools, value)
}
