import { loadSchema, run, validator, type Checked } from './validate.js'
import type * as T from './types.js'

export type {
  ConnectorTools,
  ConnectorTool,
  PinnedTools,
  PinnedTool,
  RecordedAnswers,
  RecordedCall,
  ConnectorMetadata,
  PackageTool,
  Pages,
  Addresses,
  Says,
  Sender,
  VerifiedPackages,
  VerifiedEntry,
  VerifiedSource,
  VerifiedTool,
} from './types.js'

/** The raw JSON Schemas of the connector documents. */
export const toolSchemas: {
  readonly tools: Record<string, unknown>
  readonly pinned: Record<string, unknown>
  readonly recorded: Record<string, unknown>
  readonly connector: Record<string, unknown>
  readonly verified: Record<string, unknown>
} = {
  tools: loadSchema('tools.json'),
  pinned: loadSchema('pinned.json'),
  recorded: loadSchema('recorded.json'),
  connector: loadSchema('connector.json'),
  verified: loadSchema('verified.json'),
} as const

/** The tools format version the build writes and the guard reads. */
export const toolsFormat = 1

/** The pinned format version the build writes and reads. */
export const pinnedFormat = 1

/** The recorded answers format version the record command writes and the worker reads. */
export const recordedFormat = 1

/** The verified-packages format version listing:add writes and listing:check reads. */
export const verifiedFormat = 1

const validators = {
  tools: validator<T.ConnectorTools>(toolSchemas.tools),
  pinned: validator<T.PinnedTools>(toolSchemas.pinned),
  recorded: validator<T.RecordedAnswers>(toolSchemas.recorded),
  connector: validator<T.ConnectorMetadata>(toolSchemas.connector),
  verified: validator<T.VerifiedPackages>(toolSchemas.verified),
}

/** Checks a pinned tool list, .baori/pinned/<connection>.json. */
export function checkPinned(value: unknown): Checked<T.PinnedTools> {
  return run(validators.pinned, value)
}

/** Checks recorded answers, .baori/pinned/<connection>.answers.json. */
export function checkRecorded(value: unknown): Checked<T.RecordedAnswers> {
  return run(validators.recorded, value)
}

/** Checks the baori block of a connector package's package.json. */
export function checkConnector(value: unknown): Checked<T.ConnectorMetadata> {
  return run(validators.connector, value)
}

/** Checks a compiled .baori/tools.json. */
export function checkTools(value: unknown): Checked<T.ConnectorTools> {
  return run(validators.tools, value)
}

/** Checks the verified-packages file at the root of the Baori repository. */
export function checkVerified(value: unknown): Checked<T.VerifiedPackages> {
  return run(validators.verified, value)
}
