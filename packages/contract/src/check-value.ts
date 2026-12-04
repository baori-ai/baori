import { compiled } from './runtime-ajv.js'
import { run, type Checked } from './validate.js'

const UNREADABLE = 'the schema itself cannot be read'

/**
 * Checks one value against a JSON Schema document, such as a tool's output schema: draft-07 when its $schema says
 * so, 2020-12 otherwise.
 * It stops at the first problem. A schema that does not compile gives one problem and never throws. Each schema
 * object is compiled once and its validator reused.
 */
export function checkValue(schema: object, value: unknown): Checked<unknown> {
  try {
    return run(compiled(schema), value)
  } catch (error) {
    const why = error instanceof Error ? error.message : String(error)
    return { ok: false, problems: [{ path: '/', message: `${UNREADABLE}: ${why}` }] }
  }
}
