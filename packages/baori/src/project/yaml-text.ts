import { parse, YAMLParseError } from 'yaml'

import type { BuildError } from '../errors/BuildError.js'

export type YamlRefusal = (problem: string, cause: YAMLParseError) => BuildError

export function yamlOf(text: string, refuse: YamlRefusal): unknown {
  try {
    return parse(text, { logLevel: 'error' }) as unknown
  } catch (error) {
    if (!(error instanceof YAMLParseError)) throw error
    const [start] = error.linePos ?? []
    const place = `line ${String(start?.line ?? 1)}, column ${String(start?.col ?? 1)}`
    const cause = new YAMLParseError(error.pos, error.code, `YAML ${error.code} at ${place}`)
    throw refuse(`it does not parse as YAML at ${place}`, cause)
  }
}
