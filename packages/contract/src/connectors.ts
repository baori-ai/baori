import { loadSchema, run, validator, type Checked } from './validate.js'
import type * as T from './types.js'

/** The raw JSON Schemas of the connector documents. */
export const toolSchemas = {
  tools: loadSchema('tools.json'),
  pinned: loadSchema('pinned.json'),
} as const

/** The tools format version the build writes and the guard reads. */
export const toolsFormat = 1

/** The pinned format version the build writes and reads. */
export const pinnedFormat = 1

const validators = {
  tools: validator<T.ConnectorTools>(toolSchemas.tools),
  pinned: validator<T.PinnedTools>(toolSchemas.pinned),
}

/** Checks a pinned tool list, .baori/pinned/<connection>.json. */
export function checkPinned(value: unknown): Checked<T.PinnedTools> {
  return run(validators.pinned, value)
}

/** Checks a compiled .baori/tools.json. */
export function checkTools(value: unknown): Checked<T.ConnectorTools> {
  return run(validators.tools, value)
}
