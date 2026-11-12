import { LineCounter, parseDocument, visit, YAMLParseError, type Document } from 'yaml'

import type { BuildError } from '../errors/BuildError.js'

export type YamlRefusal = (problem: string, cause: YAMLParseError) => BuildError

const unresolvedAlias = (document: Document): YAMLParseError => {
  let offset = 0
  visit(document, {
    Alias(_, alias) {
      if (alias.resolve(document) !== undefined) return undefined
      offset = alias.range?.[0] ?? 0
      return visit.BREAK
    },
  })
  return new YAMLParseError([offset, offset + 1], 'BAD_ALIAS', 'unresolved alias')
}

const valueOf = (document: Document): unknown => {
  try {
    return document.toJS()
  } catch (error) {
    if (!(error instanceof ReferenceError)) throw error
    throw unresolvedAlias(document)
  }
}

export function yamlOf(text: string, refuse: YamlRefusal): unknown {
  const lines = new LineCounter()
  try {
    const document = parseDocument(text, { lineCounter: lines, logLevel: 'error' })
    const [first] = document.errors
    if (first !== undefined) throw first
    return valueOf(document)
  } catch (error) {
    if (!(error instanceof YAMLParseError)) throw error
    const { line, col } = lines.linePos(error.pos[0])
    const place = `line ${String(line)}, column ${String(col)}`
    const cause = new YAMLParseError(error.pos, error.code, `YAML ${error.code} at ${place}`)
    throw refuse(`it does not parse as YAML at ${place}`, cause)
  }
}
