import { newAjv, run, type Checked } from './validate.js'

const UNREADABLE = 'the schema itself cannot be read'

/**
 * Checks one value against a JSON Schema 2020-12 document, such as a tool's output schema.
 * A schema that does not compile gives one problem and never throws.
 */
export function checkValue(schema: object, value: unknown): Checked<unknown> {
  try {
    return run(newAjv().compile(schema), value)
  } catch {
    return { ok: false, problems: [{ path: '/', message: UNREADABLE }] }
  }
}
